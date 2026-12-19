package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/cakehttp/client"
	"github.com/gocake-dev/gocake/jobs"
	"github.com/gocake-dev/gocake/mailer"
)

// Outbound configures how the application reaches the outside world.
type Outbound struct {
	// Egress restricts the destinations of webhook deliveries.
	Egress client.EgressPolicy
	// Mail sends the queued emails.
	Mail mailer.Transport
	// MailFrom is the sender address of the emails.
	MailFrom string
	// PublicBaseURL is the origin of the UI, used in the links of emails.
	PublicBaseURL string
}

// Background jobs.
const (
	JobWebhookDeliver  = "crm.webhook.deliver"
	JobAutomationRun   = "crm.automation.run"
	JobAutomationDaily = "crm.automation.daily"
)

// Webhook delivery states.
const (
	DeliveryPending   = "pending"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// webhookMaxAttempts is how often a failing delivery is tried in all.
const webhookMaxAttempts = 5

type webhookDeliverPayload struct {
	DeliveryID int `json:"delivery_id"`
}

type automationRunPayload struct {
	RuleID     int    `json:"rule_id"`
	EntityType string `json:"entity_type"`
	EntityID   int    `json:"entity_id"`
	// Fields are the record's text values when the event happened.
	Fields map[string]string `json:"fields"`
}

// JobRegistry returns the handlers of the application's background jobs.
func (t *Tables) JobRegistry() *jobs.Registry {
	reg := jobs.NewRegistry()
	jobs.Register(reg, JobDomainEvent, t.dispatchDomainEvent)
	jobs.Register(reg, JobWebhookDeliver, func(ctx context.Context, p webhookDeliverPayload) error {
		_, err := t.DeliverWebhook(ctx, p.DeliveryID)
		return err
	})
	jobs.Register(reg, JobAutomationRun, t.runQueuedAutomation)
	jobs.Register(reg, JobAutomationDaily, func(ctx context.Context, _ struct{}) error {
		return t.queueTriggeredAutomations(ctx, DomainEvent{Event: EventSchedulerDaily, EntityType: AutomationEntitySchedule})
	})
	jobs.Register(reg, JobAEORun, t.HandleAEORunJob)
	mailer.RegisterJob(reg, t.Outbound.Mail)
	return reg
}

// dispatchDomainEvent queues a delivery for every webhook subscribed to ev
// and a run of every automation rule it triggers, in one transaction: a
// retry after a failure queues nothing twice.
func (t *Tables) dispatchDomainEvent(ctx context.Context, ev DomainEvent) error {
	return t.Webhooks.Transactional(ctx, func(txCtx context.Context) error {
		if err := t.queueWebhookDeliveries(txCtx, ev); err != nil {
			return err
		}
		return t.queueTriggeredAutomations(txCtx, ev)
	})
}

func (t *Tables) queueWebhookDeliveries(ctx context.Context, ev DomainEvent) error {
	hooks, err := t.Webhooks.Find().Where(map[string]any{"Webhooks.is_active": true}).All(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	for i := range hooks {
		if !hooks[i].Subscribes(ev.Event) {
			continue
		}
		if _, err := t.queueWebhookDelivery(ctx, &hooks[i], ev.Event, body); err != nil {
			return err
		}
	}
	return nil
}

// queueWebhookDelivery records a pending delivery of body to w and queues
// the job that sends it.
func (t *Tables) queueWebhookDelivery(ctx context.Context, w *Webhook, eventName string, body []byte) (*WebhookDelivery, error) {
	d := &WebhookDelivery{
		WebhookID:   w.ID,
		Event:       eventName,
		PayloadJSON: string(body),
		Signature:   SignWebhookPayload(w.Secret, body),
		Status:      DeliveryPending,
		CreatedAt:   time.Now().UTC().Truncate(time.Second),
	}
	err := t.Webhooks.Transactional(ctx, func(txCtx context.Context) error {
		if err := t.Webhooks.Deliveries.SaveOrFail(txCtx, d); err != nil {
			return err
		}
		queue, err := t.Queue()
		if err != nil {
			return err
		}
		_, err = queue.Enqueue(txCtx, JobWebhookDeliver, webhookDeliverPayload{DeliveryID: d.ID}, jobs.WithMaxAttempts(webhookMaxAttempts))
		return err
	})
	return d, err
}

// DeliverWebhook makes one attempt to send a recorded delivery and stores
// its outcome. The error it returns makes the job queue try again; a
// delivery whose webhook is gone or inactive is dropped.
func (t *Tables) DeliverWebhook(ctx context.Context, deliveryID int) (*WebhookDelivery, error) {
	d, err := t.Webhooks.Deliveries.Get(ctx, deliveryID)
	if err != nil {
		return nil, jobs.Discard(err)
	}
	w, err := t.Webhooks.Get(ctx, d.WebhookID)
	if err != nil {
		return nil, jobs.Discard(err)
	}
	if !w.IsActive {
		d.Status = DeliveryFailed
		d.LastError = "webhook is inactive"
		_ = t.Webhooks.Deliveries.SaveOrFail(ctx, d)
		return d, jobs.Discard(errors.New("webhook is inactive"))
	}
	return d, t.sendWebhook(ctx, w, d)
}

// sendWebhook POSTs d to w's URL, signed with w's secret, and saves the
// status code or the error of the attempt on d.
func (t *Tables) sendWebhook(ctx context.Context, w *Webhook, d *WebhookDelivery) error {
	headers := map[string]string{
		"User-Agent":           "GopherCRM-Webhooks/2",
		"X-GopherCRM-Event":    d.Event,
		"X-GopherCRM-Delivery": strconv.Itoa(d.ID),
	}
	d.Signature = SignWebhookPayload(w.Secret, []byte(d.PayloadJSON))
	headers["X-GopherCRM-Signature"] = d.Signature
	if w.PreviousSecret != "" {
		headers["X-GopherCRM-Signature-Previous"] = SignWebhookPayload(w.PreviousSecret, []byte(d.PayloadJSON))
	}
	egress := t.Outbound.Egress
	resp, sendErr := client.New(map[string]any{"egress_policy": &egress, "timeout": 10, "redirect": 0}).
		PostContext(ctx, w.URL, d.PayloadJSON, client.Options{Type: "json", Headers: headers})

	d.Attempts++
	d.Status, d.StatusCode, d.LastError = DeliveryDelivered, 0, ""
	switch {
	case sendErr != nil:
		d.Status, d.LastError = DeliveryFailed, truncate(sendErr.Error(), 255)
	case !resp.IsSuccess():
		d.StatusCode = resp.StatusCode()
		d.Status, d.LastError = DeliveryFailed, fmt.Sprintf("endpoint answered HTTP %d", d.StatusCode)
		sendErr = errors.New(d.LastError)
	default:
		d.StatusCode = resp.StatusCode()
	}
	if err := t.Webhooks.Deliveries.SaveOrFail(ctx, d); err != nil {
		return err
	}
	return sendErr
}

// PingWebhook sends a signed webhook.ping to the webhook at once and
// returns the recorded delivery, failed or not.
func (t *Tables) PingWebhook(ctx context.Context, w *Webhook) (*WebhookDelivery, error) {
	body, err := json.Marshal(DomainEvent{
		Event:      EventWebhookPing,
		EntityType: "webhook",
		EntityID:   w.ID,
		OccurredAt: time.Now().UTC().Truncate(time.Second),
		Data:       json.RawMessage(`{}`),
	})
	if err != nil {
		return nil, err
	}
	d := &WebhookDelivery{
		WebhookID:   w.ID,
		Event:       EventWebhookPing,
		PayloadJSON: string(body),
		Signature:   SignWebhookPayload(w.Secret, body),
		Status:      DeliveryPending,
		CreatedAt:   time.Now().UTC().Truncate(time.Second),
	}
	if err := t.Webhooks.Deliveries.SaveOrFail(ctx, d); err != nil {
		return nil, err
	}
	if err := t.sendWebhook(ctx, w, d); err != nil && d.Status != DeliveryFailed {
		return nil, err
	}
	return d, nil
}

// sendFormConfirmation queues the double opt-in email of a pending
// submission: a link to the UI page that confirms it.
func (t *Tables) sendFormConfirmation(ctx context.Context, form *WebForm, sub *FormSubmission, to string) error {
	msg, err := mailer.NewMessage()
	if err != nil {
		return err
	}
	if _, err := msg.SetFrom(t.Outbound.MailFrom); err != nil {
		return err
	}
	if _, err := msg.SetTo(to); err != nil {
		return err
	}
	msg.SetSubject("Please confirm your request: " + form.Name)
	link := strings.TrimRight(t.Outbound.PublicBaseURL, "/") + "/public/forms/confirm/" + url.PathEscape(sub.ConfirmToken)
	if _, err := msg.SetBodyText("Please confirm your request by opening this link:\n\n" + link + "\n\nIf you did not send it, ignore this email."); err != nil {
		return err
	}
	queue, err := t.Queue()
	if err != nil {
		return err
	}
	_, err = mailer.DeliverLater(ctx, queue, msg)
	return err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
