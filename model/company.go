package model

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Company represents an organization grouping leads, customers, and deals.
type Company struct {
	orm.Entity
	ID         int        `json:"id"`
	Name       string     `json:"name"`
	Domain     *string    `json:"domain,omitempty"`
	Industry   string     `json:"industry"`
	Website    string     `json:"website"`
	Phone      string     `json:"phone"`
	Address    string     `json:"address"`
	City       string     `json:"city"`
	State      string     `json:"state"`
	Country    string     `json:"country"`
	PostalCode string     `json:"postal_code"`
	Notes      string     `json:"notes"`
	OwnerID    *int       `json:"owner_id,omitempty"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Accessible restricts mass-assignable fields on Company.
func (Company) Accessible() map[string]bool {
	return map[string]bool{
		"name": true, "domain": true, "industry": true, "website": true,
		"phone": true, "address": true, "city": true, "state": true,
		"country": true, "postal_code": true, "notes": true,
	}
}

// CompaniesTable is the ORM gateway to the companies table.
type CompaniesTable struct {
	*orm.Table[Company]
}

// NormalizeDomain canonicalizes company domains (lowercase host, stripping scheme/www/path).
func NormalizeDomain(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			s = u.Hostname()
		}
	} else {
		s = strings.SplitN(s, "/", 2)[0]
		s = strings.SplitN(s, ":", 2)[0]
	}
	s = strings.TrimPrefix(s, "www.")
	return strings.Trim(s, ". ")
}

// NewCompaniesTable constructs CompaniesTable with domain normalization, uniqueness,
// timestamps, and soft-delete unlinking of leads/customers/deals.
func NewCompaniesTable() *CompaniesTable {
	t := &CompaniesTable{
		Table: orm.NewTable[Company](orm.TableConfig{
			Alias:        "Companies",
			Table:        "companies",
			DisplayField: []string{"name"},
		}),
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, _ *orm.MarshalEventOptions) error {
		if raw, ok := data["domain"].(string); ok {
			norm := NormalizeDomain(raw)
			if norm == "" {
				data["domain"] = nil
			} else {
				data["domain"] = norm
			}
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("name", validation.On(validation.OnCreate)).
		NotEmptyString("name", validation.Message("name is required")).
		MaxLength("name", 180).
		AllowEmptyString("domain").
		MaxLength("domain", 255).
		AllowEmptyString("industry").MaxLength("industry", 120).
		AllowEmptyString("website").MaxLength("website", 255).
		AllowEmptyString("phone").MaxLength("phone", 64).
		AllowEmptyString("address").MaxLength("address", 255).
		AllowEmptyString("city").MaxLength("city", 120).
		AllowEmptyString("state").MaxLength("state", 120).
		AllowEmptyString("country").MaxLength("country", 120).
		AllowEmptyString("postal_code").MaxLength("postal_code", 32).
		AllowEmptyString("notes").MaxLength("notes", 65535))

	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[Company]) error {
		rules.Add(rules.IsUnique([]string{"domain"}, "A company with this domain already exists"))
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{
		Field: "deleted_at",
		Scrub: func(ctx context.Context, entity any) error {
			c, ok := entity.(*Company)
			if !ok {
				return nil
			}
			// Release unique domain and unlink leads/customers/deals so business history stays intact.
			c.Domain = nil
			conn, err := t.Connection()
			if err != nil {
				return err
			}
			for _, tbl := range []string{"leads", "customers", "deals"} {
				if _, err := conn.Execute(ctx, "UPDATE "+tbl+" SET company_id = NULL WHERE company_id = ?", c.ID); err != nil {
					return err
				}
			}
			return nil
		},
	})
	return t
}
