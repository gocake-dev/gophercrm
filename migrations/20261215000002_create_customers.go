package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateCustomers creates the customers table aligned with GopherCRM 1.0's BackendCustomer contract.
type CreateCustomers struct{ migrations.BaseMigration }

// Change creates customers; rolling back drops it.
func (m *CreateCustomers) Change(ctx context.Context) error {
	return m.Table("customers", nil).
		AddColumn("first_name", migrations.TypeString, migrations.Options{"limit": 120, "null": false}).
		AddColumn("last_name", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("email", migrations.TypeString, migrations.Options{"limit": 255, "null": false}).
		AddColumn("phone", migrations.TypeString, migrations.Options{"limit": 64, "null": false, "default": ""}).
		AddColumn("company", migrations.TypeString, migrations.Options{"limit": 180, "null": false, "default": ""}).
		AddColumn("website", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("address", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("city", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("state", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("country", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("postal_code", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": ""}).
		AddColumn("notes", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("assigned_to_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("company_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("source_lead_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"email"}, migrations.Options{"unique": true, "name": "idx_customers_email"}).
		AddIndex([]string{"source_lead_id"}, migrations.Options{"unique": true, "name": "idx_customers_source_lead_id"}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_customers_deleted_at"}).
		Create(ctx)
}
