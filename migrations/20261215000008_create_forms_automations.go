package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateFormsAndAutomations creates web_forms, form_submissions, automation_rules, and automation_runs.
type CreateFormsAndAutomations struct{ migrations.BaseMigration }

// Change creates the web forms and follow-up automation tables.
func (m *CreateFormsAndAutomations) Change(ctx context.Context) error {
	if err := m.Table("web_forms", nil).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 160, "null": false}).
		AddColumn("slug", migrations.TypeString, migrations.Options{"limit": 80, "null": false}).
		AddColumn("target_type", migrations.TypeString, migrations.Options{"limit": 16, "null": false, "default": "lead"}).
		AddColumn("fields_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("allowed_origins", migrations.TypeString, migrations.Options{"limit": 500, "null": false, "default": ""}).
		AddColumn("double_opt_in", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddColumn("min_submit_seconds", migrations.TypeInteger, migrations.Options{"null": false, "default": 2}).
		AddColumn("is_active", migrations.TypeBoolean, migrations.Options{"null": false, "default": true}).
		AddColumn("owner_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"slug"}, migrations.Options{"name": "idx_web_forms_slug", "unique": true}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("form_submissions", nil).
		AddColumn("form_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("payload_json", migrations.TypeText, migrations.Options{"null": false}).
		AddColumn("status", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "accepted"}).
		AddColumn("confirm_token", migrations.TypeString, migrations.Options{"limit": 64, "null": false, "default": ""}).
		AddColumn("is_spam", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddColumn("lead_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("ticket_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("created_at", migrations.TypeTimestamp, migrations.Options{"null": false}).
		AddIndex([]string{"form_id"}, migrations.Options{"name": "idx_form_submissions_form_id"}).
		AddIndex([]string{"confirm_token"}, migrations.Options{"name": "idx_form_submissions_confirm_token"}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("automation_rules", nil).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 160, "null": false}).
		AddColumn("trigger_event", migrations.TypeString, migrations.Options{"limit": 64, "null": false}).
		AddColumn("conditions_json", migrations.TypeText, migrations.Options{"null": false, "default": "{}"}).
		AddColumn("steps_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("is_active", migrations.TypeBoolean, migrations.Options{"null": false, "default": true}).
		AddColumn("owner_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		Create(ctx); err != nil {
		return err
	}
	return m.Table("automation_runs", nil).
		AddColumn("rule_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("entity_type", migrations.TypeString, migrations.Options{"limit": 32, "null": false}).
		AddColumn("entity_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("dry_run", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddColumn("status", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "completed"}).
		AddColumn("log_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("created_at", migrations.TypeTimestamp, migrations.Options{"null": false}).
		AddIndex([]string{"rule_id"}, migrations.Options{"name": "idx_automation_runs_rule_id"}).
		Create(ctx)
}
