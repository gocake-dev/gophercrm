package model

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/database"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Typed domain errors returned by Tables.ConvertLead (HTTP-agnostic).
var (
	ErrInvalidLeadID         = errors.New("invalid lead ID")
	ErrLeadAlreadyConverted  = errors.New("lead is already converted")
	ErrLeadMissingEmail      = errors.New("lead must have a valid email address before conversion")
	ErrCustomerEmailConflict = errors.New("a customer with this email already exists")
	ErrCustomerConflict      = errors.New("customer conflict")
)

// CustomerValidationError wraps customer field validation errors encountered during conversion.
type CustomerValidationError struct {
	Errors validation.Errors
}

func (e *CustomerValidationError) Error() string {
	return "customer validation failed during lead conversion"
}

// LeadConversion is the typed result of a completed Lead -> Customer conversion.
type LeadConversion struct {
	Lead     *Lead     `json:"lead"`
	Customer *Customer `json:"customer"`
}

// ConvertLead atomically converts lead id into a Customer inside a single
// transaction with dialect-aware locking, optional owner-scope enforcement,
// durable source_lead_id linkage, canonical email validation, and accurate
// persistence error classification.
func (t *Tables) ConvertLead(ctx context.Context, id int, ownerScopeID *int) (*LeadConversion, error) {
	if id <= 0 {
		return nil, ErrInvalidLeadID
	}

	var result *LeadConversion
	err := t.Leads.Transactional(ctx, func(txCtx context.Context) error {
		lead, err := t.Leads.GetForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if ownerScopeID != nil && (lead.OwnerID == nil || *lead.OwnerID != *ownerScopeID) {
			return ErrForbidden
		}
		if lead.Status == LeadStatusConverted || lead.ConvertedAt != nil {
			return ErrLeadAlreadyConverted
		}
		email := strings.ToLower(strings.TrimSpace(lead.Email))
		if email == "" {
			return ErrLeadMissingEmail
		}

		data := orm.Extract(lead, []string{
			"first_name", "last_name", "phone", "company", "notes", "company_id",
		}, false)
		data["email"] = email

		customer, err := t.Customers.NewEntity(txCtx, data)
		if err != nil {
			return err
		}
		if customer.HasErrors() {
			return &CustomerValidationError{Errors: customer.Errors()}
		}
		customer.AssignedToID = lead.OwnerID
		sourceLeadID := lead.ID
		customer.SourceLeadID = &sourceLeadID

		if err := t.Customers.SaveOrFail(txCtx, customer); err != nil {
			if database.IsUniqueViolation(err) {
				return ErrCustomerConflict
			}
			var failed *orm.PersistenceFailedError
			if errors.As(err, &failed) {
				if failed.HasRule("email", "_isUnique") {
					return ErrCustomerEmailConflict
				}
				if errs := failed.ValidationErrors(); len(errs) > 0 {
					return &CustomerValidationError{Errors: errs}
				}
			}
			return err
		}

		now := time.Now().UTC().Truncate(time.Second)
		lead.Status = LeadStatusConverted
		lead.ConvertedAt = &now
		if err := t.Leads.SaveOrFail(txCtx, lead, orm.WithOption(conversionSaveOption, true)); err != nil {
			return err
		}

		result = &LeadConversion{Lead: lead, Customer: customer}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
