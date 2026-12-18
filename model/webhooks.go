package model

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Webhook defines an outbound signed HTTP webhook subscription.
type Webhook struct {
	orm.Entity
	ID             int       `json:"id"`
	Name           string    `json:"name"`
	URL            string    `json:"url"`
	EventsJSON     string    `json:"events_json" orm:"events_json"`
	Secret         string    `json:"-" orm:"secret"`
	PreviousSecret string    `json:"-" orm:"previous_secret"`
	IsActive       bool      `json:"is_active" orm:"is_active"`
	OwnerID        *int      `json:"owner_id,omitempty" orm:"owner_id"`
	CreatedAt      time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Webhook (secrets are server-generated).
func (Webhook) Accessible() map[string]bool {
	return map[string]bool{"name": true, "url": true, "events_json": true, "is_active": true}
}

// WebhookDelivery records one signed outbound webhook attempt.
type WebhookDelivery struct {
	orm.Entity
	ID          int       `json:"id"`
	WebhookID   int       `json:"webhook_id" orm:"webhook_id"`
	Event       string    `json:"event"`
	PayloadJSON string    `json:"payload_json" orm:"payload_json"`
	Signature   string    `json:"signature"`
	Status      string    `json:"status"`
	StatusCode  int       `json:"status_code" orm:"status_code"`
	Attempts    int       `json:"attempts"`
	LastError   string    `json:"last_error" orm:"last_error"`
	CreatedAt   time.Time `json:"created_at" orm:"created_at"`
}

// Subscribes reports whether w wants deliveries of eventName.
func (w *Webhook) Subscribes(eventName string) bool {
	var events []string
	if json.Unmarshal([]byte(w.EventsJSON), &events) != nil {
		return false
	}
	return slices.Contains(events, "*") || slices.Contains(events, eventName)
}

// validWebhookURL accepts an absolute http or https URL.
func validWebhookURL(v any, _ *validation.Context) (bool, string) {
	s, _ := v.(string)
	u, err := url.Parse(strings.TrimSpace(s))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "", ""
}

// validWebhookEvents accepts a JSON array of "*" and known domain events.
func validWebhookEvents(v any, _ *validation.Context) (bool, string) {
	s, _ := v.(string)
	var events []string
	if json.Unmarshal([]byte(s), &events) != nil || len(events) == 0 {
		return false, ""
	}
	for _, e := range events {
		if e != "*" && !slices.Contains(DomainEvents, e) {
			return false, ""
		}
	}
	return true, ""
}

// WebhooksTable is the ORM gateway to webhooks and webhook_deliveries.
type WebhooksTable struct {
	*orm.Table[Webhook]
	Deliveries *orm.Table[WebhookDelivery]
}

// NewWebhooksTable constructs WebhooksTable with auto-generated signing secrets.
func NewWebhooksTable() *WebhooksTable {
	deliveries := orm.NewTable[WebhookDelivery](orm.TableConfig{Alias: "WebhookDeliveries", Table: "webhook_deliveries"})
	t := &WebhooksTable{
		Table: orm.NewTable[Webhook](orm.TableConfig{
			Alias:        "Webhooks",
			Table:        "webhooks",
			DisplayField: []string{"name"},
		}),
		Deliveries: deliveries,
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if opts.IsNew {
			orm.ApplyStringDefault(data, "events_json", `["*"]`)
			if _, ok := data["is_active"]; !ok {
				data["is_active"] = true
			}
		}
		return nil
	})
	t.OnBeforeSave(func(_ context.Context, _ *event.Event, w *Webhook, isNew bool) error {
		if isNew && w.Secret == "" {
			w.Secret = "whsec_" + randomHex(24)
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("name", validation.On(validation.OnCreate)).
		NotEmptyString("name", validation.Message("name is required")).
		MaxLength("name", 120).
		RequirePresence("url", validation.On(validation.OnCreate)).
		NotEmptyString("url", validation.Message("url is required")).
		MaxLength("url", 500).
		Add("url", "httpURL", validation.Rule{Func: validWebhookURL, Message: "url must be an absolute http or https URL"}).
		Add("events_json", "knownEvents", validation.Rule{Func: validWebhookEvents, Message: "events_json must be a JSON array of \"*\" or known event names"}))
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// SignWebhookPayload produces an HMAC-SHA256 hex digest ("sha256=...") over payload.
func SignWebhookPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// RotateWebhookSecret rotates a webhook's signing secret without downtime by
// preserving the previous secret and returning the new secret once.
func (t *Tables) RotateWebhookSecret(ctx context.Context, webhookID int) (string, error) {
	var newSecret string
	err := t.Webhooks.Transactional(ctx, func(txCtx context.Context) error {
		w, err := t.Webhooks.GetForUpdate(txCtx, webhookID)
		if err != nil {
			return err
		}
		w.PreviousSecret = w.Secret
		w.Secret = "whsec_" + randomHex(24)
		if err := t.Webhooks.SaveOrFail(txCtx, w); err != nil {
			return err
		}
		newSecret = w.Secret
		return nil
	})
	return newSecret, err
}
