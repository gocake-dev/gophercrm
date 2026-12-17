package model

import (
	"context"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Product represents an item in GopherCRM's product catalogue.
type Product struct {
	orm.Entity
	ID             int        `json:"id"`
	Name           string     `json:"name"`
	SKU            string     `json:"sku"`
	Description    string     `json:"description"`
	UnitPriceMinor int64      `json:"unit_price_minor" orm:"unit_price_minor"`
	Currency       string     `json:"currency"`
	TaxRateBPS     int        `json:"tax_rate_bps" orm:"tax_rate_bps"`
	IsActive       bool       `json:"is_active" orm:"is_active"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty" orm:"deleted_at"`
	CreatedAt      time.Time  `json:"created_at" orm:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Product.
func (Product) Accessible() map[string]bool {
	return map[string]bool{
		"name": true, "sku": true, "description": true,
		"unit_price_minor": true, "currency": true, "tax_rate_bps": true, "is_active": true,
	}
}

// ProductsTable is the ORM gateway to products.
type ProductsTable struct {
	*orm.Table[Product]
}

// NewProductsTable constructs ProductsTable with SKU uniqueness and pricing validation.
func NewProductsTable() *ProductsTable {
	t := &ProductsTable{
		Table: orm.NewTable[Product](orm.TableConfig{
			Alias:        "Products",
			Table:        "products",
			DisplayField: []string{"name"},
		}),
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if sku, ok := data["sku"].(string); ok {
			data["sku"] = strings.ToUpper(strings.TrimSpace(sku))
		}
		if cur, ok := data["currency"].(string); ok && strings.TrimSpace(cur) != "" {
			data["currency"] = strings.ToUpper(strings.TrimSpace(cur))
		}
		if opts.IsNew {
			orm.ApplyStringDefault(data, "currency", "USD")
			if _, ok := data["is_active"]; !ok {
				data["is_active"] = true
			}
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("name", validation.On(validation.OnCreate)).
		NotEmptyString("name", validation.Message("name is required")).
		MaxLength("name", 180).
		RequirePresence("sku", validation.On(validation.OnCreate)).
		NotEmptyString("sku", validation.Message("sku is required")).
		MaxLength("sku", 64).
		GreaterThanOrEqual("unit_price_minor", 0, validation.Message("unit_price_minor must be >= 0")).
		Range("tax_rate_bps", 0, 10000, validation.Message("tax_rate_bps must be 0..10000")).
		MaxLength("currency", 8).
		AllowEmptyString("description").MaxLength("description", 65535))

	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[Product]) error {
		rules.Add(rules.IsUnique([]string{"sku"}, "A product with this SKU already exists"))
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{Field: "deleted_at"})
	return t
}
