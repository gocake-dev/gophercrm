package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// AutomationRule defines an event- or schedule-triggered follow-up rule.
type AutomationRule struct {
	orm.Entity
	ID             int       `json:"id"`
	Name           string    `json:"name"`
	TriggerEvent   string    `json:"trigger_event" orm:"trigger_event"`
	ConditionsJSON string    `json:"conditions_json" orm:"conditions_json"`
	StepsJSON      string    `json:"steps_json" orm:"steps_json"`
	IsActive       bool      `json:"is_active" orm:"is_active"`
	OwnerID        *int      `json:"owner_id,omitempty" orm:"owner_id"`
	CreatedAt      time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on AutomationRule.
func (AutomationRule) Accessible() map[string]bool {
	return map[string]bool{
		"name": true, "trigger_event": true, "conditions_json": true,
		"steps_json": true, "is_active": true,
	}
}

// AutomationStep describes one step executed by an AutomationRule.
type AutomationStep struct {
	Type   string `json:"type"` // create_task | assign_owner | notify_user
	Title  string `json:"title,omitempty"`
	Body   string `json:"body,omitempty"`
	UserID int    `json:"user_id,omitempty"`
}

// AutomationRun records a real or dry-run execution of an AutomationRule.
type AutomationRun struct {
	orm.Entity
	ID         int       `json:"id"`
	RuleID     int       `json:"rule_id" orm:"rule_id"`
	EntityType string    `json:"entity_type" orm:"entity_type"`
	EntityID   int       `json:"entity_id" orm:"entity_id"`
	DryRun     bool      `json:"dry_run" orm:"dry_run"`
	Status     string    `json:"status"`
	LogJSON    string    `json:"log_json" orm:"log_json"`
	CreatedAt  time.Time `json:"created_at" orm:"created_at"`
}

// AutomationsTable is the ORM gateway to automation_rules and automation_runs.
type AutomationsTable struct {
	*orm.Table[AutomationRule]
	Runs *orm.Table[AutomationRun]
}

// NewAutomationsTable constructs AutomationsTable with JSON validation.
func NewAutomationsTable() *AutomationsTable {
	runs := orm.NewTable[AutomationRun](orm.TableConfig{Alias: "AutomationRuns", Table: "automation_runs"})
	t := &AutomationsTable{
		Table: orm.NewTable[AutomationRule](orm.TableConfig{
			Alias:        "AutomationRules",
			Table:        "automation_rules",
			DisplayField: []string{"name"},
		}),
		Runs: runs,
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if opts.IsNew {
			orm.ApplyStringDefault(data, "conditions_json", "{}")
			orm.ApplyStringDefault(data, "steps_json", "[]")
			if _, ok := data["is_active"]; !ok {
				data["is_active"] = true
			}
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("name", validation.On(validation.OnCreate)).
		NotEmptyString("name", validation.Message("name is required")).
		MaxLength("name", 160).
		RequirePresence("trigger_event", validation.On(validation.OnCreate)).
		InList("trigger_event", []any{"lead.created", "deal.stage_changed", "ticket.created", "schedule.daily"}, validation.Message("invalid trigger_event")))
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// ExecuteAutomationRule runs ruleID against entityType/entityID. When dryRun is
// true, steps are evaluated and logged without mutating any CRM records.
func (t *Tables) ExecuteAutomationRule(ctx context.Context, ruleID int, entityType string, entityID int, dryRun bool) (*AutomationRun, error) {
	rule, err := t.Automations.Get(ctx, ruleID)
	if err != nil {
		return nil, err
	}
	var steps []AutomationStep
	if err := json.Unmarshal([]byte(rule.StepsJSON), &steps); err != nil {
		return nil, errors.New("invalid rule steps_json")
	}
	var cond struct {
		Field  string `json:"field"`
		Equals string `json:"equals"`
	}
	_ = json.Unmarshal([]byte(rule.ConditionsJSON), &cond)

	// Verify target record exists and check optional field==equals condition.
	matched := true
	var entityFieldVal string
	switch entityType {
	case "lead":
		l, err := t.Leads.Get(ctx, entityID)
		if err != nil {
			return nil, err
		}
		if cond.Field == "status" {
			entityFieldVal = l.Status
		}
	case "deal":
		d, err := t.Deals.Get(ctx, entityID)
		if err != nil {
			return nil, err
		}
		if cond.Field == "stage" {
			entityFieldVal = d.Stage
		}
	case "ticket":
		tk, err := t.Tickets.Get(ctx, entityID)
		if err != nil {
			return nil, err
		}
		if cond.Field == "priority" {
			entityFieldVal = tk.Priority
		}
	default:
		return nil, errors.New("entity_type must be lead, deal, or ticket")
	}
	if cond.Field != "" && entityFieldVal != cond.Equals {
		matched = false
	}

	var logs []string
	status := "completed"
	if !matched {
		status = "skipped"
		logs = append(logs, fmt.Sprintf("condition %s==%q not met (actual=%q)", cond.Field, cond.Equals, entityFieldVal))
	} else {
		for _, step := range steps {
			switch step.Type {
			case "create_task":
				title := step.Title
				if title == "" {
					title = "Follow up on " + entityType
				}
				if dryRun {
					logs = append(logs, fmt.Sprintf("[dry-run] would create task %q", title))
					continue
				}
				task := &Task{Title: title, Status: TaskStatusPending, Priority: PriorityMedium}
				if step.UserID > 0 {
					uid := step.UserID
					task.AssignedToID = &uid
				}
				if entityType == "lead" {
					id := entityID
					task.LeadID = &id
				} else if entityType == "deal" {
					id := entityID
					task.DealID = &id
				}
				if err := t.Tasks.SaveOrFail(ctx, task); err != nil {
					return nil, err
				}
				logs = append(logs, fmt.Sprintf("created task #%d (%s)", task.ID, task.Title))
			case "notify_user":
				if dryRun {
					logs = append(logs, fmt.Sprintf("[dry-run] would notify user #%d: %q", step.UserID, step.Title))
					continue
				}
				if step.UserID > 0 {
					n := &Notification{UserID: step.UserID, Title: step.Title, Body: step.Body}
					if err := t.Notifications.SaveOrFail(ctx, n); err != nil {
						return nil, err
					}
					logs = append(logs, fmt.Sprintf("notified user #%d (notification #%d)", step.UserID, n.ID))
				}
			default:
				logs = append(logs, fmt.Sprintf("ignored unsupported step %q", step.Type))
			}
		}
	}

	rawLogs, _ := json.Marshal(logs)
	run := &AutomationRun{
		RuleID:     rule.ID,
		EntityType: entityType,
		EntityID:   entityID,
		DryRun:     dryRun,
		Status:     status,
		LogJSON:    string(rawLogs),
		CreatedAt:  time.Now().UTC().Truncate(time.Second),
	}
	if err := t.Automations.Runs.SaveOrFail(ctx, run); err != nil {
		return nil, err
	}
	return run, nil
}
