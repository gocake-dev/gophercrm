package model

import (
	"context"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Ticket statuses and priorities.
const (
	TicketStatusOpen       = "open"
	TicketStatusInProgress = "in_progress"
	TicketStatusWaiting    = "waiting"
	TicketStatusResolved   = "resolved"
	TicketStatusClosed     = "closed"

	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
	PriorityUrgent = "urgent"
)

var (
	ValidTicketStatuses   = []any{TicketStatusOpen, TicketStatusInProgress, TicketStatusWaiting, TicketStatusResolved, TicketStatusClosed}
	ValidTicketPriorities = []any{PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent}
)

// Ticket represents a customer support ticket.
type Ticket struct {
	orm.Entity
	ID           int        `json:"id"`
	Subject      string     `json:"subject"`
	Description  string     `json:"description"`
	Status       string     `json:"status"`
	Priority     string     `json:"priority"`
	CustomerID   *int       `json:"customer_id,omitempty" orm:"customer_id"`
	AssignedToID *int       `json:"assigned_to_id,omitempty" orm:"assigned_to_id"`
	CreatedByID  *int       `json:"created_by_id,omitempty" orm:"created_by_id"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty" orm:"deleted_at"`
	CreatedAt    time.Time  `json:"created_at" orm:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Ticket.
func (Ticket) Accessible() map[string]bool {
	return map[string]bool{
		"subject": true, "description": true, "status": true,
		"priority": true, "customer_id": true,
	}
}

// TicketComment represents a public reply or internal note on a Ticket.
type TicketComment struct {
	orm.Entity
	ID         int       `json:"id"`
	TicketID   int       `json:"ticket_id" orm:"ticket_id"`
	AuthorID   *int      `json:"author_id,omitempty" orm:"author_id"`
	Body       string    `json:"body"`
	IsInternal bool      `json:"is_internal" orm:"is_internal"`
	CreatedAt  time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt  time.Time `json:"updated_at" orm:"updated_at"`
}

// TicketsTable is the ORM gateway to tickets and ticket_comments.
type TicketsTable struct {
	*orm.Table[Ticket]
	Comments *orm.Table[TicketComment]
}

// NewTicketsTable constructs TicketsTable and its Comments gateway.
func NewTicketsTable() *TicketsTable {
	comments := orm.NewTable[TicketComment](orm.TableConfig{
		Alias: "TicketComments",
		Table: "ticket_comments",
	})
	comments.AddBehavior("Timestamp", orm.TimestampsAt())
	comments.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("body", validation.On(validation.OnCreate)).
		NotEmptyString("body", validation.Message("comment body is required")).
		MaxLength("body", 65535))

	t := &TicketsTable{
		Table: orm.NewTable[Ticket](orm.TableConfig{
			Alias:        "Tickets",
			Table:        "tickets",
			DisplayField: []string{"subject"},
		}),
		Comments: comments,
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if opts.IsNew {
			orm.ApplyStringDefault(data, "status", TicketStatusOpen)
			orm.ApplyStringDefault(data, "priority", PriorityMedium)
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("subject", validation.On(validation.OnCreate)).
		NotEmptyString("subject", validation.Message("subject is required")).
		MaxLength("subject", 200).
		AllowEmptyString("description").MaxLength("description", 65535).
		InList("status", ValidTicketStatuses, validation.Message("invalid ticket status")).
		InList("priority", ValidTicketPriorities, validation.Message("invalid ticket priority")))

	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{Field: "deleted_at"})
	return t
}
