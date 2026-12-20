package app_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gocake-dev/gocake/cakehttp"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// However a client spells the path of an endpoint (a trailing slash,
// percent-encoded letters), its requests are counted in the one budget of
// the action they reach.
func TestRateLimitBucketIgnoresPathSpelling(t *testing.T) {
	t.Setenv("RATE_LIMIT_AUTH", "3")
	_, h := newPlainApp(t)
	const creds = `{"email":"nobody@example.com","password":"wrong-password"}`
	const client = "203.0.113.50:4000"
	spellings := []string{"/api/v1/auth/login", "/api/v1/auth/login/", "/api/v1/auth/%6cogin"}

	// One request per spelling uses up the budget of 3 ...
	for _, target := range spellings {
		if rec := requestFrom(h, http.MethodPost, target, creds, client, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST %s = %d (%s), want 401: it is the login action", target, rec.Code, rec.Body.String())
		}
	}
	// ... so no spelling has anything left.
	for _, target := range append(spellings, "/api/v1/auth/%6Cogin/", "/api/v1/%61uth/login") {
		rec := requestFrom(h, http.MethodPost, target, creds, client, nil)
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("POST %s beyond the limit = %d, Retry-After %q (%s), want 429", target, rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
		}
	}
	// Another action and another client keep their own budgets.
	if rec := requestFrom(h, http.MethodPost, "/api/v1/auth/%72efresh/", `{"refresh_token":"x"}`, client, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh = %d (%s), want 401", rec.Code, rec.Body.String())
	}
	if rec := requestFrom(h, http.MethodPost, spellings[2], creds, "203.0.113.51:4000", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login from another address = %d, want 401", rec.Code)
	}
}

// The public endpoints share one budget whatever the spelling of the path.
func TestPublicRateLimitIgnoresPathSpelling(t *testing.T) {
	t.Setenv("RATE_LIMIT_PUBLIC", "2")
	_, h := newPlainApp(t)
	const client = "203.0.113.60:4000"
	for _, target := range []string{"/api/v1/public/forms/none", "/api/v1/%70ublic/quotes/none/"} {
		if rec := requestFrom(h, http.MethodGet, target, "", client, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d (%s), want 404", target, rec.Code, rec.Body.String())
		}
	}
	for _, target := range []string{"/api/v1/public/forms/none", "/api/v1/public/%66orms/none", "/api/v1/public/quotes/none/"} {
		if rec := requestFrom(h, http.MethodGet, target, "", client, nil); rec.Code != http.StatusTooManyRequests {
			t.Fatalf("GET %s beyond the limit = %d, want 429", target, rec.Code)
		}
	}
}

// A percent-encoded API or health path is not a UI page.
func TestUIFallbackDecodesThePath(t *testing.T) {
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html><title>GopherCRM</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UI_DIST_DIR", dist)
	_, h := newPlainApp(t)

	for _, target := range []string{
		"/%61pi/v1/leads", "/%61pi/v1/health", "/%61pi", "/%61%70%69/v1/no-such-route", "/api%2Fv1%2Fleads",
		"/%68ealthz", "/%72eadyz", "/healthz%2F", "/x/..%2F%61pi/v1/leads",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if strings.Contains(rec.Body.String(), "GopherCRM</title>") || strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("GET %s = %d %q: the UI page was served (%s)", target, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
		}
	}
	// The UI's own routes still get the page, encoded or not.
	for _, target := range []string{"/leads/42", "/%6ceads/42", "/apiary"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "GopherCRM</title>") {
			t.Fatalf("GET %s = %d (%s), want the UI page", target, rec.Code, rec.Body.String())
		}
	}
}

// A self-registered account has only claimed its email: it is not the CRM
// customer with that email and gets none of that customer's tickets. An
// account an administrator created is verified and is.
func TestUnverifiedRegistrantCannotReachCustomerTickets(t *testing.T) {
	t.Setenv("ALLOW_PUBLIC_REGISTRATION", "true")
	a, h := newPlainApp(t)
	admin := createAdmin(t, a, h, "admin@portal.test", "Admin", "Secret!12345")
	ctx := context.Background()

	// Two existing CRM customers, each with a ticket and a public reply.
	ticketOf := func(email string) int {
		customerID := mustCreate(t, h, "/api/v1/customers", "customer", map[string]any{"first_name": "Cus", "last_name": "Tomer", "email": email}, admin.AccessToken)
		id := mustCreate(t, h, "/api/v1/tickets", "ticket", map[string]any{"subject": "Invoice of " + email, "customer_id": customerID}, admin.AccessToken)
		mustCreate(t, h, "/api/v1/tickets/"+itoa(id)+"/comments", "comment", map[string]any{"body": "Your invoice is attached."}, admin.AccessToken)
		return id
	}
	victimTicket := ticketOf("victim@example.com")
	verifiedTicket := ticketOf("verified@example.com")

	listed := func(token string) []int {
		t.Helper()
		code, body := callAPI(t, h, http.MethodGet, "/api/v1/tickets", nil, token)
		if code != http.StatusOK {
			t.Fatalf("list tickets = %d (%s)", code, body)
		}
		var out struct {
			Tickets []struct {
				ID int `json:"id"`
			} `json:"tickets"`
		}
		mustDecode(t, body, &out)
		ids := []int{}
		for _, tk := range out.Tickets {
			ids = append(ids, tk.ID)
		}
		return ids
	}
	if got := listed(admin.AccessToken); len(got) != 2 {
		t.Fatalf("admin lists %v, want both tickets", got)
	}

	// The attacker registers with the victim's email.
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/register", map[string]any{"email": "victim@example.com", "name": "Mallory", "password": "Secret!12345"}, "")
	if code != http.StatusCreated {
		t.Fatalf("register = %d (%s)", code, body)
	}
	var attacker authPayload
	mustDecode(t, body, &attacker)
	u, err := a.Tables().Users.Get(ctx, attacker.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != model.RoleCustomer || u.EmailVerified {
		t.Fatalf("self-registered user: role %q, email_verified %v, want an unverified customer", u.Role, u.EmailVerified)
	}

	denied := func(what string, code int, body []byte) {
		t.Helper()
		if code != http.StatusForbidden && code != http.StatusNotFound {
			t.Fatalf("unverified registrant: %s = %d (%s), want 403 or 404", what, code, body)
		}
		if strings.Contains(string(body), "invoice") || strings.Contains(string(body), "Invoice") {
			t.Fatalf("unverified registrant: %s leaked the ticket: %s", what, body)
		}
	}
	ticketURL := "/api/v1/tickets/" + itoa(victimTicket)
	if got := listed(attacker.AccessToken); len(got) != 0 {
		t.Fatalf("unverified registrant lists tickets %v, want none", got)
	}
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/tickets?customer_id=1&search=Invoice", nil, attacker.AccessToken)
	if code != http.StatusOK || strings.Contains(string(body), "Invoice") {
		t.Fatalf("unverified registrant filtered list = %d (%s), want no tickets", code, body)
	}
	code, body = callAPI(t, h, http.MethodGet, ticketURL, nil, attacker.AccessToken)
	denied("view ticket", code, body)
	code, body = callAPI(t, h, http.MethodGet, ticketURL+"/comments", nil, attacker.AccessToken)
	denied("read comments", code, body)
	code, body = callAPI(t, h, http.MethodPost, ticketURL+"/comments", map[string]any{"body": "Please send it to my new address."}, attacker.AccessToken)
	denied("post comment", code, body)
	if n, err := a.Tables().Tickets.Comments.Find().Where(map[string]any{"TicketComments.ticket_id": victimTicket}).Count(ctx); err != nil || n != 1 {
		t.Fatalf("comments on the victim's ticket = %d (%v), want the 1 of the admin", n, err)
	}

	// An administrator creates the portal user of the other customer.
	newUser := map[string]any{"email": "verified@example.com", "name": "Verified", "password": "Secret!12345", "role": "customer"}
	for name, bad := range map[string]map[string]any{
		"email_verified in the body": {"email": "verified@example.com", "name": "Verified", "password": "Secret!12345", "email_verified": false},
	} {
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/users", bad, admin.AccessToken); code != http.StatusBadRequest {
			t.Fatalf("create user with %s = %d (%s), want 400", name, code, body)
		}
	}
	// Creating users is the administrator's: not the registrant's, not anonymous.
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/users", newUser, attacker.AccessToken); code != http.StatusForbidden {
		t.Fatalf("customer creates a user = %d (%s), want 403", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/users", newUser, ""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous creates a user = %d (%s), want 401", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/users", map[string]any{"email": "weak@example.com", "name": "Weak", "password": "short"}, admin.AccessToken); code != http.StatusUnprocessableEntity {
		t.Fatalf("create user with a weak password = %d (%s), want 422", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/users", map[string]any{"email": "victim@example.com", "name": "Dup", "password": "Secret!12345"}, admin.AccessToken); code != http.StatusConflict {
		t.Fatalf("create user with a taken email = %d (%s), want 409", code, body)
	}
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/users", newUser, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("admin creates user = %d (%s)", code, body)
	}
	var created struct {
		User struct {
			ID            int    `json:"id"`
			Role          string `json:"role"`
			EmailVerified bool   `json:"email_verified"`
		} `json:"user"`
	}
	mustDecode(t, body, &created)
	if !created.User.EmailVerified || created.User.Role != model.RoleCustomer || strings.Contains(string(body), "password") {
		t.Fatalf("admin-created user: %s, want a verified customer and no password hash", body)
	}
	// Editing a user does not change who vouched for the email.
	if code, body := callAPI(t, h, http.MethodPut, "/api/v1/users/"+itoa(attacker.User.ID), map[string]any{"name": "Mallory", "email_verified": true}, admin.AccessToken); code != http.StatusOK {
		t.Fatalf("edit user = %d (%s)", code, body)
	}
	if u, err = a.Tables().Users.Get(ctx, attacker.User.ID); err != nil || u.EmailVerified {
		t.Fatalf("email_verified after an edit = %v (%v), want false", u.EmailVerified, err)
	}
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "verified@example.com", "password": "Secret!12345"}, "")
	if code != http.StatusOK {
		t.Fatalf("login of the verified user = %d (%s)", code, body)
	}
	var verified authPayload
	mustDecode(t, body, &verified)

	if got := listed(verified.AccessToken); len(got) != 1 || got[0] != verifiedTicket {
		t.Fatalf("verified customer lists %v, want only ticket %d", got, verifiedTicket)
	}
	ownURL := "/api/v1/tickets/" + itoa(verifiedTicket)
	if code, body := callAPI(t, h, http.MethodGet, ownURL, nil, verified.AccessToken); code != http.StatusOK || !strings.Contains(string(body), "Invoice of verified@example.com") {
		t.Fatalf("verified customer views own ticket = %d (%s)", code, body)
	}
	if code, body := callAPI(t, h, http.MethodGet, ownURL+"/comments", nil, verified.AccessToken); code != http.StatusOK || !strings.Contains(string(body), "Your invoice is attached.") {
		t.Fatalf("verified customer reads comments = %d (%s)", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPost, ownURL+"/comments", map[string]any{"body": "Thank you."}, verified.AccessToken); code != http.StatusCreated {
		t.Fatalf("verified customer comments = %d (%s)", code, body)
	}
	// Verified, but still only its own customer's tickets.
	code, body = callAPI(t, h, http.MethodGet, ticketURL, nil, verified.AccessToken)
	if code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("verified customer views another customer's ticket = %d (%s)", code, body)
	}

	// `cake admin create` accounts are verified.
	root, err := a.Tables().Users.Get(ctx, admin.User.ID)
	if err != nil || !root.EmailVerified {
		t.Fatalf("administrator email_verified = %v (%v), want true", root.EmailVerified, err)
	}
}

// The lifetime asked for is the lifetime stored: 1 to 365 days, 365 when
// none is given, as GoCake's JWTFlow.IssueAPIKey has it.
func TestAPIKeyLifetimeIsPersisted(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@lifetime.test", "Admin", "Secret!12345")
	const day = 24 * time.Hour

	for name, tc := range map[string]struct {
		payload map[string]any
		want    time.Duration
	}{
		"one day":    {map[string]any{"name": "one day", "expires_in_days": 1}, day},
		"ninety":     {map[string]any{"name": "ninety", "expires_in_days": 90}, 90 * day},
		"a year":     {map[string]any{"name": "a year", "expires_in_days": 365}, 365 * day},
		"by default": {map[string]any{"name": "by default"}, 365 * day},
		"null":       {map[string]any{"name": "null", "expires_in_days": nil}, 365 * day},
	} {
		before := time.Now()
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/api-keys", tc.payload, admin.AccessToken)
		after := time.Now()
		if code != http.StatusCreated {
			t.Fatalf("%s: create key = %d (%s)", name, code, body)
		}
		var created struct {
			APIKey struct {
				ID        int
				ExpiresAt time.Time
			} `json:"api_key"`
		}
		mustDecode(t, body, &created)
		id := created.APIKey.ID
		// The response says what was stored.
		if d := created.APIKey.ExpiresAt.Sub(before.Add(tc.want)); d < -2*time.Second || d > 5*time.Second {
			t.Fatalf("%s: response ExpiresAt = %s, want %s after %s", name, created.APIKey.ExpiresAt, tc.want, before)
		}

		keys, err := a.Auth().ListAPIKeys(context.Background(), admin.User.ID)
		if err != nil {
			t.Fatalf("%s: list keys: %v", name, err)
		}
		found := false
		for _, key := range keys {
			if int(key.ID) != id {
				continue
			}
			found = true
			// Stored timestamps may drop the fraction of a second.
			if key.ExpiresAt.Before(before.Add(tc.want-2*time.Second)) || key.ExpiresAt.After(after.Add(tc.want+2*time.Second)) {
				t.Fatalf("%s: ExpiresAt = %s, want %s after %s", name, key.ExpiresAt, tc.want, before)
			}
		}
		if !found {
			t.Fatalf("%s: key %d is not stored", name, id)
		}
	}
	// A longer lifetime is refused, not shortened behind the caller's back.
	for _, days := range []int{0, -1, 366, 3650} {
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/api-keys", map[string]any{"name": "k", "expires_in_days": days}, admin.AccessToken)
		if code != http.StatusUnprocessableEntity || !strings.Contains(string(body), "expires_in_days") {
			t.Fatalf("expires_in_days=%d = %d (%s), want 422", days, code, body)
		}
	}
}

// TRUST_PROXY=true without TRUSTED_PROXIES would let any client name its
// own address: production refuses to start, and the application believes
// no forwarded address even when the server was told to.
func TestTrustProxyNeedsTrustedProxies(t *testing.T) {
	t.Run("refused in production", func(t *testing.T) {
		t.Setenv("TRUST_PROXY", "true")
		if err := bootstrapError(t); err == nil || !strings.Contains(err.Error(), "TRUST_PROXY") || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
			t.Fatalf("TRUST_PROXY=true alone: bootstrap error = %v", err)
		}
	})
	t.Run("not a boolean", func(t *testing.T) {
		t.Setenv("TRUST_PROXY", "maybe")
		if err := bootstrapError(t); err == nil || !strings.Contains(err.Error(), "TRUST_PROXY") {
			t.Fatalf("TRUST_PROXY=maybe: bootstrap error = %v", err)
		}
	})
	t.Run("accepted with proxies or off", func(t *testing.T) {
		t.Setenv("TRUST_PROXY", "true")
		t.Setenv("TRUSTED_PROXIES", "10.9.0.0/16")
		if err := bootstrapError(t); err != nil {
			t.Fatalf("TRUST_PROXY=true with TRUSTED_PROXIES: %v", err)
		}
		t.Setenv("TRUST_PROXY", "false")
		t.Setenv("TRUSTED_PROXIES", "")
		if err := bootstrapError(t); err != nil {
			t.Fatalf("TRUST_PROXY=false: %v", err)
		}
	})
	t.Run("forwarded addresses are ignored", func(t *testing.T) {
		t.Setenv("RATE_LIMIT_AUTH", "2")
		a, _ := newPlainApp(t)
		// The server as `cake server` builds it under TRUST_PROXY=true.
		h := cakehttp.NewServer(a, cakehttp.ServerConfig{TrustProxy: true}, slog.New(slog.DiscardHandler))
		const login, creds = "/api/v1/auth/login", `{"email":"nobody@example.com","password":"wrong-password"}`
		const client = "203.0.113.70:4000"
		for i, forwarded := range []string{"198.51.100.1", "198.51.100.2"} {
			if rec := requestFrom(h, http.MethodPost, login, creds, client, map[string]string{"X-Forwarded-For": forwarded}); rec.Code != http.StatusUnauthorized {
				t.Fatalf("login %d = %d, want 401", i+1, rec.Code)
			}
		}
		if rec := requestFrom(h, http.MethodPost, login, creds, client, map[string]string{"X-Forwarded-For": "198.51.100.3"}); rec.Code != http.StatusTooManyRequests {
			t.Fatalf("login with a third forged X-Forwarded-For = %d, want 429", rec.Code)
		}
	})
}

// Delegating users.add / users.edit to a custom role must never allow a
// non-admin user to create verified accounts or promote users to administrator.
func TestDelegatedUsersAddCannotCreateOrPromoteUsers(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@delegated.test", "Admin", "Secret!12345")

	// Create a custom role with users.add and users.edit permissions.
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/roles", map[string]any{
		"name":             "hr_helper",
		"description":      "Delegated user manager",
		"permissions_json": `{"users.index":"all","users.view":"all","users.add":"all","users.edit":"all"}`,
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create custom role = %d (%s)", code, body)
	}

	// Admin creates a user assigned to hr_helper and another regular sales user.
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/users", map[string]any{
		"name": "HR Helper", "email": "hr@delegated.test", "password": "Password!123", "role": "hr_helper",
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("admin create hr user = %d (%s)", code, body)
	}
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/users", map[string]any{
		"name": "Target Sales", "email": "target@delegated.test", "password": "Password!123", "role": "sales",
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("admin create target user = %d (%s)", code, body)
	}
	var targetResp struct {
		User struct{ ID int } `json:"user"`
	}
	mustDecode(t, body, &targetResp)

	// Log in as hr_helper.
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "hr@delegated.test", "password": "Password!123",
	}, "")
	if code != http.StatusOK {
		t.Fatalf("login hr_helper = %d (%s)", code, body)
	}
	var hr authPayload
	mustDecode(t, body, &hr)

	// Attempting to create an admin or sales account must be forbidden (403).
	for _, role := range []string{model.RoleAdmin, model.RoleSales, model.RoleCustomer} {
		code, body = callAPI(t, h, http.MethodPost, "/api/v1/users", map[string]any{
			"name": "Escalated", "email": "esc-" + role + "@delegated.test", "password": "Password!123", "role": role,
		}, hr.AccessToken)
		if code != http.StatusForbidden {
			t.Fatalf("delegated POST /api/v1/users role=%s = %d (%s), want 403", role, code, body)
		}
	}
	// Attempting to promote or deactivate another user must also be forbidden (403).
	if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(targetResp.User.ID)+"/role",
		map[string]any{"role": model.RoleAdmin}, hr.AccessToken); code != http.StatusForbidden {
		t.Fatalf("delegated PATCH role = %d (%s), want 403", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(targetResp.User.ID)+"/active",
		map[string]any{"is_active": false}, hr.AccessToken); code != http.StatusForbidden {
		t.Fatalf("delegated PATCH active = %d (%s), want 403", code, body)
	}
	_ = a
}
