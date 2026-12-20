package app_test

import (
	"net/http"
	"strings"
	"testing"
)

// API keys: listed without their secret, usable until revoked, and a
// user can neither see nor revoke another user's key.
func TestAPIKeyListRevokeAndOwnership(t *testing.T) {
	_, h := newTestApp(t)
	admin := registerUser(t, h, "admin@keys.test", "Admin", "Secret!12345")
	other := registerUser(t, h, "other@keys.test", "Other", "Secret!12345")

	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/api-keys", map[string]any{"name": ""}, admin.AccessToken); code != http.StatusUnprocessableEntity {
		t.Fatalf("unnamed key = %d (%s)", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/api-keys", map[string]any{"name": "x", "scope": "all"}, admin.AccessToken); code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d (%s)", code, body)
	}
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/api-keys", map[string]any{"name": "CI", "expires_in_days": 30}, admin.AccessToken)
	var created struct {
		Token  string `json:"token"`
		APIKey struct {
			ID int `json:"id"`
		} `json:"api_key"`
	}
	mustDecode(t, body, &created)
	if code != http.StatusCreated || created.Token == "" || created.APIKey.ID <= 0 {
		t.Fatalf("create key = %d (%s)", code, body)
	}

	code, body = callAPI(t, h, http.MethodGet, "/api/v1/api-keys", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), `"CI"`) || strings.Contains(string(body), created.Token) {
		t.Fatalf("list keys = %d (%s)", code, body)
	}
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/api-keys", nil, other.AccessToken)
	if code != http.StatusOK || strings.Contains(string(body), `"CI"`) {
		t.Fatalf("another user's list = %d (%s)", code, body)
	}

	keyPath := "/api/v1/api-keys/" + itoa(created.APIKey.ID)
	if code, body := callAPI(t, h, http.MethodDelete, keyPath, nil, other.AccessToken); code != http.StatusNotFound {
		t.Fatalf("revoke another user's key = %d (%s)", code, body)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "", map[string]string{"X-API-Key": created.Token}); rec.Code != http.StatusOK {
		t.Fatalf("key before revoke = %d", rec.Code)
	}
	if code, body := callAPI(t, h, http.MethodDelete, keyPath, nil, admin.AccessToken); code != http.StatusOK || !strings.Contains(string(body), `"revoked":true`) {
		t.Fatalf("revoke = %d (%s)", code, body)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "", map[string]string{"X-API-Key": created.Token}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("key after revoke = %d", rec.Code)
	}
	if code, _ := callAPI(t, h, http.MethodDelete, keyPath, nil, admin.AccessToken); code != http.StatusNotFound {
		t.Fatalf("second revoke = %d", code)
	}
}

// The labels of a task and the lines of a quote are read back as they
// were set, and both answer 404 for a record that does not exist.
func TestTaskLabelsAndQuoteLinesReadBack(t *testing.T) {
	_, h := newTestApp(t)
	admin := registerUser(t, h, "admin@sub.test", "Admin", "Secret!12345")
	tok := admin.AccessToken

	task := mustCreate(t, h, "/api/v1/tasks", "task", map[string]any{"title": "Label me"}, tok)
	label := mustCreate(t, h, "/api/v1/labels", "label", map[string]any{"name": "urgent", "color": "#ff0000"}, tok)
	labelsPath := "/api/v1/tasks/" + itoa(task) + "/labels"
	code, body := callAPI(t, h, http.MethodGet, labelsPath, nil, tok)
	if code != http.StatusOK || !strings.Contains(string(body), `"labels":[]`) {
		t.Fatalf("labels of a new task = %d (%s)", code, body)
	}
	if code, body = callAPI(t, h, http.MethodPut, labelsPath, map[string]any{"label_ids": []int{label}}, tok); code != http.StatusOK {
		t.Fatalf("set labels = %d (%s)", code, body)
	}
	code, body = callAPI(t, h, http.MethodGet, labelsPath, nil, tok)
	if code != http.StatusOK || !strings.Contains(string(body), `"urgent"`) {
		t.Fatalf("labels = %d (%s)", code, body)
	}
	if code, body = callAPI(t, h, http.MethodPut, labelsPath, map[string]any{"label_ids": []int{99999}}, tok); code < 400 || code >= 500 {
		t.Fatalf("unknown label = %d (%s)", code, body)
	}
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		if code, _ := callAPI(t, h, method, "/api/v1/tasks/99999/labels", map[string]any{"label_ids": []int{}}, tok); code != http.StatusNotFound {
			t.Fatalf("%s labels of a missing task = %d", method, code)
		}
		if code, _ := callAPI(t, h, method, "/api/v1/quotes/99999/lines", map[string]any{"lines": []any{}}, tok); code != http.StatusNotFound {
			t.Fatalf("%s lines of a missing quote = %d", method, code)
		}
	}

	quote := mustCreate(t, h, "/api/v1/quotes", "quote", map[string]any{"title": "Offer"}, tok)
	linesPath := "/api/v1/quotes/" + itoa(quote) + "/lines"
	code, body = callAPI(t, h, http.MethodGet, linesPath, nil, tok)
	if code != http.StatusOK || !strings.Contains(string(body), `"lines":[]`) {
		t.Fatalf("lines of a new quote = %d (%s)", code, body)
	}
	if code, body = callAPI(t, h, http.MethodPut, linesPath, map[string]any{"rows": []any{}}, tok); code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d (%s)", code, body)
	}
}

// The outbound settings come from the environment; a value that cannot be
// used stops the application at start instead of being ignored.
func TestOutboundSettingsFromEnvironment(t *testing.T) {
	t.Setenv("OUTBOUND_ALLOWED_CIDRS", "10.1.0.0/16, 127.0.0.0/8")
	t.Setenv("OUTBOUND_ALLOWED_PORTS", "8080,9443")
	t.Setenv("MAIL_FROM", "crm@example.com")
	t.Setenv("PUBLIC_BASE_URL", "https://crm.example.com")
	t.Setenv("MAIL_URL", "memory://")
	a, _ := newTestApp(t)
	out := a.Tables().Outbound
	if len(out.Egress.AllowedCIDRs) != 2 || out.Egress.AllowedCIDRs[0].String() != "10.1.0.0/16" {
		t.Fatalf("allowed networks = %v", out.Egress.AllowedCIDRs)
	}
	ports := out.Egress.AllowedPorts
	if len(ports) < 2 || ports[len(ports)-2] != 8080 || ports[len(ports)-1] != 9443 {
		t.Fatalf("allowed ports = %v", ports)
	}
	if out.MailFrom != "crm@example.com" || out.PublicBaseURL != "https://crm.example.com" || out.Mail == nil {
		t.Fatalf("outbound = %+v", out)
	}

	for name, value := range map[string]string{
		"OUTBOUND_ALLOWED_CIDRS": "not-a-network",
		"OUTBOUND_ALLOWED_PORTS": "http",
		"MAIL_URL":               "carrier-pigeon://coop",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if err := bootstrapError(t); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("%s=%q: bootstrap error = %v", name, value, err)
			}
		})
	}
}

// Event lists saved as "a,b" before events were JSON are converted by the
// WebhookEventsAsJSON migration, so those webhooks subscribe again.
func TestLegacyWebhookEventListsAreMigrated(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@legacy.test", "Admin", "Secret!12345")
	id := mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Old", "url": "https://example.com/h"}, admin.AccessToken)
	conn, err := a.Tables().Users.Connection()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := conn.Execute(ctx, "UPDATE webhooks SET events_json = ? WHERE id = ?", "lead.created,deal.updated", id); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Execute(ctx, "DELETE FROM phinxlog WHERE version = ?", 20261218000300); err != nil {
		t.Fatal(err)
	}
	migrate(t, a)
	hook, err := a.Tables().Webhooks.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if hook.EventsJSON != `["lead.created","deal.updated"]` || !hook.Subscribes("lead.created") || hook.Subscribes("ticket.created") {
		t.Fatalf("events after the migration = %s", hook.EventsJSON)
	}
}
