package app_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/console"
	"github.com/gocake-dev/gocake/console/consoletest"
	"github.com/gocake-dev/gocake/datasource"
	"github.com/gocake-dev/gocake/orm"

	app "gophercrm-v2"
)

func doJSON(t *testing.T, h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, r)
	req.Header.Set("Accept", "application/json")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON body %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestHeadlessGopherCRMAuthRBACAndConversionEndToEnd(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gophercrm_v2.sqlite")
	t.Setenv("DATABASE_URL", "sqlite:///"+dbPath)
	t.Setenv("SECURITY_SALT", "gophercrm-v2-test-salt-at-least-32-chars-long")
	t.Setenv("JWT_SECRET", "gophercrm-v2-jwt-secret-at-least-32-chars-long")
	t.Cleanup(func() { datasource.Drop("default") })

	a := app.New()

	// 1. Run all 4 migrations (including GoCake's authentication.CreateAuthTokens).
	datasource.Drop("default")
	out := consoletest.NewStubOutput()
	errOut := consoletest.NewStubOutput()
	cio := console.NewConsoleIo(out, errOut, nil)
	code, err := console.NewCommandRunner(a, "cake").Run(context.Background(), []string{"cake", "migrations", "migrate"}, cio)
	if err != nil || code != console.CodeSuccess {
		t.Fatalf("migrate failed: code=%d err=%v out=%s errOut=%s", code, err, out.Output(), errOut.Output())
	}

	datasource.Drop("default")
	if err := a.Bootstrap(context.Background()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	h := cakehttp.NewServer(a, cakehttp.ServerConfig{}, slog.New(slog.DiscardHandler))

	// 2. Public health + CORS preflight work without auth; protected routes fail closed with 401.
	health := doJSON(t, h, http.MethodGet, "/api/v1/health", "", map[string]string{"X-Request-ID": "req-v2-123"})
	if health.Code != http.StatusOK || health.Header().Get("X-Request-ID") != "req-v2-123" {
		t.Fatalf("GET /api/v1/health = %d hdr=%q body=%s", health.Code, health.Header().Get("X-Request-ID"), health.Body.String())
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/auth/me"},
		{http.MethodPost, "/api/v1/auth/logout"},
		{http.MethodGet, "/api/v1/leads"},
		{http.MethodPost, "/api/v1/leads"},
		{http.MethodPost, "/api/v1/leads/1/convert"},
		{http.MethodGet, "/api/v1/customers"},
	} {
		rec := doJSON(t, h, tc.method, tc.path, "", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s %s = %d, want 401 (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 3. Register first user (auto-admin), second & third users (sales); block forged role field.
	forgedRole := doJSON(t, h, http.MethodPost, "/api/v1/auth/register",
		`{"email":"bad@example.com","name":"Bad","password":"Password123!","role":"admin"}`, nil)
	if forgedRole.Code != http.StatusBadRequest {
		t.Fatalf("register with unknown role field = %d, want 400 (%s)", forgedRole.Code, forgedRole.Body.String())
	}

	regAdmin := doJSON(t, h, http.MethodPost, "/api/v1/auth/register",
		`{"email":"admin@example.com","name":"Admin User","password":"Password123!"}`, nil)
	if regAdmin.Code != http.StatusCreated {
		t.Fatalf("register admin = %d %s", regAdmin.Code, regAdmin.Body.String())
	}
	if strings.Contains(regAdmin.Body.String(), "password_hash") || strings.Contains(regAdmin.Body.String(), "token_version") {
		t.Fatalf("sensitive auth fields leaked in response: %s", regAdmin.Body.String())
	}
	adminAuth := decodeMap(t, regAdmin)
	if adminAuth["user"].(map[string]any)["role"] != "admin" {
		t.Fatalf("first user must be admin, got %+v", adminAuth["user"])
	}
	adminToken := adminAuth["access_token"].(string)

	regSales1 := doJSON(t, h, http.MethodPost, "/api/v1/auth/register",
		`{"email":"sales1@example.com","name":"Sales One","password":"Password123!"}`, nil)
	if regSales1.Code != http.StatusCreated {
		t.Fatalf("register sales1 = %d %s", regSales1.Code, regSales1.Body.String())
	}
	sales1Auth := decodeMap(t, regSales1)
	if sales1Auth["user"].(map[string]any)["role"] != "sales" {
		t.Fatalf("second user must be sales, got %+v", sales1Auth["user"])
	}
	sales1Token := sales1Auth["access_token"].(string)
	sales1Refresh1 := sales1Auth["refresh_token"].(string)

	regSales2 := doJSON(t, h, http.MethodPost, "/api/v1/auth/register",
		`{"email":"sales2@example.com","name":"Sales Two","password":"Password123!"}`, nil)
	if regSales2.Code != http.StatusCreated {
		t.Fatalf("register sales2 = %d %s", regSales2.Code, regSales2.Body.String())
	}
	sales2Token := decodeMap(t, regSales2)["access_token"].(string)

	// 4. Refresh token rotation + replay detection revokes entire token family!
	ref1 := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+sales1Refresh1+`"}`, nil)
	if ref1.Code != http.StatusOK {
		t.Fatalf("refresh1 = %d %s", ref1.Code, ref1.Body.String())
	}
	sales1Refresh2 := decodeMap(t, ref1)["refresh_token"].(string)

	// Replay old sales1Refresh1 -> 401 AND revokes family!
	replay := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+sales1Refresh1+`"}`, nil)
	if replay.Code != http.StatusUnauthorized {
		t.Fatalf("replayed refresh token = %d, want 401 (%s)", replay.Code, replay.Body.String())
	}
	// Now even sales1Refresh2 from the compromised family MUST fail with 401!
	afterReplay := doJSON(t, h, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+sales1Refresh2+`"}`, nil)
	if afterReplay.Code != http.StatusUnauthorized {
		t.Fatalf("refresh2 after family revocation = %d, want 401 (%s)", afterReplay.Code, afterReplay.Body.String())
	}

	// 5. Logout bumps token_version -> previous JWT is rejected immediately!
	meBefore := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "", bearer(sales1Token))
	if meBefore.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/auth/me before logout = %d %s", meBefore.Code, meBefore.Body.String())
	}
	logout := doJSON(t, h, http.MethodPost, "/api/v1/auth/logout", "", bearer(sales1Token))
	if logout.Code != http.StatusNoContent {
		t.Fatalf("POST /api/v1/auth/logout = %d %s", logout.Code, logout.Body.String())
	}
	meAfter := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "", bearer(sales1Token))
	if meAfter.Code != http.StatusUnauthorized {
		t.Fatalf("old JWT after logout = %d, want 401 (%s)", meAfter.Code, meAfter.Body.String())
	}

	// Fresh login for sales1 works cleanly.
	loginSales1 := doJSON(t, h, http.MethodPost, "/api/v1/auth/login",
		`{"email":"SALES1@EXAMPLE.COM","password":"Password123!"}`, nil)
	if loginSales1.Code != http.StatusOK {
		t.Fatalf("login sales1 = %d %s", loginSales1.Code, loginSales1.Body.String())
	}
	sales1Token = decodeMap(t, loginSales1)["access_token"].(string)

	// 6. RBAC & ownership isolation: sales1 creates lead (forged owner_id=999 ignored -> server stamps sales1.ID).
	createLead := doJSON(t, h, http.MethodPost, "/api/v1/leads",
		`{"first_name":"Ada","last_name":"Lovelace","email":"  Ada@Example.COM ","phone":"+40700111222","company":"Analytical Engines","owner_id":999}`, bearer(sales1Token))
	if createLead.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/leads = %d %s", createLead.Code, createLead.Body.String())
	}
	leadResp := decodeMap(t, createLead)["lead"].(map[string]any)
	if leadResp["status"] != "new" || leadResp["source"] != "manual" || leadResp["email"] != "ada@example.com" || leadResp["owner_id"].(float64) != 2 {
		t.Fatalf("unexpected lead defaults/owner: %+v", leadResp)
	}

	// sales2 CANNOT list, view, edit, delete, or convert sales1's lead!
	s2List := doJSON(t, h, http.MethodGet, "/api/v1/leads", "", bearer(sales2Token))
	if s2List.Code != http.StatusOK || decodeMap(t, s2List)["paging"].(map[string]any)["total_count"].(float64) != 0 {
		t.Fatalf("sales2 must see 0 of sales1's leads, got %d %s", s2List.Code, s2List.Body.String())
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/leads/1", ""},
		{http.MethodPut, "/api/v1/leads/1", `{"company":"Hijacked"}`},
		{http.MethodDelete, "/api/v1/leads/1", ""},
		{http.MethodPost, "/api/v1/leads/1/convert", ""},
	} {
		rec := doJSON(t, h, tc.method, tc.path, tc.body, bearer(sales2Token))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("sales2 %s %s = %d, want 403 (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 7. Conversion invariants & admin visibility.
	badCreateConverted := doJSON(t, h, http.MethodPost, "/api/v1/leads", `{"first_name":"Forged","status":"converted"}`, bearer(adminToken))
	if badCreateConverted.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST status=converted = %d, want 422", badCreateConverted.Code)
	}
	badCreateType := doJSON(t, h, http.MethodPost, "/api/v1/leads", `{"first_name":"BadType","status":123}`, bearer(adminToken))
	if badCreateType.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST status=123 = %d, want 422", badCreateType.Code)
	}

	// sales1 converts their own lead -> 200 OK with source_lead_id=1 and assigned_to_id=2.
	conv := doJSON(t, h, http.MethodPost, "/api/v1/leads/1/convert", "", bearer(sales1Token))
	if conv.Code != http.StatusOK {
		t.Fatalf("sales1 convert own lead = %d %s", conv.Code, conv.Body.String())
	}
	custObj := decodeMap(t, conv)["customer"].(map[string]any)
	if custObj["source_lead_id"].(float64) != 1 || custObj["assigned_to_id"].(float64) != 2 {
		t.Fatalf("unexpected converted customer: %+v", custObj)
	}

	// Reopening converted lead fails (422); repeat convert fails (409).
	if reopen := doJSON(t, h, http.MethodPut, "/api/v1/leads/1", `{"status":"qualified"}`, bearer(adminToken)); reopen.Code != http.StatusUnprocessableEntity {
		t.Fatalf("reopen converted lead = %d, want 422", reopen.Code)
	}
	if again := doJSON(t, h, http.MethodPost, "/api/v1/leads/1/convert", "", bearer(adminToken)); again.Code != http.StatusConflict {
		t.Fatalf("repeat convert = %d, want 409", again.Code)
	}

	// Admin deletes customer -> GDPR scrub verified via WithTrashed & original email reusable.
	if del := doJSON(t, h, http.MethodDelete, "/api/v1/customers/1", "", bearer(adminToken)); del.Code != http.StatusOK && del.Code != http.StatusNoContent {
		t.Fatalf("admin DELETE customer = %d %s", del.Code, del.Body.String())
	}
	trashed, err := a.Tables().Customers.Find().ApplyOptions(orm.WithTrashed()).Where(map[string]any{"Customers.id": 1}).First(context.Background())
	if err != nil || trashed == nil || trashed.Email != "erased-customer-1@redacted.invalid" || trashed.Company != "" {
		t.Fatalf("expected scrubbed customer via WithTrashed, got err=%v cust=%+v", err, trashed)
	}
	if reuse := doJSON(t, h, http.MethodPost, "/api/v1/customers", `{"first_name":"NewAda","email":"ada@example.com"}`, bearer(adminToken)); reuse.Code != http.StatusCreated {
		t.Fatalf("email reuse after GDPR delete = %d %s", reuse.Code, reuse.Body.String())
	}
}
