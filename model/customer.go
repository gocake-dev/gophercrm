package model

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Customer represents a CRM customer account.
type Customer struct {
	orm.Entity
	ID           int        `json:"id"`
	FirstName    string     `json:"first_name"`
	LastName     string     `json:"last_name"`
	Email        string     `json:"email"`
	Phone        string     `json:"phone"`
	Company      string     `json:"company"`
	Website      string     `json:"website"`
	Address      string     `json:"address"`
	City         string     `json:"city"`
	State        string     `json:"state"`
	Country      string     `json:"country"`
	PostalCode   string     `json:"postal_code"`
	Notes        string     `json:"notes"`
	AssignedToID *int       `json:"assigned_to_id,omitempty"`
	CompanyID    *int       `json:"company_id,omitempty"`
	SourceLeadID *int       `json:"source_lead_id,omitempty"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Accessible restricts mass-assignable fields on Customer (assigned_to_id and
// source_lead_id are server-owned and excluded from ordinary client writes).
func (Customer) Accessible() map[string]bool {
	return map[string]bool{
		"first_name":  true,
		"last_name":   true,
		"email":       true,
		"phone":       true,
		"company":     true,
		"website":     true,
		"address":     true,
		"city":        true,
		"state":       true,
		"country":     true,
		"postal_code": true,
		"notes":       true,
		"company_id":  true,
	}
}

// CustomersTable is the ORM gateway to the customers table.
type CustomersTable struct {
	*orm.Table[Customer]
}

// NewCustomersTable constructs CustomersTable with canonicalized email uniqueness,
// validation, timestamps, and comprehensive GDPR Art. 17 PII scrubbing.
func NewCustomersTable() *CustomersTable {
	t := &CustomersTable{
		Table: orm.NewTable[Customer](orm.TableConfig{
			Alias:        "Customers",
			Table:        "customers",
			DisplayField: []string{"first_name", "last_name"},
		}),
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, _ *orm.MarshalEventOptions) error {
		orm.NormalizeEmail(data, "email")
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("first_name", validation.On(validation.OnCreate)).
		NotEmptyString("first_name", validation.Message("first_name is required")).
		MaxLength("first_name", 120).
		AllowEmptyString("last_name").
		MaxLength("last_name", 120).
		RequirePresence("email", validation.On(validation.OnCreate)).
		NotEmptyString("email", validation.Message("email is required")).
		Email("email", validation.Message("invalid email format")).
		Add("email", "reservedRedactedDomain", validation.Rule{
			Func: func(v any, _ *validation.Context) (bool, string) {
				s, ok := v.(string)
				return !ok || !strings.HasSuffix(strings.ToLower(strings.TrimSpace(s)), "@redacted.invalid"), ""
			},
			Message: "reserved email domain",
		}).
		MaxLength("email", 255).
		AllowEmptyString("phone").
		MaxLength("phone", 64).
		AllowEmptyString("company").
		MaxLength("company", 180).
		AllowEmptyString("website").
		MaxLength("website", 255).
		AllowEmptyString("address").
		MaxLength("address", 255).
		AllowEmptyString("city").
		MaxLength("city", 120).
		AllowEmptyString("state").
		MaxLength("state", 120).
		AllowEmptyString("country").
		MaxLength("country", 120).
		AllowEmptyString("postal_code").
		MaxLength("postal_code", 32).
		AllowEmptyString("notes").
		MaxLength("notes", 65535))

	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[Customer]) error {
		rules.Add(rules.IsUnique([]string{"email"}, "A customer with this email already exists"))
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{
		Field: "deleted_at",
		Scrub: func(_ context.Context, entity any) error {
			c, ok := entity.(*Customer)
			if !ok {
				return nil
			}
			c.FirstName = "Erased"
			c.LastName = ""
			c.Email = fmt.Sprintf("erased-customer-%d@redacted.invalid", c.ID)
			c.Phone = ""
			c.Company = ""
			c.Website = ""
			c.Address = ""
			c.City = ""
			c.State = ""
			c.Country = ""
			c.PostalCode = ""
			c.Notes = ""
			return nil
		},
	})
	return t
}
