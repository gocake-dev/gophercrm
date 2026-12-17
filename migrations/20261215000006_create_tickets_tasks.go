package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateTicketsAndTasks creates tickets, ticket_comments, tasks, labels, and task_labels.
type CreateTicketsAndTasks struct{ migrations.BaseMigration }

// Change creates the support & task management tables.
func (m *CreateTicketsAndTasks) Change(ctx context.Context) error {
	if err := m.Table("tickets", nil).
		AddColumn("subject", migrations.TypeString, migrations.Options{"limit": 200, "null": false}).
		AddColumn("description", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("status", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "open"}).
		AddColumn("priority", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "medium"}).
		AddColumn("customer_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("assigned_to_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("created_by_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"status"}, migrations.Options{"name": "idx_tickets_status"}).
		AddIndex([]string{"priority"}, migrations.Options{"name": "idx_tickets_priority"}).
		AddIndex([]string{"customer_id"}, migrations.Options{"name": "idx_tickets_customer_id"}).
		AddIndex([]string{"assigned_to_id"}, migrations.Options{"name": "idx_tickets_assigned_to_id"}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_tickets_deleted_at"}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("ticket_comments", nil).
		AddColumn("ticket_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("author_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("body", migrations.TypeText, migrations.Options{"null": false}).
		AddColumn("is_internal", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"ticket_id"}, migrations.Options{"name": "idx_ticket_comments_ticket_id"}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("tasks", nil).
		AddColumn("title", migrations.TypeString, migrations.Options{"limit": 200, "null": false}).
		AddColumn("description", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("status", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "pending"}).
		AddColumn("priority", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "medium"}).
		AddColumn("due_date", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": ""}).
		AddColumn("completed_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddColumn("assigned_to_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("lead_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("customer_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("deal_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"status"}, migrations.Options{"name": "idx_tasks_status"}).
		AddIndex([]string{"assigned_to_id"}, migrations.Options{"name": "idx_tasks_assigned_to_id"}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_tasks_deleted_at"}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("labels", nil).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 64, "null": false}).
		AddColumn("color", migrations.TypeString, migrations.Options{"limit": 16, "null": false, "default": "#3b82f6"}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"name"}, migrations.Options{"name": "idx_labels_name", "unique": true}).
		Create(ctx); err != nil {
		return err
	}
	return m.Table("task_labels", nil).
		AddColumn("task_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("label_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddIndex([]string{"task_id", "label_id"}, migrations.Options{"name": "idx_task_labels_unique", "unique": true}).
		Create(ctx)
}
