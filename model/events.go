package model

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/jobs"
	"github.com/gocake-dev/gocake/orm"
)

// Domain events. Webhooks subscribe to them and automation rules trigger on
// them; EventSchedulerDaily is raised by the cron scheduler, not by a record.
const (
	EventLeadCreated      = "lead.created"
	EventLeadConverted    = "lead.converted"
	EventCustomerCreated  = "customer.created"
	EventDealCreated      = "deal.created"
	EventDealStageChanged = "deal.stage_changed"
	EventTicketCreated    = "ticket.created"
	EventQuoteSent        = "quote.sent"
	EventQuoteAccepted    = "quote.accepted"
	EventQuoteRejected    = "quote.rejected"
	EventFormSubmitted    = "form.submitted"
	EventSchedulerDaily   = "schedule.daily"
	EventWebhookPing      = "webhook.ping"
)

// DomainEvents lists the events a webhook may subscribe to.
var DomainEvents = []string{
	EventLeadCreated, EventLeadConverted, EventCustomerCreated, EventDealCreated, EventDealStageChanged,
	EventTicketCreated, EventQuoteSent, EventQuoteAccepted, EventQuoteRejected, EventFormSubmitted,
}

// AutomationTriggers lists the events an automation rule may trigger on.
var AutomationTriggers = []any{EventLeadCreated, EventDealStageChanged, EventTicketCreated, EventSchedulerDaily}

// JobDomainEvent is the background job that fans a DomainEvent out to
// webhooks and automation rules.
const JobDomainEvent = "crm.event"

// DomainEvent is the payload of a JobDomainEvent job and the body of the
// webhook deliveries it causes.
type DomainEvent struct {
	Event      string          `json:"event"`
	EntityType string          `json:"entity_type"`
	EntityID   int             `json:"entity_id"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
}

// Emit queues name for entity. Called in a save's transaction, the job is
// committed or rolled back with the write that caused it.
func (t *Tables) Emit(ctx context.Context, name, entityType string, entityID int, entity any) error {
	data, err := json.Marshal(entity)
	if err != nil {
		return err
	}
	queue, err := t.Queue()
	if err != nil {
		return err
	}
	_, err = queue.Enqueue(ctx, JobDomainEvent, DomainEvent{
		Event:      name,
		EntityType: entityType,
		EntityID:   entityID,
		OccurredAt: time.Now().UTC().Truncate(time.Second),
		Data:       data,
	})
	return err
}

// Queue returns the background job queue on the application's connection.
func (t *Tables) Queue() (*jobs.Queue, error) {
	conn, err := t.Users.Connection()
	if err != nil {
		return nil, err
	}
	return jobs.NewQueue(conn), nil
}

// wireDomainEvents makes the tables emit their domain events after a save.
func (t *Tables) wireDomainEvents() {
	t.Leads.OnAfterSave(func(ctx context.Context, _ *event.Event, l *Lead, isNew bool) error {
		if isNew {
			return t.Emit(ctx, EventLeadCreated, "lead", l.ID, l)
		}
		if l.Status == LeadStatusConverted && changedFrom(l, "status") != LeadStatusConverted {
			return t.Emit(ctx, EventLeadConverted, "lead", l.ID, l)
		}
		return nil
	})
	t.Customers.OnAfterSave(func(ctx context.Context, _ *event.Event, c *Customer, isNew bool) error {
		if !isNew {
			return nil
		}
		return t.Emit(ctx, EventCustomerCreated, "customer", c.ID, c)
	})
	t.Deals.OnAfterSave(func(ctx context.Context, _ *event.Event, d *Deal, isNew bool) error {
		if isNew {
			return t.Emit(ctx, EventDealCreated, "deal", d.ID, d)
		}
		if changedFrom(d, "stage") != d.Stage {
			return t.Emit(ctx, EventDealStageChanged, "deal", d.ID, d)
		}
		return nil
	})
	t.Tickets.OnAfterSave(func(ctx context.Context, _ *event.Event, tk *Ticket, isNew bool) error {
		if !isNew {
			return nil
		}
		return t.Emit(ctx, EventTicketCreated, "ticket", tk.ID, tk)
	})
	quoteEvents := map[string]string{
		QuoteStatusSent:     EventQuoteSent,
		QuoteStatusAccepted: EventQuoteAccepted,
		QuoteStatusRejected: EventQuoteRejected,
	}
	t.Quotes.OnAfterSave(func(ctx context.Context, _ *event.Event, q *Quote, isNew bool) error {
		name, ok := quoteEvents[q.Status]
		if !ok || (!isNew && changedFrom(q, "status") == q.Status) {
			return nil
		}
		return t.Emit(ctx, name, "quote", q.ID, q)
	})
	t.WebForms.Submissions.OnAfterSave(func(ctx context.Context, _ *event.Event, s *FormSubmission, isNew bool) error {
		if s.Status != SubmissionAccepted || (!isNew && changedFrom(s, "status") == SubmissionAccepted) {
			return nil
		}
		return t.Emit(ctx, EventFormSubmitted, "form_submission", s.ID, s)
	})
}

// changedFrom returns the value field had when entity was loaded, as a
// string ("" for a field that was not a string).
func changedFrom(entity any, field string) string {
	raw, _ := orm.Original(entity, field)
	s, _ := raw.(string)
	return s
}
