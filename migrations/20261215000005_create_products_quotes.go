package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateProductsAndQuotes creates products, quotes, and quote_lines tables.
type CreateProductsAndQuotes struct{ migrations.BaseMigration }

// Change creates products, quotes, and quote_lines.
func (m *CreateProductsAndQuotes) Change(ctx context.Context) error {
	if err := m.Table("products", nil).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 180, "null": false}).
		AddColumn("sku", migrations.TypeString, migrations.Options{"limit": 64, "null": false}).
		AddColumn("description", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("unit_price_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("currency", migrations.TypeString, migrations.Options{"limit": 8, "null": false, "default": "USD"}).
		AddColumn("tax_rate_bps", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("is_active", migrations.TypeBoolean, migrations.Options{"null": false, "default": true}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"sku"}, migrations.Options{"name": "idx_products_sku", "unique": true}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_products_deleted_at"}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("quotes", nil).
		AddColumn("quote_number", migrations.TypeString, migrations.Options{"limit": 64, "null": false}).
		AddColumn("title", migrations.TypeString, migrations.Options{"limit": 200, "null": false}).
		AddColumn("status", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "draft"}).
		AddColumn("currency", migrations.TypeString, migrations.Options{"limit": 8, "null": false, "default": "USD"}).
		AddColumn("subtotal_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("tax_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("total_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("notes", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("valid_until", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": ""}).
		AddColumn("public_token", migrations.TypeString, migrations.Options{"limit": 64, "null": false}).
		AddColumn("customer_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("deal_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("owner_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"quote_number"}, migrations.Options{"name": "idx_quotes_number", "unique": true}).
		AddIndex([]string{"public_token"}, migrations.Options{"name": "idx_quotes_public_token", "unique": true}).
		AddIndex([]string{"status"}, migrations.Options{"name": "idx_quotes_status"}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_quotes_deleted_at"}).
		Create(ctx); err != nil {
		return err
	}
	return m.Table("quote_lines", nil).
		AddColumn("quote_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("product_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 200, "null": false}).
		AddColumn("quantity_milli", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 1000}).
		AddColumn("unit_price_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("discount_bps", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("tax_rate_bps", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("net_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("tax_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("gross_minor", migrations.TypeBigInteger, migrations.Options{"null": false, "default": 0}).
		AddIndex([]string{"quote_id"}, migrations.Options{"name": "idx_quote_lines_quote_id"}).
		Create(ctx)
}
