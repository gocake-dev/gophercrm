package app_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/gocake-dev/gophercrm/v2/model"
)

func signature(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Webhooks receive a signed POST for every event they subscribe to, and
// only for those; the delivery log records what really happened.
func TestWebhooksDeliverDomainEvents(t *testing.T) {
	a, h := newTestApp(t)
	all, some := newHookReceiver(t), newHookReceiver(t)
	useLoopbackOutbound(t, a, all.Server, some.Server)
	admin := registerUser(t, h, "admin@hooks.test", "Admin", "Secret!12345")
	tok := admin.AccessToken

	allID := mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Everything", "url": all.URL}, tok)
	mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{
		"name": "Deals only", "url": some.URL, "events_json": `["deal.stage_changed","quote.accepted"]`,
	}, tok)
	mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Off", "url": some.URL, "is_active": false}, tok)

	leadID := mustCreate(t, h, "/api/v1/leads", "lead", map[string]any{"first_name": "Ada", "email": "ada@lovelace.test"}, tok)
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/leads/"+itoa(leadID)+"/convert", nil, tok); code != http.StatusOK {
		t.Fatalf("convert = %d (%s)", code, body)
	}
	dealID := mustCreate(t, h, "/api/v1/deals", "deal", map[string]any{"title": "Engine", "amount_minor": 1000}, tok)
	if code, body := callAPI(t, h, http.MethodPut, "/api/v1/deals/"+itoa(dealID), map[string]any{"stage": "proposal"}, tok); code != http.StatusOK {
		t.Fatalf("move deal = %d (%s)", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPut, "/api/v1/deals/"+itoa(dealID), map[string]any{"title": "Analytical Engine"}, tok); code != http.StatusOK {
		t.Fatalf("rename deal = %d (%s)", code, body)
	}
	mustCreate(t, h, "/api/v1/tickets", "ticket", map[string]any{"subject": "Help"}, tok)
	quoteID := mustCreate(t, h, "/api/v1/quotes", "quote", map[string]any{"title": "Offer"}, tok)
	for _, next := range []string{"sent", "accepted"} {
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/quotes/"+itoa(quoteID)+"/transition", map[string]any{"status": next}, tok); code != http.StatusOK {
			t.Fatalf("quote -> %s = %d (%s)", next, code, body)
		}
	}

	if len(all.received()) != 0 {
		t.Fatal("webhooks were delivered inside the request instead of by the job queue")
	}
	drainJobs(t, a)

	want := []string{
		model.EventLeadCreated, model.EventCustomerCreated, model.EventLeadConverted, model.EventDealCreated,
		model.EventDealStageChanged, model.EventTicketCreated, model.EventQuoteSent, model.EventQuoteAccepted,
	}
	got := all.events()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("events to the catch-all webhook = %v, want %v", got, want)
	}
	gotSome := some.events()
	slices.Sort(gotSome)
	if !slices.Equal(gotSome, []string{model.EventDealStageChanged, model.EventQuoteAccepted}) {
		t.Fatalf("events to the filtered webhook = %v", gotSome)
	}

	hook, err := a.Tables().Webhooks.Get(t.Context(), allID)
	if err != nil {
		t.Fatal(err)
	}
	for _, req := range all.received() {
		if sig := req.Header.Get("X-GopherCRM-Signature"); sig != signature(hook.Secret, req.Body) {
			t.Fatalf("signature %q does not verify for body %s", sig, req.Body)
		}
		var ev model.DomainEvent
		if err := json.Unmarshal(req.Body, &ev); err != nil || ev.Event != req.Header.Get("X-GopherCRM-Event") || ev.EntityID <= 0 || len(ev.Data) < 2 {
			t.Fatalf("payload %s (err %v)", req.Body, err)
		}
		if req.Header.Get("Content-Type") != "application/json" || req.Header.Get("X-GopherCRM-Delivery") == "" {
			t.Fatalf("headers = %v", req.Header)
		}
	}

	code, body := callAPI(t, h, http.MethodGet, "/api/v1/webhooks/"+itoa(allID)+"/deliveries", nil, tok)
	var log struct {
		Deliveries []model.WebhookDelivery `json:"deliveries"`
		Events     []string                `json:"events"`
	}
	mustDecode(t, body, &log)
	if code != http.StatusOK || len(log.Deliveries) != len(want) || !slices.Equal(log.Events, model.DomainEvents) {
		t.Fatalf("deliveries = %d (%s)", code, body)
	}
	for _, d := range log.Deliveries {
		if d.Status != model.DeliveryDelivered || d.StatusCode != http.StatusOK || d.Attempts != 1 || d.LastError != "" || d.Signature == "" {
			t.Fatalf("delivery = %+v", d)
		}
	}
	if strings.Contains(string(body), hook.Secret) {
		t.Fatal("the delivery log leaks the signing secret")
	}
}

// A failing endpoint is recorded as failed with its status, retried by the
// queue, and recorded as delivered once it answers 2xx.
func TestWebhookFailureIsRecordedAndRetried(t *testing.T) {
	a, h := newTestApp(t)
	recv := newHookReceiver(t)
	useLoopbackOutbound(t, a, recv.Server)
	admin := registerUser(t, h, "admin@retry.test", "Admin", "Secret!12345")
	hookID := mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Flaky", "url": recv.URL, "events_json": `["ticket.created"]`}, admin.AccessToken)

	recv.setStatus(http.StatusInternalServerError)
	mustCreate(t, h, "/api/v1/tickets", "ticket", map[string]any{"subject": "Down"}, admin.AccessToken)
	drainJobs(t, a)

	deliveries := func() []model.WebhookDelivery {
		rows, err := a.Tables().Webhooks.Deliveries.Find().Where(map[string]any{"WebhookDeliveries.webhook_id": hookID}).All(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows := deliveries()
	if len(rows) != 1 || rows[0].Status != model.DeliveryFailed || rows[0].StatusCode != 500 || rows[0].Attempts != 1 || rows[0].LastError != "endpoint answered HTTP 500" {
		t.Fatalf("after the failure: %+v", rows)
	}

	recv.setStatus(0)
	d, err := a.Tables().DeliverWebhook(t.Context(), rows[0].ID)
	if err != nil || d.Status != model.DeliveryDelivered || d.StatusCode != 200 || d.Attempts != 2 || d.LastError != "" {
		t.Fatalf("retry: %+v err %v", d, err)
	}
	if len(recv.received()) != 2 {
		t.Fatalf("endpoint saw %d requests, want 2", len(recv.received()))
	}

	// A delivery whose webhook or record is gone is dropped, not retried.
	if _, err := a.Tables().DeliverWebhook(t.Context(), 99999); err == nil {
		t.Fatal("delivering a missing delivery succeeded")
	}
	if code, body := callAPI(t, h, http.MethodDelete, "/api/v1/webhooks/"+itoa(hookID), nil, admin.AccessToken); code != http.StatusNoContent && code != http.StatusOK {
		t.Fatalf("delete webhook = %d (%s)", code, body)
	}
	if _, err := a.Tables().DeliverWebhook(t.Context(), rows[0].ID); err == nil {
		t.Fatal("delivering for a deleted webhook succeeded")
	}
}

// Ping sends a real request at once and reports the real outcome; the SSRF
// guard refuses private addresses unless the deployment allows them.
func TestWebhookPingRotationAndEgressGuard(t *testing.T) {
	a, h := newTestApp(t)
	recv := newHookReceiver(t)
	admin := registerUser(t, h, "admin@ping.test", "Admin", "Secret!12345")
	tok := admin.AccessToken
	hookID := mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Local", "url": recv.URL}, tok)
	ping := func() model.WebhookDelivery {
		t.Helper()
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/webhooks/"+itoa(hookID)+"/ping", nil, tok)
		if code != http.StatusOK {
			t.Fatalf("ping = %d (%s)", code, body)
		}
		var out struct {
			Delivery model.WebhookDelivery `json:"delivery"`
		}
		mustDecode(t, body, &out)
		return out.Delivery
	}

	// Default policy: a loopback endpoint is refused and nothing is sent.
	if d := ping(); d.Status != model.DeliveryFailed || d.StatusCode != 0 || !strings.Contains(d.LastError, "egress") || len(recv.received()) != 0 {
		t.Fatalf("ping through the default egress policy: %+v", d)
	}

	useLoopbackOutbound(t, a, recv.Server)
	if d := ping(); d.Status != model.DeliveryDelivered || d.StatusCode != 200 || d.Event != model.EventWebhookPing {
		t.Fatalf("ping: %+v", d)
	}
	recv.setStatus(http.StatusGone)
	if d := ping(); d.Status != model.DeliveryFailed || d.StatusCode != http.StatusGone {
		t.Fatalf("ping to a failing endpoint: %+v", d)
	}
	recv.setStatus(0)

	// After a rotation both the new and the previous secret sign the payload.
	before, _ := a.Tables().Webhooks.Get(t.Context(), hookID)
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/webhooks/"+itoa(hookID)+"/rotate-secret", nil, tok)
	var rot struct {
		Secret string `json:"secret"`
	}
	mustDecode(t, body, &rot)
	if code != http.StatusOK || !strings.HasPrefix(rot.Secret, "whsec_") || rot.Secret == before.Secret {
		t.Fatalf("rotate = %d (%s)", code, body)
	}
	ping()
	reqs := recv.received()
	last := reqs[len(reqs)-1]
	if last.Header.Get("X-GopherCRM-Signature") != signature(rot.Secret, last.Body) ||
		last.Header.Get("X-GopherCRM-Signature-Previous") != signature(before.Secret, last.Body) {
		t.Fatalf("signatures after rotation: %v", last.Header)
	}

	// Validation: the URL must be http(s) and the events known.
	for name, payload := range map[string]map[string]any{
		"relative url":  {"name": "x", "url": "/hooks"},
		"other scheme":  {"name": "x", "url": "ftp://example.com/hook"},
		"unknown event": {"name": "x", "url": "https://example.com/hook", "events_json": `["lead.exploded"]`},
		"empty events":  {"name": "x", "url": "https://example.com/hook", "events_json": `[]`},
		"not json":      {"name": "x", "url": "https://example.com/hook", "events_json": `*`},
	} {
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/webhooks", payload, tok); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: create webhook = %d (%s)", name, code, body)
		}
	}
	for _, path := range []string{"/ping", "/rotate-secret"} {
		if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/webhooks/99999"+path, nil, tok); code != http.StatusNotFound {
			t.Errorf("POST /webhooks/99999%s = %d, want 404", path, code)
		}
	}
	if code, _ := callAPI(t, h, http.MethodGet, "/api/v1/webhooks/99999/deliveries", nil, tok); code != http.StatusNotFound {
		t.Errorf("deliveries of a missing webhook = %d, want 404", code)
	}
}

func TestInactiveWebhookDeliveryDropped(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@hooks-inactive.test", "Admin", "Secret!12345")
	tok := admin.AccessToken
	recv := newHookReceiver(t)
	useLoopbackOutbound(t, a, recv.Server)

	wID := mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{
		"name":        "Deactivated",
		"url":         recv.URL,
		"events_json": `["lead.created"]`,
	}, tok)

	w, err := a.Tables().Webhooks.Get(t.Context(), wID)
	if err != nil {
		t.Fatalf("get webhook: %v", err)
	}
	d := &model.WebhookDelivery{
		WebhookID:   w.ID,
		Event:       model.EventLeadCreated,
		PayloadJSON: `{"event":"lead.created"}`,
		Signature:   model.SignWebhookPayload(w.Secret, []byte(`{"event":"lead.created"}`)),
		Status:      model.DeliveryPending,
		CreatedAt:   w.CreatedAt,
	}
	if err := a.Tables().Webhooks.Deliveries.SaveOrFail(t.Context(), d); err != nil {
		t.Fatalf("save delivery: %v", err)
	}
	if code, body := callAPI(t, h, http.MethodPut, fmt.Sprintf("/api/v1/webhooks/%d", w.ID), map[string]any{
		"is_active": false,
	}, tok); code != http.StatusOK {
		t.Fatalf("deactivate webhook = %d (%s)", code, body)
	}
	got, err := a.Tables().DeliverWebhook(t.Context(), d.ID)
	if err == nil {
		t.Fatalf("expected discard error for inactive webhook, got nil")
	}
	if got == nil || got.Status != model.DeliveryFailed || got.LastError != "webhook is inactive" {
		t.Fatalf("unexpected delivery state: %+v", got)
	}
	if len(recv.received()) != 0 {
		t.Fatalf("inactive webhook received %d requests, want 0", len(recv.received()))
	}
}
