package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateAdminAndIntegrations creates custom_roles, audit_logs, webhooks,
// webhook_deliveries, settings, and notifications tables.
type CreateAdminAndIntegrations struct{ migrations.BaseMigration }

// Change creates the administration and integration tables.
func (m *CreateAdminAndIntegrations) Change(ctx context.Context) error {
	if err := m.Table("custom_roles", nil).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 64, "null": false}).
		AddColumn("description", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("permissions_json", migrations.TypeText, migrations.Options{"null": false, "default": "{}"}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"name"}, migrations.Options{"name": "idx_custom_roles_name", "unique": true}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("audit_logs", nil).
		AddColumn("category", migrations.TypeString, migrations.Options{"limit": 32, "null": false}).
		AddColumn("actor_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("target_user_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("action", migrations.TypeString, migrations.Options{"limit": 64, "null": false}).
		AddColumn("details_json", migrations.TypeText, migrations.Options{"null": false, "default": "{}"}).
		AddColumn("created_at", migrations.TypeTimestamp, migrations.Options{"null": false}).
		AddIndex([]string{"category"}, migrations.Options{"name": "idx_audit_logs_category"}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("webhooks", nil).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 120, "null": false}).
		AddColumn("url", migrations.TypeString, migrations.Options{"limit": 500, "null": false}).
		AddColumn("events_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("secret", migrations.TypeString, migrations.Options{"limit": 128, "null": false}).
		AddColumn("previous_secret", migrations.TypeString, migrations.Options{"limit": 128, "null": false, "default": ""}).
		AddColumn("is_active", migrations.TypeBoolean, migrations.Options{"null": false, "default": true}).
		AddColumn("owner_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("webhook_deliveries", nil).
		AddColumn("webhook_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("event", migrations.TypeString, migrations.Options{"limit": 64, "null": false}).
		AddColumn("payload_json", migrations.TypeText, migrations.Options{"null": false}).
		AddColumn("signature", migrations.TypeString, migrations.Options{"limit": 128, "null": false}).
		AddColumn("status", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "delivered"}).
		AddColumn("status_code", migrations.TypeInteger, migrations.Options{"null": false, "default": 200}).
		AddColumn("created_at", migrations.TypeTimestamp, migrations.Options{"null": false}).
		AddIndex([]string{"webhook_id"}, migrations.Options{"name": "idx_webhook_deliveries_webhook_id"}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("settings", nil).
		AddColumn("category", migrations.TypeString, migrations.Options{"limit": 64, "null": false, "default": "general"}).
		AddColumn("setting_key", migrations.TypeString, migrations.Options{"limit": 128, "null": false}).
		AddColumn("value", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("default_value", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"setting_key"}, migrations.Options{"name": "idx_settings_key", "unique": true}).
		Create(ctx); err != nil {
		return err
	}
	return m.Table("notifications", nil).
		AddColumn("user_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("title", migrations.TypeString, migrations.Options{"limit": 200, "null": false}).
		AddColumn("body", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("link", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("is_read", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"user_id", "is_read"}, migrations.Options{"name": "idx_notifications_user_read"}).
		Create(ctx)
}
