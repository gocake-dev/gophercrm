package model

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	CreatedAt   time.Time `json:"created_at" orm:"created_at"`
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
		MaxLength("url", 500))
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

// RecordWebhookPing signs and records a synthetic ping delivery for testing/inspection.
func (t *Tables) RecordWebhookPing(ctx context.Context, webhookID int) (*WebhookDelivery, error) {
	w, err := t.Webhooks.Get(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]any{
		"event":      "webhook.ping",
		"webhook_id": w.ID,
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
	})
	d := &WebhookDelivery{
		WebhookID:   w.ID,
		Event:       "webhook.ping",
		PayloadJSON: string(payload),
		Signature:   SignWebhookPayload(w.Secret, payload),
		Status:      "delivered",
		StatusCode:  200,
		CreatedAt:   time.Now().UTC().Truncate(time.Second),
	}
	if err := t.Webhooks.Deliveries.SaveOrFail(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}
