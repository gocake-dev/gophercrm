package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateDeals creates deals and deal_stage_history tables for GopherCRM's 5-stage pipeline.
type CreateDeals struct{ migrations.BaseMigration }

// Change creates deals and deal_stage_history.
func (m *CreateDeals) Change(ctx context.Context) error {
	if err := m.Table("deals", nil).
		AddColumn("title", migrations.TypeString, migrations.Options{"limit": 200, "null": false}).
		AddColumn("stage", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "qualification"}).
		AddColumn("amount_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("currency", migrations.TypeString, migrations.Options{"limit": 8, "null": false, "default": "USD"}).
		AddColumn("probability", migrations.TypeInteger, migrations.Options{"null": false, "default": 20}).
		AddColumn("lost_reason", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("expected_close_date", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": ""}).
		AddColumn("notes", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("company_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("customer_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("lead_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("owner_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"stage"}, migrations.Options{"name": "idx_deals_stage"}).
		AddIndex([]string{"owner_id"}, migrations.Options{"name": "idx_deals_owner_id"}).
		AddIndex([]string{"company_id"}, migrations.Options{"name": "idx_deals_company_id"}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_deals_deleted_at"}).
		Create(ctx); err != nil {
		return err
	}
	return m.Table("deal_stage_history", nil).
		AddColumn("deal_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("from_stage", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": ""}).
		AddColumn("to_stage", migrations.TypeString, migrations.Options{"limit": 32, "null": false}).
		AddColumn("changed_by_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("changed_at", migrations.TypeTimestamp, migrations.Options{"null": false}).
		AddIndex([]string{"deal_id"}, migrations.Options{"name": "idx_deal_stage_history_deal_id"}).
		Create(ctx)
}
