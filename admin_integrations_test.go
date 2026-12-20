package app_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAdminIntegrationsAndDashboardEndToEnd(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@ops.test", "Admin", "Secret!12345")
	staff := registerUser(t, h, "analyst@ops.test", "Analyst", "Secret!12345")

	// 1. Last active admin cannot demote or deactivate themselves (409).
	if code, _ := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(admin.User.ID)+"/role", map[string]any{"role": "sales"}, admin.AccessToken); code != http.StatusConflict {
		t.Fatalf("demote last admin = %d, want 409", code)
	}
	if code, _ := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(admin.User.ID)+"/active", map[string]any{"is_active": false}, admin.AccessToken); code != http.StatusConflict {
		t.Fatalf("deactivate last admin = %d, want 409", code)
	}

	// 2. Custom Role created in DB dynamically grants permissions via RolePermissionPolicy ScopeResolver!
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/roles", map[string]any{
		"name":             "auditor",
		"description":      "Read-only across all leads and dashboard",
		"permissions_json": `{"leads.index":"all","leads.view":"all","dashboard.view":"all","apikeys.manage":"own"}`,
	}, admin.AccessToken); code != http.StatusCreated {
		t.Fatalf("create custom role = %d (%s)", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(staff.User.ID)+"/role", map[string]any{"role": "auditor"}, admin.AccessToken); code != http.StatusOK {
		t.Fatalf("assign custom role = %d (%s)", code, body)
	}
	for _, role := range []string{"", "superuser"} {
		if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(staff.User.ID)+"/role", map[string]any{"role": role}, admin.AccessToken); code != http.StatusUnprocessableEntity || !strings.Contains(string(body), `"role"`) {
			t.Fatalf("assign unknown role %q = %d (%s)", role, code, body)
		}
	}

	// Admin creates a lead -> staff with custom "auditor" role can read all leads, cannot add (403).
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/leads", map[string]any{
		"first_name": "Ada",
		"email":      "ada@ops.test",
	}, admin.AccessToken); code != http.StatusCreated {
		t.Fatalf("admin create lead = %d (%s)", code, body)
	}
	code, body := callAPI(t, h, http.MethodGet, "/api/v1/leads", nil, staff.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "ada@ops.test") {
		t.Fatalf("auditor list all leads = %d (%s)", code, body)
	}
	if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/leads", map[string]any{"first_name": "Blocked"}, staff.AccessToken); code != http.StatusForbidden {
		t.Fatalf("auditor add lead = %d, want 403", code)
	}

	// 3. Role audit log recorded the role change.
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/audit-logs?category=role", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "role.changed") {
		t.Fatalf("audit logs = %d (%s)", code, body)
	}

	// 4. API Keys: issue via JWT, authenticate via X-API-Key, stop working after deactivation!
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/api-keys", map[string]any{
		"name":            "CI Script",
		"expires_in_days": 30,
	}, staff.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create api key = %d (%s)", code, body)
	}
	var keyResp struct {
		Token  string `json:"token"`
		APIKey struct {
			ID int64 `json:"ID"`
		} `json:"api_key"`
	}
	mustDecode(t, body, &keyResp)
	if keyResp.Token == "" {
		t.Fatalf("missing plaintext api key token: %s", body)
	}

	rec := doJSON(t, h, http.MethodGet, "/api/v1/dashboard", "", map[string]string{"X-API-Key": keyResp.Token})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"leads":1`) {
		t.Fatalf("dashboard via X-API-Key = %d (%s)", rec.Code, rec.Body.String())
	}

	// Deactivate staff -> API key immediately fails with 401!
	if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(staff.User.ID)+"/active", map[string]any{"is_active": false}, admin.AccessToken); code != http.StatusOK {
		t.Fatalf("deactivate staff = %d (%s)", code, body)
	}
	rec = doJSON(t, h, http.MethodGet, "/api/v1/dashboard", "", map[string]string{"X-API-Key": keyResp.Token})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("deactivated user X-API-Key = %d, want 401", rec.Code)
	}

	// 5. Webhooks: create, ping (signed HMAC), rotate secret, list deliveries.
	recv := newHookReceiver(t)
	useLoopbackOutbound(t, a, recv.Server)
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/webhooks", map[string]any{
		"name": "Zapier",
		"url":  recv.URL,
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create webhook = %d (%s)", code, body)
	}
	var whResp struct {
		Webhook struct{ ID int } `json:"webhook"`
	}
	mustDecode(t, body, &whResp)
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/webhooks/"+itoa(whResp.Webhook.ID)+"/ping", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "sha256=") || !strings.Contains(string(body), `"status":"delivered"`) || len(recv.received()) != 1 {
		t.Fatalf("webhook ping = %d (%s)", code, body)
	}
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/webhooks/"+itoa(whResp.Webhook.ID)+"/rotate-secret", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "whsec_") {
		t.Fatalf("webhook rotate = %d (%s)", code, body)
	}

	// 6. Settings: create, update, reset to default_value.
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/settings", map[string]any{
		"category":      "deals",
		"setting_key":   "default_currency",
		"value":         "EUR",
		"default_value": "USD",
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create setting = %d (%s)", code, body)
	}
	var setResp struct {
		Setting struct{ ID int } `json:"setting"`
	}
	mustDecode(t, body, &setResp)
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/settings/"+itoa(setResp.Setting.ID)+"/reset", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), `"value":"USD"`) {
		t.Fatalf("reset setting = %d (%s)", code, body)
	}
}
