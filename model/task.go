package model

import (
	"context"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Task statuses.
const (
	TaskStatusPending    = "pending"
	TaskStatusInProgress = "in_progress"
	TaskStatusCompleted  = "completed"
	TaskStatusCancelled  = "cancelled"
)

var (
	ValidTaskStatuses   = []any{TaskStatusPending, TaskStatusInProgress, TaskStatusCompleted, TaskStatusCancelled}
	ValidTaskPriorities = []any{PriorityLow, PriorityMedium, PriorityHigh}
)

// Task represents a CRM follow-up task linked to a lead, customer, or deal.
type Task struct {
	orm.Entity
	ID           int        `json:"id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Status       string     `json:"status"`
	Priority     string     `json:"priority"`
	DueDate      string     `json:"due_date" orm:"due_date"`
	CompletedAt  *time.Time `json:"completed_at,omitempty" orm:"completed_at"`
	AssignedToID *int       `json:"assigned_to_id,omitempty" orm:"assigned_to_id"`
	LeadID       *int       `json:"lead_id,omitempty" orm:"lead_id"`
	CustomerID   *int       `json:"customer_id,omitempty" orm:"customer_id"`
	DealID       *int       `json:"deal_id,omitempty" orm:"deal_id"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty" orm:"deleted_at"`
	CreatedAt    time.Time  `json:"created_at" orm:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Task.
func (Task) Accessible() map[string]bool {
	return map[string]bool{
		"title": true, "description": true, "status": true, "priority": true,
		"due_date": true, "lead_id": true, "customer_id": true, "deal_id": true,
	}
}

// Label represents a colored tag assignable to Tasks.
type Label struct {
	orm.Entity
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt time.Time `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Label.
func (Label) Accessible() map[string]bool {
	return map[string]bool{"name": true, "color": true}
}

// TasksTable is the ORM gateway to tasks.
type TasksTable struct {
	*orm.Table[Task]
}

// LabelsTable is the ORM gateway to labels.
type LabelsTable struct {
	*orm.Table[Label]
}

// NewTasksTable constructs TasksTable with defaults, validation, and soft delete.
func NewTasksTable() *TasksTable {
	t := &TasksTable{
		Table: orm.NewTable[Task](orm.TableConfig{
			Alias:        "Tasks",
			Table:        "tasks",
			DisplayField: []string{"title"},
		}),
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if opts.IsNew {
			orm.ApplyStringDefault(data, "status", TaskStatusPending)
			orm.ApplyStringDefault(data, "priority", PriorityMedium)
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("title", validation.On(validation.OnCreate)).
		NotEmptyString("title", validation.Message("title is required")).
		MaxLength("title", 200).
		AllowEmptyString("description").MaxLength("description", 65535).
		InList("status", ValidTaskStatuses, validation.Message("invalid task status")).
		InList("priority", ValidTaskPriorities, validation.Message("invalid task priority")).
		AllowEmptyString("due_date").MaxLength("due_date", 32))
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{Field: "deleted_at"})
	return t
}

// NewLabelsTable constructs LabelsTable with unique label names and hex colors.
func NewLabelsTable() *LabelsTable {
	t := &LabelsTable{
		Table: orm.NewTable[Label](orm.TableConfig{
			Alias:        "Labels",
			Table:        "labels",
			DisplayField: []string{"name"},
		}),
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if s, ok := data["name"].(string); ok {
			data["name"] = strings.TrimSpace(s)
		}
		if opts.IsNew {
			orm.ApplyStringDefault(data, "color", "#3b82f6")
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("name", validation.On(validation.OnCreate)).
		NotEmptyString("name", validation.Message("name is required")).
		MaxLength("name", 64).
		MaxLength("color", 16))
	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[Label]) error {
		rules.Add(rules.IsUnique([]string{"name"}, "A label with this name already exists"))
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// SetTaskLabels atomically replaces the labels attached to a task and returns them.
func (t *Tables) SetTaskLabels(ctx context.Context, taskID int, ownerScopeID *int, labelIDs []int) ([]Label, error) {
	var out []Label
	err := t.Tasks.Transactional(ctx, func(txCtx context.Context) error {
		task, err := t.Tasks.GetForUpdate(txCtx, taskID)
		if err != nil {
			return err
		}
		if ownerScopeID != nil && (task.AssignedToID == nil || *task.AssignedToID != *ownerScopeID) {
			return ErrForbidden
		}
		conn, err := t.Tasks.Connection()
		if err != nil {
			return err
		}
		if _, err := conn.Execute(txCtx, "DELETE FROM task_labels WHERE task_id = ?", task.ID); err != nil {
			return err
		}
		seen := make(map[int]bool, len(labelIDs))
		for _, lid := range labelIDs {
			if lid <= 0 || seen[lid] {
				continue
			}
			seen[lid] = true
			lbl, err := t.Labels.Get(txCtx, lid)
			if err != nil {
				return err
			}
			if _, err := conn.Execute(txCtx, "INSERT INTO task_labels (task_id, label_id) VALUES (?, ?)", task.ID, lbl.ID); err != nil {
				return err
			}
			out = append(out, *lbl)
		}
		return nil
	})
	return out, err
}

// CompleteTask marks a task completed atomically.
func (t *Tables) CompleteTask(ctx context.Context, taskID int, ownerScopeID *int) (*Task, error) {
	var updated *Task
	err := t.Tasks.Transactional(ctx, func(txCtx context.Context) error {
		task, err := t.Tasks.GetForUpdate(txCtx, taskID)
		if err != nil {
			return err
		}
		if ownerScopeID != nil && (task.AssignedToID == nil || *task.AssignedToID != *ownerScopeID) {
			return ErrForbidden
		}
		now := time.Now().UTC().Truncate(time.Second)
		task.Status = TaskStatusCompleted
		task.CompletedAt = &now
		if err := t.Tasks.SaveOrFail(txCtx, task); err != nil {
			return err
		}
		updated = task
		return nil
	})
	return updated, err
}
