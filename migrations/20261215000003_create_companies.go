package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateCompanies creates the companies table with normalized domain uniqueness.
type CreateCompanies struct{ migrations.BaseMigration }

// Change creates companies; rolling back drops it.
func (m *CreateCompanies) Change(ctx context.Context) error {
	return m.Table("companies", nil).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 180, "null": false}).
		AddColumn("domain", migrations.TypeString, migrations.Options{"limit": 255, "null": true}).
		AddColumn("industry", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("website", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("phone", migrations.TypeString, migrations.Options{"limit": 64, "null": false, "default": ""}).
		AddColumn("address", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("city", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("state", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("country", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("postal_code", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": ""}).
		AddColumn("notes", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("owner_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"domain"}, migrations.Options{"name": "idx_companies_domain", "unique": true}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_companies_deleted_at"}).
		Create(ctx)
}
