package model

import (
	"context"
	"fmt"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Lead statuses matching GopherCRM.
const (
	LeadStatusNew         = "new"
	LeadStatusContacted   = "contacted"
	LeadStatusQualified   = "qualified"
	LeadStatusUnqualified = "unqualified"
	LeadStatusConverted   = "converted"
	LeadStatusLost        = "lost"
)

// ValidLeadStatuses enumerates allowed lead status values.
var ValidLeadStatuses = []any{
	LeadStatusNew,
	LeadStatusContacted,
	LeadStatusQualified,
	LeadStatusUnqualified,
	LeadStatusConverted,
	LeadStatusLost,
}

// conversionSaveOption is a trusted internal save option supplied exclusively by
// Tables.ConvertLead so external create/edit endpoints cannot forge or undo conversion.
const conversionSaveOption = "gophercrm.conversion"

// Lead represents a sales lead.
type Lead struct {
	orm.Entity
	ID          int        `json:"id"`
	FirstName   string     `json:"first_name"`
	LastName    string     `json:"last_name"`
	Email       string     `json:"email"`
	Phone       string     `json:"phone"`
	Company     string     `json:"company"`
	Status      string     `json:"status"`
	Source      string     `json:"source"`
	Notes       string     `json:"notes"`
	OwnerID     *int       `json:"owner_id,omitempty"`
	CompanyID   *int       `json:"company_id,omitempty"`
	ConvertedAt *time.Time `json:"converted_at,omitempty"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Accessible restricts mass-assignable fields on Lead (owner_id and converted_at
// are server-owned and excluded from ordinary client writes).
func (Lead) Accessible() map[string]bool {
	return map[string]bool{
		"first_name": true,
		"last_name":  true,
		"email":      true,
		"phone":      true,
		"company":    true,
		"status":     true,
		"source":     true,
		"notes":      true,
		"company_id": true,
	}
}

// LeadsTable is the ORM gateway to the leads table.
type LeadsTable struct {
	*orm.Table[Lead]
}

// NewLeadsTable constructs LeadsTable with create-aware defaults, conversion
// transition invariants, validation, timestamps, and GDPR soft-delete scrub.
func NewLeadsTable() *LeadsTable {
	t := &LeadsTable{
		Table: orm.NewTable[Lead](orm.TableConfig{
			Alias:        "Leads",
			Table:        "leads",
			DisplayField: []string{"first_name", "last_name"},
		}),
	}

	// Create-aware defaults & email canonicalization live in the model, not HTTP controllers.
	// Absent or blank strings default on create; non-string malformed types are left intact
	// so the validator rejects them rather than silently repairing invalid JSON.
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		orm.NormalizeEmail(data, "email")
		if opts.IsNew {
			orm.ApplyStringDefault(data, "status", LeadStatusNew)
			orm.ApplyStringDefault(data, "source", "manual")
		}
		return nil
	})

	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("first_name", validation.On(validation.OnCreate)).
		NotEmptyString("first_name", validation.Message("first_name is required")).
		MaxLength("first_name", 120).
		AllowEmptyString("last_name").
		MaxLength("last_name", 120).
		AllowEmptyString("email").
		Email("email", validation.Message("invalid email format")).
		MaxLength("email", 255).
		AllowEmptyString("phone").
		MaxLength("phone", 64).
		AllowEmptyString("company").
		MaxLength("company", 180).
		Scalar("status", validation.Message("status must be a string")).
		InList("status", ValidLeadStatuses, validation.Message("invalid lead status")).
		AllowEmptyString("source").
		Scalar("source", validation.Message("source must be a string")).
		MaxLength("source", 64).
		AllowEmptyString("notes").
		MaxLength("notes", 65535))

	// Enforce conversion transition invariants at the ORM persistence boundary so neither
	// POST /leads nor PUT /leads/{id} can create an already-converted lead or reopen one.
	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[Lead]) error {
		rules.AddCreate(orm.RuleInvoker[Lead]{
			Name:       "noDirectConvertedCreate",
			ErrorField: "status",
			Message:    "use POST /api/v1/leads/{id}/convert to convert a lead",
			Rule: func(ctx context.Context, e *Lead) (bool, error) {
				if e.Status == LeadStatusConverted {
					if allow, _ := orm.RuleOptions(ctx)[conversionSaveOption].(bool); !allow {
						return false, nil
					}
				}
				return true, nil
			},
		})

		rules.AddUpdate(orm.RuleInvoker[Lead]{
			Name:       "protectConvertedStatus",
			ErrorField: "status",
			Message:    "converted lead status can only transition via POST /api/v1/leads/{id}/convert",
			Rule: func(ctx context.Context, e *Lead) (bool, error) {
				if allow, _ := orm.RuleOptions(ctx)[conversionSaveOption].(bool); allow {
					return true, nil
				}
				origRaw, _ := orm.Original(e, "status")
				origStatus, _ := origRaw.(string)
				if e.Status == LeadStatusConverted && origStatus != LeadStatusConverted {
					return false, nil
				}
				if (origStatus == LeadStatusConverted || e.ConvertedAt != nil) && e.Status != LeadStatusConverted {
					return false, nil
				}
				return true, nil
			},
		})
		return nil
	})

	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{
		Field: "deleted_at",
		Scrub: func(_ context.Context, entity any) error {
			l, ok := entity.(*Lead)
			if !ok {
				return nil
			}
			l.FirstName = "Erased"
			l.LastName = ""
			l.Email = fmt.Sprintf("erased-lead-%d@redacted.invalid", l.ID)
			l.Phone = ""
			l.Company = ""
			l.Notes = ""
			return nil
		},
	})
	return t
}
