package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/datasource"
	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/jobs"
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
	Type   string `json:"type"` // one of AutomationStepTypes
	Title  string `json:"title,omitempty"`
	Body   string `json:"body,omitempty"`
	UserID int    `json:"user_id,omitempty"`
}

// AutomationRun records a real or dry-run execution of an AutomationRule.
type AutomationRun struct {
	orm.Entity
	ID         int    `json:"id"`
	RuleID     int    `json:"rule_id" orm:"rule_id"`
	EntityType string `json:"entity_type" orm:"entity_type"`
	// EntityID is nil for the run of a schedule rule, which has no record.
	EntityID  *int      `json:"entity_id" orm:"entity_id"`
	DryRun    bool      `json:"dry_run" orm:"dry_run"`
	Status    string    `json:"status"`
	LogJSON   string    `json:"log_json" orm:"log_json"`
	CreatedAt time.Time `json:"created_at" orm:"created_at"`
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
		InList("trigger_event", AutomationTriggers, validation.Message("invalid trigger_event")).
		Add("conditions_json", "validCondition", validation.Rule{Func: validAutomationCondition, Message: "conditions_json must be a JSON object with optional \"field\" and \"equals\""}).
		Add("steps_json", "validSteps", validation.Rule{Func: validAutomationSteps, Message: "steps_json must be a JSON array of steps of type create_task, assign_owner or notify_user; assign_owner and notify_user need a user_id"}))
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// Automation step types.
const (
	StepCreateTask  = "create_task"
	StepAssignOwner = "assign_owner"
	StepNotifyUser  = "notify_user"
)

// AutomationStepTypes lists the supported step types.
var AutomationStepTypes = []string{StepCreateTask, StepAssignOwner, StepNotifyUser}

// AutomationEntitySchedule is the entity type of a run started by the daily
// schedule, which has no record.
const AutomationEntitySchedule = "schedule"

// Automation run states.
const (
	RunCompleted = "completed"
	RunSkipped   = "skipped"
)

// ErrInvalidAutomationEntity is returned for an entity type a rule cannot run on.
var ErrInvalidAutomationEntity = errors.New("entity_type must be lead, deal, ticket or schedule")

type automationCondition struct {
	Field  string `json:"field"`
	Equals string `json:"equals"`
}

func validAutomationCondition(v any, _ *validation.Context) (bool, string) {
	s, _ := v.(string)
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	var c automationCondition
	return dec.Decode(&c) == nil, ""
}

func validAutomationSteps(v any, _ *validation.Context) (bool, string) {
	s, _ := v.(string)
	var steps []AutomationStep
	if json.Unmarshal([]byte(s), &steps) != nil {
		return false, ""
	}
	for _, st := range steps {
		switch {
		case !slices.Contains(AutomationStepTypes, st.Type),
			st.Type != StepCreateTask && st.UserID <= 0,
			st.Type == StepNotifyUser && strings.TrimSpace(st.Title) == "":
			return false, ""
		}
	}
	return true, ""
}

// automationTarget is the record a rule runs on.
type automationTarget struct {
	entityType string
	id         int
	// fields are the values a condition may compare.
	fields map[string]string
	// assign makes userID the owner (the assignee of a ticket).
	assign func(ctx context.Context, userID int) error
}

// automationTarget loads the record a rule runs on.
func (t *Tables) automationTarget(ctx context.Context, entityType string, id int) (*automationTarget, error) {
	target := &automationTarget{entityType: entityType, id: id, fields: map[string]string{}}
	switch entityType {
	case "lead":
		l, err := t.Leads.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		target.fields = map[string]string{"status": l.Status, "source": l.Source}
		target.assign = func(ctx context.Context, userID int) error {
			l.OwnerID = &userID
			return t.Leads.SaveOrFail(ctx, l)
		}
	case "deal":
		d, err := t.Deals.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		target.fields = map[string]string{"stage": d.Stage}
		target.assign = func(ctx context.Context, userID int) error {
			d.OwnerID = &userID
			return t.Deals.SaveOrFail(ctx, d)
		}
	case "ticket":
		tk, err := t.Tickets.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		target.fields = map[string]string{"priority": tk.Priority, "status": tk.Status}
		target.assign = func(ctx context.Context, userID int) error {
			tk.AssignedToID = &userID
			return t.Tickets.SaveOrFail(ctx, tk)
		}
	case AutomationEntitySchedule:
		target.id = 0
	default:
		return nil, ErrInvalidAutomationEntity
	}
	return target, nil
}

// ExecuteAutomationRule runs ruleID on a lead, deal or ticket (or on no
// record, for entity type "schedule") and records the run. With dryRun it
// logs what the steps would do and writes nothing else. A rule whose
// condition does not hold is recorded as skipped.
func (t *Tables) ExecuteAutomationRule(ctx context.Context, ruleID int, entityType string, entityID int, dryRun bool) (*AutomationRun, error) {
	return t.executeAutomationRule(ctx, ruleID, entityType, entityID, dryRun, nil)
}

// executeAutomationRule is ExecuteAutomationRule; snapshot, when not nil,
// holds the record's values at the time of the event that triggered the
// rule, which its condition is then compared with: the record may have
// changed again before the queued run starts.
func (t *Tables) executeAutomationRule(ctx context.Context, ruleID int, entityType string, entityID int, dryRun bool, snapshot map[string]string) (*AutomationRun, error) {
	rule, err := t.Automations.Get(ctx, ruleID)
	if err != nil {
		return nil, err
	}
	var steps []AutomationStep
	var cond automationCondition
	if err := json.Unmarshal([]byte(rule.StepsJSON), &steps); err != nil {
		return nil, fmt.Errorf("rule %d: steps_json: %w", rule.ID, err)
	}
	if err := json.Unmarshal([]byte(rule.ConditionsJSON), &cond); err != nil {
		return nil, fmt.Errorf("rule %d: conditions_json: %w", rule.ID, err)
	}
	run := &AutomationRun{RuleID: rule.ID, EntityType: entityType, DryRun: dryRun, Status: RunCompleted}
	err = t.Automations.Transactional(ctx, func(txCtx context.Context) error {
		target, err := t.automationTarget(txCtx, entityType, entityID)
		if err != nil {
			return err
		}
		if target.id > 0 {
			run.EntityID = &target.id
		}
		if snapshot != nil {
			target.fields = snapshot
		}
		var logs []string
		if actual := target.fields[cond.Field]; cond.Field != "" && actual != cond.Equals {
			run.Status = RunSkipped
			logs = []string{fmt.Sprintf("condition %s==%q not met (actual=%q)", cond.Field, cond.Equals, actual)}
		} else {
			for _, step := range steps {
				line, err := t.runAutomationStep(txCtx, step, target, dryRun)
				if err != nil {
					return err
				}
				logs = append(logs, line)
			}
		}
		raw, err := json.Marshal(logs)
		if err != nil {
			return err
		}
		run.LogJSON = string(raw)
		run.CreatedAt = time.Now().UTC().Truncate(time.Second)
		return t.Automations.Runs.SaveOrFail(txCtx, run)
	})
	if err != nil {
		return nil, err
	}
	return run, nil
}

// runAutomationStep performs one step on target and returns its log line.
// A step that names a user fails when that user does not exist.
func (t *Tables) runAutomationStep(ctx context.Context, step AutomationStep, target *automationTarget, dryRun bool) (string, error) {
	if step.UserID > 0 {
		if _, err := t.Users.Get(ctx, step.UserID); err != nil {
			return "", fmt.Errorf("%s step: user #%d: %w", step.Type, step.UserID, err)
		}
	}
	switch step.Type {
	case StepCreateTask:
		title := step.Title
		if title == "" {
			title = "Follow up on " + target.entityType
		}
		if dryRun {
			return fmt.Sprintf("[dry-run] would create task %q", title), nil
		}
		task := &Task{Title: title, Description: step.Body, Status: TaskStatusPending, Priority: PriorityMedium}
		if step.UserID > 0 {
			task.AssignedToID = &step.UserID
		}
		switch target.entityType {
		case "lead":
			task.LeadID = &target.id
		case "deal":
			task.DealID = &target.id
		}
		if err := t.Tasks.SaveOrFail(ctx, task); err != nil {
			return "", err
		}
		return fmt.Sprintf("created task #%d (%s)", task.ID, task.Title), nil
	case StepAssignOwner:
		if target.assign == nil {
			return "assign_owner needs a record; skipped", nil
		}
		if dryRun {
			return fmt.Sprintf("[dry-run] would assign %s #%d to user #%d", target.entityType, target.id, step.UserID), nil
		}
		if err := target.assign(ctx, step.UserID); err != nil {
			return "", err
		}
		return fmt.Sprintf("assigned %s #%d to user #%d", target.entityType, target.id, step.UserID), nil
	case StepNotifyUser:
		if dryRun {
			return fmt.Sprintf("[dry-run] would notify user #%d: %q", step.UserID, step.Title), nil
		}
		n := &Notification{UserID: step.UserID, Title: step.Title, Body: step.Body}
		if err := t.Notifications.SaveOrFail(ctx, n); err != nil {
			return "", err
		}
		return fmt.Sprintf("notified user #%d (notification #%d)", step.UserID, n.ID), nil
	default:
		return fmt.Sprintf("ignored unsupported step %q", step.Type), nil
	}
}

// queueTriggeredAutomations queues a run of every active rule that
// triggers on ev. Each rule runs as a job of its own, so a rule that fails
// holds back neither the other rules nor the webhooks of the event.
func (t *Tables) queueTriggeredAutomations(ctx context.Context, ev DomainEvent) error {
	rules, err := t.Automations.Find().Where(map[string]any{
		"AutomationRules.trigger_event": ev.Event,
		"AutomationRules.is_active":     true,
	}).OrderBy(map[string]string{"AutomationRules.id": "ASC"}).All(ctx)
	if err != nil || len(rules) == 0 {
		return err
	}
	queue, err := t.Queue()
	if err != nil {
		return err
	}
	// The text fields of the event's record are what conditions compare.
	var data map[string]any
	if len(ev.Data) > 0 {
		if err := json.Unmarshal(ev.Data, &data); err != nil {
			return err
		}
	}
	fields := map[string]string{}
	for name, value := range data {
		if text, ok := value.(string); ok {
			fields[name] = text
		}
	}
	for i := range rules {
		payload := automationRunPayload{RuleID: rules[i].ID, EntityType: ev.EntityType, EntityID: ev.EntityID, Fields: fields}
		if _, err := queue.Enqueue(ctx, JobAutomationRun, payload); err != nil {
			return err
		}
	}
	return nil
}

// runQueuedAutomation is the JobAutomationRun handler. A rule or record
// deleted since the event is not an error to retry.
func (t *Tables) runQueuedAutomation(ctx context.Context, p automationRunPayload) error {
	_, err := t.executeAutomationRule(ctx, p.RuleID, p.EntityType, p.EntityID, false, p.Fields)
	if _, gone := errors.AsType[*datasource.RecordNotFoundError](err); gone {
		return jobs.Discard(err)
	}
	return err
}
