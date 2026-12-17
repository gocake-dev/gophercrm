package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateLeads creates the leads table aligned with GopherCRM 1.0's BackendLead contract.
type CreateLeads struct{ migrations.BaseMigration }

// Change creates leads; rolling back drops it.
func (m *CreateLeads) Change(ctx context.Context) error {
	return m.Table("leads", nil).
		AddColumn("first_name", migrations.TypeString, migrations.Options{"limit": 120, "null": false}).
		AddColumn("last_name", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("email", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("phone", migrations.TypeString, migrations.Options{"limit": 64, "null": false, "default": ""}).
		AddColumn("company", migrations.TypeString, migrations.Options{"limit": 180, "null": false, "default": ""}).
		AddColumn("status", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "new"}).
		AddColumn("source", migrations.TypeString, migrations.Options{"limit": 64, "null": false, "default": "manual"}).
		AddColumn("notes", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("owner_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("company_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("converted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"status"}, migrations.Options{"name": "idx_leads_status"}).
		AddIndex([]string{"email"}, migrations.Options{"name": "idx_leads_email"}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_leads_deleted_at"}).
		Create(ctx)
}
