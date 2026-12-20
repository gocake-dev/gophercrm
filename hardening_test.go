package app_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/console"
	"github.com/gocake-dev/gocake/console/consoletest"
	"github.com/gocake-dev/gocake/datasource"

	app "github.com/gocake-dev/gophercrm/v2"
	"github.com/gocake-dev/gophercrm/v2/model"
)

// Outside debug mode the application refuses to start on a missing or
// short SECURITY_SALT or JWT_SECRET, and never falls back to a generated
// development salt.
func TestProductionRefusesMissingOrWeakSecrets(t *testing.T) {
	for name, tc := range map[string]struct {
		debug, salt, jwt string
		want             []string
	}{
		"no salt":             {"false", "", testJWTSecret, []string{"SECURITY_SALT is not set"}},
		"short salt":          {"false", "only-sixteen-byt", testJWTSecret, []string{"SECURITY_SALT is too short (16 bytes; minimum 32)"}},
		"no JWT secret":       {"false", testSecuritySalt, "", []string{"JWT_SECRET is not set"}},
		"short JWT secret":    {"false", testSecuritySalt, strings.Repeat("j", 31), []string{"JWT_SECRET is too short (31 bytes; minimum 32)"}},
		"blank JWT secret":    {"false", testSecuritySalt, strings.Repeat(" ", 40), []string{"JWT_SECRET is not set"}},
		"neither":             {"false", "", "", []string{"SECURITY_SALT is not set", "JWT_SECRET is not set"}},
		"DEBUG unset":         {"", "", "", []string{"SECURITY_SALT is not set", "JWT_SECRET is not set"}},
		"DEBUG not exactly 1": {"1", "", "", []string{"SECURITY_SALT is not set", "JWT_SECRET is not set"}},
	} {
		t.Run(name, func(t *testing.T) {
			// A development salt must not appear in the working directory.
			t.Chdir(t.TempDir())
			t.Setenv("DATABASE_URL", "sqlite:///"+filepath.Join(t.TempDir(), "boot.sqlite"))
			t.Setenv("DEBUG", tc.debug)
			t.Setenv("SECURITY_SALT", tc.salt)
			t.Setenv("JWT_SECRET", tc.jwt)
			datasource.Drop("default")
			t.Cleanup(func() { datasource.Drop("default") })

			err := app.New().Bootstrap(context.Background())
			if err == nil {
				t.Fatal("Bootstrap succeeded, want a startup error")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("Bootstrap error = %q, want it to contain %q", err, want)
				}
			}
			if _, statErr := os.Stat(filepath.Join("tmp", "security-salt")); statErr == nil {
				t.Fatal("a development salt was generated outside debug mode")
			}
			if _, getErr := datasource.Get("default"); getErr == nil {
				t.Fatal("the database was configured despite the startup error")
			}
		})
	}

	t.Run("strong secrets start", func(t *testing.T) {
		if err := bootstrapError(t); err != nil {
			t.Fatalf("Bootstrap with strong secrets: %v", err)
		}
	})
	t.Run("no database", func(t *testing.T) {
		setTestSecrets(t)
		t.Setenv("DATABASE_URL", "")
		datasource.Drop("default")
		if err := app.New().Bootstrap(context.Background()); err == nil || !strings.Contains(err.Error(), "DATABASE_URL is not set") {
			t.Fatalf("Bootstrap without DATABASE_URL = %v", err)
		}
	})
	t.Run("debug mode generates a dev salt", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("DEBUG", "true")
		t.Setenv("SECURITY_SALT", "")
		t.Setenv("JWT_SECRET", "")
		t.Setenv("DATABASE_URL", "")
		datasource.Drop("default")
		t.Cleanup(func() { datasource.Drop("default") })
		if err := app.New().Bootstrap(context.Background()); err != nil {
			t.Fatalf("Bootstrap in debug mode: %v", err)
		}
		if _, err := os.Stat(filepath.Join("tmp", "security-salt")); err != nil {
			t.Fatalf("no development salt: %v", err)
		}
	})
}

// A setting that cannot be used stops the application at start.
func TestInvalidEdgeSettingsStopBootstrap(t *testing.T) {
	for name, value := range map[string]string{
		"TRUSTED_PROXIES":          "10.0.0.0/8, not-an-address",
		"RATE_LIMIT_AUTH":          "0",
		"RATE_LIMIT_PUBLIC":        "many",
		"PUBLIC_REGISTRATION_ROLE": "admin",
		"UI_DIST_DIR":              filepath.Join(t.TempDir(), "missing"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if err := bootstrapError(t); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("%s=%q: bootstrap error = %v", name, value, err)
			}
		})
	}
}

// newPlainApp is newTestApp without the suite's public registration.
func newPlainApp(t *testing.T) (*app.Application, http.Handler) {
	t.Helper()
	t.Setenv("DATABASE_URL", "sqlite:///"+filepath.Join(t.TempDir(), "plain.sqlite"))
	setTestSecrets(t)
	t.Cleanup(func() { datasource.Drop("default") })
	a := app.New()
	migrate(t, a)
	return a, cakehttp.NewServer(a, cakehttp.ServerConfig{}, slog.New(slog.DiscardHandler))
}

func TestPublicRegistrationIsClosedByDefault(t *testing.T) {
	t.Setenv("ALLOW_PUBLIC_REGISTRATION", "")
	a, h := newPlainApp(t)
	payload := map[string]any{"email": "first@example.com", "name": "First", "password": "Password123!"}

	code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/register", payload, "")
	if code != http.StatusForbidden || !strings.Contains(string(body), "public registration is disabled") {
		t.Fatalf("register by default = %d (%s), want 403 saying registration is disabled", code, body)
	}
	if n, _ := a.Tables().Users.Find().Count(context.Background()); n != 0 {
		t.Fatalf("users after a refused registration = %d, want 0", n)
	}
	for _, value := range []string{"false", "1", "yes"} {
		t.Setenv("ALLOW_PUBLIC_REGISTRATION", value)
		_, h := newPlainApp(t)
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/register", payload, ""); code != http.StatusForbidden {
			t.Fatalf("ALLOW_PUBLIC_REGISTRATION=%s: register = %d (%s), want 403", value, code, body)
		}
	}
}

// With ALLOW_PUBLIC_REGISTRATION=true registration works, and nobody
// becomes an administrator by it: not the first account of an empty
// database, and not any of several racing for that place.
func TestPublicRegistrationNeverCreatesAdmins(t *testing.T) {
	t.Setenv("ALLOW_PUBLIC_REGISTRATION", "true")
	a, h := newPlainApp(t)

	const racers = 8
	codes := make([]int, racers)
	var wg sync.WaitGroup
	for i := range racers {
		wg.Go(func() {
			codes[i], _ = callAPI(t, h, http.MethodPost, "/api/v1/auth/register",
				map[string]any{"email": "racer" + itoa(i) + "@example.com", "name": "Racer", "password": "Password123!"}, "")
		})
	}
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusCreated {
			t.Fatalf("racer %d: register = %d, want 201", i, code)
		}
	}
	users, err := a.Tables().Users.Find().All(context.Background())
	if err != nil || len(users) != racers {
		t.Fatalf("users = %d (err %v), want %d", len(users), err, racers)
	}
	for _, u := range users {
		if u.Role != model.RoleCustomer {
			t.Fatalf("registered user %s has role %q, want the default %q", u.Email, u.Role, model.RoleCustomer)
		}
	}

	// A forged role is refused, and staff roles are never permitted for public self-registration.
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/register",
		map[string]any{"email": "forged@example.com", "name": "Forged", "password": "Password123!", "role": "admin"}, ""); code != http.StatusBadRequest {
		t.Fatalf("register with a role = %d (%s), want 400", code, body)
	}
	for _, staffRole := range []string{"sales", "support", "admin"} {
		t.Setenv("PUBLIC_REGISTRATION_ROLE", staffRole)
		if err := bootstrapError(t); err == nil || !strings.Contains(err.Error(), "PUBLIC_REGISTRATION_ROLE") {
			t.Fatalf("PUBLIC_REGISTRATION_ROLE=%s: bootstrap error = %v, want rejection", staffRole, err)
		}
	}
}

// runCake runs a console command of a and returns its exit code and output.
func runCake(t *testing.T, a *app.Application, args ...string) (int, string) {
	t.Helper()
	datasource.Drop("default")
	out := consoletest.NewStubOutput()
	errOut := consoletest.NewStubOutput()
	code, err := console.NewCommandRunner(a, "cake").Run(context.Background(), append([]string{"cake"}, args...), console.NewConsoleIo(out, errOut, nil))
	if err != nil {
		t.Fatalf("cake %v: %v", args, err)
	}
	return code, out.Output() + "\n" + errOut.Output()
}

func TestAdminCreateCommand(t *testing.T) {
	a, h := newPlainApp(t)

	code, out := runCake(t, a, "admin", "create", "--name", "Root Admin", "--email", "Root@Example.com", "--password", "Password!123")
	if code != console.CodeSuccess || !strings.Contains(out, "root@example.com") {
		t.Fatalf("admin create = %d (%s)", code, out)
	}
	status, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "root@example.com", "password": "Password!123"}, "")
	var login authPayload
	mustDecode(t, body, &login)
	if status != http.StatusOK || login.User.Role != model.RoleAdmin {
		t.Fatalf("login of the created admin = %d, role %q (%s)", status, login.User.Role, body)
	}
	if n, _ := a.Tables().AuditLogs.Find().Where(map[string]any{"AuditLogs.action": "admin.created"}).Count(context.Background()); n != 1 {
		t.Fatalf("admin.created audit entries = %d, want 1", n)
	}

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"duplicate email": {[]string{"--name", "Twin", "--email", "root@example.com", "--password", "Password!123"}, "Conflict: an account with this email already exists"},
		"short password":  {[]string{"--name", "Weak", "--email", "weak@example.com", "--password", "Short!1"}, "Weak password"},
		"letters only":    {[]string{"--name", "Weak", "--email", "weak@example.com", "--password", "onlylettershere"}, "Weak password"},
		"invalid email":   {[]string{"--name", "Bad", "--email", "not-an-email", "--password", "Password!123"}, "Invalid input"},
		"missing email":   {[]string{"--name", "Nobody", "--password", "Password!123"}, "Missing --email (or ADMIN_EMAIL)"},
	} {
		t.Run(name, func(t *testing.T) {
			code, out := runCake(t, a, append([]string{"admin", "create"}, tc.args...)...)
			if code != console.CodeError || !strings.Contains(out, tc.want) {
				t.Fatalf("admin create = %d (%s), want an error containing %q", code, out, tc.want)
			}
		})
	}
	if n, _ := a.Tables().Users.Find().Count(context.Background()); n != 1 {
		t.Fatalf("users = %d, want only the first admin", n)
	}

	t.Run("from the environment", func(t *testing.T) {
		t.Setenv("ADMIN_NAME", "Env Admin")
		t.Setenv("ADMIN_EMAIL", "env@example.com")
		t.Setenv("ADMIN_PASSWORD", "Password!456")
		if code, out := runCake(t, a, "admin", "create"); code != console.CodeSuccess {
			t.Fatalf("admin create from the environment = %d (%s)", code, out)
		}
		u, err := a.Tables().Users.Find().Where(map[string]any{"Users.email": "env@example.com"}).First(context.Background())
		if err != nil || u == nil || u.Role != model.RoleAdmin || !u.IsActive || u.Name != "Env Admin" {
			t.Fatalf("admin from the environment = %+v (err %v)", u, err)
		}
	})
}

// Concurrent `admin create` calls for one email create one administrator:
// one succeeds, every other one reports the conflict.
func TestConcurrentAdminCreateYieldsOneAdmin(t *testing.T) {
	a, _ := newPlainApp(t)
	const callers = 12
	errs := make([]error, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			<-start
			_, errs[i] = a.Auth().CreateAdmin(context.Background(), "Admin "+itoa(i), "Owner@Example.com", "Password!123")
		})
	}
	close(start)
	wg.Wait()

	created, conflicts := 0, 0
	for i, err := range errs {
		switch {
		case err == nil:
			created++
		case errors.Is(err, model.ErrEmailAlreadyRegistered):
			conflicts++
		default:
			t.Fatalf("caller %d: unexpected error %v", i, err)
		}
	}
	if created != 1 || conflicts != callers-1 {
		t.Fatalf("created %d and %d conflicts, want 1 and %d", created, conflicts, callers-1)
	}
	admins, err := a.Tables().Users.Find().All(context.Background())
	if err != nil || len(admins) != 1 || admins[0].Role != model.RoleAdmin || admins[0].Email != "owner@example.com" {
		t.Fatalf("users = %+v (err %v), want the one admin", admins, err)
	}
	if n, _ := a.Tables().AuditLogs.Find().Where(map[string]any{"AuditLogs.action": "admin.created"}).Count(context.Background()); n != 1 {
		t.Fatalf("admin.created audit entries = %d, want 1", n)
	}
}

// requestFrom sends a JSON request from remoteAddr with headers.
func requestFrom(h http.Handler, method, target, body, remoteAddr string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.RemoteAddr = remoteAddr
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRateLimitOnAuthAndPublicEndpoints(t *testing.T) {
	t.Setenv("RATE_LIMIT_AUTH", "3")
	t.Setenv("RATE_LIMIT_PUBLIC", "2")
	t.Setenv("TRUSTED_PROXIES", "10.9.0.0/16")
	_, h := newPlainApp(t)
	const login, creds = "/api/v1/auth/login", `{"email":"nobody@example.com","password":"wrong-password"}`
	const client, proxy = "203.0.113.7:4000", "10.9.0.1:4000"

	// A burst from one address: 3 attempts are answered, the 4th is 429.
	for i := range 3 {
		if rec := requestFrom(h, http.MethodPost, login, creds, client, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("login %d = %d (%s), want 401", i+1, rec.Code, rec.Body.String())
		}
	}
	limited := requestFrom(h, http.MethodPost, login, creds, client, nil)
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") == "" {
		t.Fatalf("login beyond the limit = %d, Retry-After %q (%s), want 429", limited.Code, limited.Header().Get("Retry-After"), limited.Body.String())
	}
	if !strings.Contains(limited.Body.String(), `"code": 429`) {
		t.Fatalf("429 is not the JSON error: %s", limited.Body.String())
	}
	// A forwarded address from an untrusted client does not buy a new budget.
	if rec := requestFrom(h, http.MethodPost, login, creds, client, map[string]string{"X-Forwarded-For": "198.51.100.1"}); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("login with a spoofed X-Forwarded-For = %d, want 429", rec.Code)
	}
	// Each endpoint and each address has its own budget.
	if rec := requestFrom(h, http.MethodPost, "/api/v1/auth/refresh", `{"refresh_token":"x"}`, client, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh = %d (%s), want 401: its budget is its own", rec.Code, rec.Body.String())
	}
	if rec := requestFrom(h, http.MethodPost, login, creds, "203.0.113.8:4000", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login from another address = %d, want 401", rec.Code)
	}
	// Behind a trusted proxy the client is the forwarded address.
	for i := range 3 {
		if rec := requestFrom(h, http.MethodPost, login, creds, proxy, map[string]string{"X-Forwarded-For": "198.51.100.20"}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("proxied login %d = %d, want 401", i+1, rec.Code)
		}
	}
	if rec := requestFrom(h, http.MethodPost, login, creds, proxy, map[string]string{"X-Forwarded-For": "198.51.100.20"}); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("proxied login beyond the limit = %d, want 429", rec.Code)
	}
	if rec := requestFrom(h, http.MethodPost, login, creds, proxy, map[string]string{"X-Forwarded-For": "198.51.100.21"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("another client behind the proxy = %d, want 401", rec.Code)
	}

	// Registration (closed here) and the public endpoints are limited too.
	for i := range 3 {
		if rec := requestFrom(h, http.MethodPost, "/api/v1/auth/register", `{}`, client, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("register %d = %d, want 403", i+1, rec.Code)
		}
	}
	if rec := requestFrom(h, http.MethodPost, "/api/v1/auth/register", `{}`, client, nil); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("register beyond the limit = %d, want 429", rec.Code)
	}
	for i := range 2 {
		if rec := requestFrom(h, http.MethodGet, "/api/v1/public/forms/none", "", client, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("public form %d = %d, want 404", i+1, rec.Code)
		}
	}
	if rec := requestFrom(h, http.MethodGet, "/api/v1/public/quotes/none", "", client, nil); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("public endpoint beyond the limit = %d, want 429", rec.Code)
	}
	// Other endpoints are not limited.
	for range 10 {
		if rec := requestFrom(h, http.MethodGet, "/api/v1/health", "", client, nil); rec.Code != http.StatusOK {
			t.Fatalf("health = %d, want 200", rec.Code)
		}
	}
}

func TestCORSAllowsAPIKeyHeader(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://crm.example.com")
	_, h := newPlainApp(t)
	rec := requestFrom(h, http.MethodOptions, "/api/v1/leads", "", "203.0.113.7:4000", map[string]string{
		"Origin":                         "https://crm.example.com",
		"Access-Control-Request-Method":  "GET",
		"Access-Control-Request-Headers": "x-api-key, content-type",
	})
	allowed := strings.ToLower(rec.Header().Get("Access-Control-Allow-Headers"))
	if rec.Code >= 300 || !strings.Contains(allowed, "x-api-key") || rec.Header().Get("Access-Control-Allow-Origin") != "https://crm.example.com" {
		t.Fatalf("preflight = %d, Allow-Headers %q, Allow-Origin %q", rec.Code, allowed, rec.Header().Get("Access-Control-Allow-Origin"))
	}
}

// /readyz pings the database: 200 while it answers, 503 when it does not.
// /healthz is liveness only and stays 200.
func TestReadinessChecksTheDatabase(t *testing.T) {
	_, h := newPlainApp(t)
	rec := doJSON(t, h, http.MethodGet, "/readyz", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"database":"ok"`) {
		t.Fatalf("readyz = %d (%s), want 200 with the database ok", rec.Code, rec.Body.String())
	}

	// A database that cannot be opened: its folder does not exist.
	setTestSecrets(t)
	t.Setenv("DATABASE_URL", "sqlite:///"+filepath.Join(t.TempDir(), "missing", "dir", "gone.sqlite"))
	datasource.Drop("default")
	down := app.New()
	if err := down.Bootstrap(context.Background()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	h = cakehttp.NewServer(down, cakehttp.ServerConfig{}, slog.New(slog.DiscardHandler))
	rec = doJSON(t, h, http.MethodGet, "/readyz", "", nil)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"database":"unhealthy"`) {
		t.Fatalf("readyz without a database = %d (%s), want 503", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "gone.sqlite") {
		t.Fatalf("readyz leaks the database error: %s", rec.Body.String())
	}
	if rec = doJSON(t, h, http.MethodGet, "/healthz", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("healthz without a database = %d, want 200", rec.Code)
	}
}

// The lists that are not scaffold indexes are bounded: ?limit= (100 by
// default, 200 at most) and ?offset=, with the response shape kept.
func TestSubresourceListsAreBounded(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@bounds.test", "Admin", "Secret!12345")
	ctx := context.Background()
	for i := range 205 {
		if err := a.Tables().WriteAudit(ctx, "role", "test.entry", &admin.User.ID, nil, map[string]any{"n": i}); err != nil {
			t.Fatalf("audit: %v", err)
		}
	}
	type page struct {
		AuditLogs  []map[string]any `json:"audit_logs"`
		Pagination struct {
			Limit   int  `json:"limit"`
			Offset  int  `json:"offset"`
			HasMore bool `json:"has_more"`
		} `json:"pagination"`
	}
	get := func(query string) page {
		t.Helper()
		code, body := callAPI(t, h, http.MethodGet, "/api/v1/audit-logs"+query, nil, admin.AccessToken)
		if code != http.StatusOK {
			t.Fatalf("audit logs%s = %d (%s)", query, code, body)
		}
		var out page
		mustDecode(t, body, &out)
		return out
	}
	for query, want := range map[string]struct {
		rows, limit int
		more        bool
	}{
		"":                              {100, 100, true},
		"?limit=5":                      {5, 5, true},
		"?limit=1000":                   {200, 200, true},
		"?limit=200&offset=200":         {6, 200, false}, // 205 + admin.created
		"?category=role&limit=3":        {3, 3, true},
		"?category=nothing":             {0, 100, false},
		"?limit=50&offset=100000":       {0, 50, false},
		"?limit=10&offset=0&category=x": {0, 10, false},
	} {
		got := get(query)
		if len(got.AuditLogs) != want.rows || got.Pagination.Limit != want.limit || got.Pagination.HasMore != want.more {
			t.Fatalf("audit logs%s: %d rows, pagination %+v; want %d rows, limit %d, has_more %v",
				query, len(got.AuditLogs), got.Pagination, want.rows, want.limit, want.more)
		}
	}
	// Newest first, and the offset continues where the page ended.
	first, second := get("?limit=2"), get("?limit=2&offset=2")
	if first.AuditLogs[0]["id"].(float64) <= first.AuditLogs[1]["id"].(float64) || second.AuditLogs[0]["id"].(float64) >= first.AuditLogs[1]["id"].(float64) {
		t.Fatalf("pages out of order: %v then %v", first.AuditLogs, second.AuditLogs)
	}
	for _, query := range []string{"?limit=0", "?limit=-1", "?limit=ten", "?offset=-5", "?offset=x"} {
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/audit-logs"+query, nil, admin.AccessToken); code != http.StatusUnprocessableEntity {
			t.Fatalf("audit logs%s = %d (%s), want 422", query, code, body)
		}
	}

	// The other bounded lists accept the same window and keep their keys.
	deal := mustCreate(t, h, "/api/v1/deals", "deal", map[string]any{"title": "Bounded", "amount_minor": 100, "currency": "EUR"}, admin.AccessToken)
	ticket := mustCreate(t, h, "/api/v1/tickets", "ticket", map[string]any{"subject": "Bounded", "description": "x"}, admin.AccessToken)
	for i := range 3 {
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/tickets/"+itoa(ticket)+"/comments", map[string]any{"body": "comment " + itoa(i)}, admin.AccessToken); code != http.StatusCreated {
			t.Fatalf("comment = %d (%s)", code, body)
		}
	}
	for path, key := range map[string]string{
		"/api/v1/deals/" + itoa(deal) + "/history":      "history",
		"/api/v1/tickets/" + itoa(ticket) + "/comments": "comments",
	} {
		code, body := callAPI(t, h, http.MethodGet, path+"?limit=1", nil, admin.AccessToken)
		var out map[string]any
		mustDecode(t, body, &out)
		rows, _ := out[key].([]any)
		if code != http.StatusOK || len(rows) != 1 || out["pagination"] == nil {
			t.Fatalf("GET %s?limit=1 = %d (%s), want one row under %q", path, code, body, key)
		}
		if code, _ := callAPI(t, h, http.MethodGet, path+"?limit=0", nil, admin.AccessToken); code != http.StatusUnprocessableEntity {
			t.Fatalf("GET %s?limit=0 = %d, want 422", path, code)
		}
	}
	code, body := callAPI(t, h, http.MethodGet, "/api/v1/tickets/"+itoa(ticket)+"/comments?limit=2&offset=2", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "comment 2") || strings.Contains(string(body), "comment 1") {
		t.Fatalf("comments from offset 2 = %d (%s)", code, body)
	}
}

// A role's permissions are read from the database on every request: a
// grant or a revocation applies to the very next request of its users,
// with their token unchanged.
func TestRolePermissionChangesApplyImmediately(t *testing.T) {
	_, h := newTestApp(t)
	admin := registerUser(t, h, "admin@perms.test", "Admin", "Secret!12345")
	user := registerUser(t, h, "auditor@perms.test", "Auditor", "Secret!12345")

	role := mustCreate(t, h, "/api/v1/roles", "customRole", map[string]any{"name": "auditor", "permissions_json": `{"leads.index":"all"}`}, admin.AccessToken)
	if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(user.User.ID)+"/role", map[string]any{"role": "auditor"}, admin.AccessToken); code != http.StatusOK {
		t.Fatalf("assign role = %d (%s)", code, body)
	}
	setPermissions := func(permissions string) {
		t.Helper()
		if code, body := callAPI(t, h, http.MethodPut, "/api/v1/roles/"+itoa(role), map[string]any{"permissions_json": permissions}, admin.AccessToken); code != http.StatusOK {
			t.Fatalf("set permissions %s = %d (%s)", permissions, code, body)
		}
	}
	expect := func(step, path string, want int) {
		t.Helper()
		if code, body := callAPI(t, h, http.MethodGet, path, nil, user.AccessToken); code != want {
			t.Fatalf("%s: GET %s = %d (%s), want %d", step, path, code, body, want)
		}
	}
	permissions := func() map[string]any {
		t.Helper()
		_, body := callAPI(t, h, http.MethodGet, "/api/v1/auth/me", nil, user.AccessToken)
		var me struct {
			Permissions map[string]any `json:"permissions"`
		}
		mustDecode(t, body, &me)
		return me.Permissions
	}

	expect("initial grant", "/api/v1/leads", http.StatusOK)
	expect("initial grant", "/api/v1/deals", http.StatusForbidden)

	setPermissions(`{"leads.index":"all","deals.index":"all"}`)
	expect("after a grant", "/api/v1/deals", http.StatusOK)
	if permissions()["deals.index"] != "all" {
		t.Fatalf("effective permissions after a grant = %v", permissions())
	}

	setPermissions(`{"deals.index":"all"}`)
	expect("after a revocation", "/api/v1/leads", http.StatusForbidden)
	expect("after a revocation", "/api/v1/deals", http.StatusOK)
	if _, still := permissions()["leads.index"]; still {
		t.Fatalf("effective permissions after a revocation = %v", permissions())
	}

	// Moving the user to another role applies at once as well.
	if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(user.User.ID)+"/role", map[string]any{"role": "customer"}, admin.AccessToken); code != http.StatusOK {
		t.Fatalf("change role = %d (%s)", code, body)
	}
	expect("after a role change", "/api/v1/deals", http.StatusForbidden)
}

func TestAPIKeyExpiryIsValidated(t *testing.T) {
	_, h := newTestApp(t)
	admin := registerUser(t, h, "admin@expiry.test", "Admin", "Secret!12345")
	for name, tc := range map[string]struct {
		payload map[string]any
		want    int
	}{
		"zero":            {map[string]any{"name": "k", "expires_in_days": 0}, http.StatusUnprocessableEntity},
		"negative":        {map[string]any{"name": "k", "expires_in_days": -30}, http.StatusUnprocessableEntity},
		"over a year":     {map[string]any{"name": "k", "expires_in_days": 366}, http.StatusUnprocessableEntity},
		"ten years":       {map[string]any{"name": "k", "expires_in_days": 3650}, http.StatusUnprocessableEntity},
		"absurd":          {map[string]any{"name": "k", "expires_in_days": 9000000000000000000}, http.StatusUnprocessableEntity},
		"not a number":    {map[string]any{"name": "k", "expires_in_days": "soon"}, http.StatusBadRequest},
		"fractional":      {map[string]any{"name": "k", "expires_in_days": 1.5}, http.StatusBadRequest},
		"blank name":      {map[string]any{"name": "   ", "expires_in_days": 30}, http.StatusUnprocessableEntity},
		"overlong name":   {map[string]any{"name": strings.Repeat("n", 121)}, http.StatusUnprocessableEntity},
		"one day":         {map[string]any{"name": "k", "expires_in_days": 1}, http.StatusCreated},
		"a year":          {map[string]any{"name": "k", "expires_in_days": 365}, http.StatusCreated},
		"without expiry":  {map[string]any{"name": "k"}, http.StatusCreated},
		"explicitly null": {map[string]any{"name": "k", "expires_in_days": nil}, http.StatusCreated},
	} {
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/api-keys", tc.payload, admin.AccessToken)
		if code != tc.want {
			t.Fatalf("%s: create API key = %d (%s), want %d", name, code, body, tc.want)
		}
		if tc.want == http.StatusUnprocessableEntity && name != "blank name" && name != "overlong name" && !strings.Contains(string(body), "expires_in_days") {
			t.Fatalf("%s: the error does not name expires_in_days: %s", name, body)
		}
	}
}

// Create and update endpoints refuse a JSON field the record does not
// have instead of dropping it silently.
func TestUnknownJSONFieldsAreRejected(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@strict.test", "Admin", "Secret!12345")
	lead := mustCreate(t, h, "/api/v1/leads", "lead", map[string]any{"first_name": "Ada", "last_name": "Lovelace", "email": "ada@strict.test"}, admin.AccessToken)

	for name, tc := range map[string]struct {
		method, path string
		payload      map[string]any
	}{
		"lead create":    {http.MethodPost, "/api/v1/leads", map[string]any{"first_name": "A", "last_name": "B", "email": "x@strict.test", "is_admin": true}},
		"lead update":    {http.MethodPut, "/api/v1/leads/" + itoa(lead), map[string]any{"first_name": "A", "nickname": "ada"}},
		"company create": {http.MethodPost, "/api/v1/companies", map[string]any{"name": "Acme", "valuation": 5}},
		"user update":    {http.MethodPut, "/api/v1/users/" + itoa(admin.User.ID), map[string]any{"name": "Root", "password_hash": "x"}},
		"role create":    {http.MethodPost, "/api/v1/roles", map[string]any{"name": "r", "permissions": map[string]any{"*": "all"}}},
		"webhook create": {http.MethodPost, "/api/v1/webhooks", map[string]any{"url": "https://example.com/hook", "events": "all", "insecure": true}},
	} {
		code, body := callAPI(t, h, tc.method, tc.path, tc.payload, admin.AccessToken)
		if code != http.StatusBadRequest || !strings.Contains(string(body), "unknown field") {
			t.Fatalf("%s = %d (%s), want 400 naming the unknown field", name, code, body)
		}
	}
	if n, _ := a.Tables().Leads.Find().Count(context.Background()); n != 1 {
		t.Fatalf("leads = %d, want only the valid one", n)
	}
	// Read-only fields a client was given may come back: they are ignored.
	code, body := callAPI(t, h, http.MethodPut, "/api/v1/leads/"+itoa(lead),
		map[string]any{"id": lead, "first_name": "Augusta", "created_at": "2020-01-01T00:00:00Z"}, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "Augusta") || strings.Contains(string(body), "2020-01-01") {
		t.Fatalf("update echoing read-only fields = %d (%s)", code, body)
	}
}

// With UI_DIST_DIR the built UI is served from the API's origin, with the
// fallback to index.html a single-page application needs.
func TestSameOriginUIServing(t *testing.T) {
	dist := t.TempDir()
	for name, content := range map[string]string{
		"index.html":       "<!doctype html><title>GopherCRM</title>",
		"assets/app.js":    "console.log('ui')",
		"favicon.svg":      "<svg xmlns='http://www.w3.org/2000/svg'/>",
		"../ui-secret.txt": "outside the UI folder",
	} {
		path := filepath.Join(dist, "ui", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("UI_DIST_DIR", filepath.Join(dist, "ui"))
	_, h := newPlainApp(t)

	for path, want := range map[string]struct {
		code            int
		contentType     string
		body            string
		cacheControlHas string
	}{
		"/":                           {http.StatusOK, "text/html", "<title>GopherCRM</title>", "no-cache"},
		"/index.html":                 {http.StatusOK, "text/html", "<title>GopherCRM</title>", "no-cache"},
		"/leads/42":                   {http.StatusOK, "text/html", "<title>GopherCRM</title>", "no-cache"},
		"/login":                      {http.StatusOK, "text/html", "<title>GopherCRM</title>", "no-cache"},
		"/assets":                     {http.StatusOK, "text/html", "<title>GopherCRM</title>", "no-cache"},
		"/assets/app.js":              {http.StatusOK, "javascript", "console.log('ui')", "immutable"},
		"/favicon.svg":                {http.StatusOK, "image/svg+xml", "<svg", "no-cache"},
		"/assets/missing.js":          {http.StatusNotFound, "application/json", "", ""},
		"/api/v1/health":              {http.StatusOK, "application/json", `"status":"ok"`, ""},
		"/api/v1/no-such-route":       {http.StatusNotFound, "application/json", "", ""},
		"/api":                        {http.StatusNotFound, "application/json", "", ""},
		"/api/v1/leads":               {http.StatusUnauthorized, "application/json", "", ""},
		"/healthz":                    {http.StatusOK, "application/json", `"status":"ok"`, ""},
		"/readyz":                     {http.StatusOK, "application/json", `"database":"ok"`, ""},
		"/../ui-secret.txt":           {http.StatusNotFound, "application/json", "", ""},
		"/assets/../../ui-secret.txt": {http.StatusNotFound, "application/json", "", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://crm.test/", nil)
		req.URL.Path = path
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != want.code || !strings.Contains(rec.Header().Get("Content-Type"), want.contentType) || !strings.Contains(body, want.body) {
			t.Fatalf("GET %s = %d %q (%s), want %d %q containing %q", path, rec.Code, rec.Header().Get("Content-Type"), body, want.code, want.contentType, want.body)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), want.cacheControlHas) {
			t.Fatalf("GET %s: Cache-Control %q, want %q", path, rec.Header().Get("Cache-Control"), want.cacheControlHas)
		}
		if strings.Contains(body, "outside the UI folder") {
			t.Fatalf("GET %s served a file outside the UI folder", path)
		}
		if want.contentType == "text/html" && rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("GET %s: the security headers are missing", path)
		}
	}
	// Only GET and HEAD are the UI's.
	if rec := doJSON(t, h, http.MethodPost, "/login", `{}`, nil); rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "GopherCRM</title>") {
		t.Fatalf("POST /login = %d (%s), want no UI page", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodHead, "/leads", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("HEAD /leads = %d, want 200", rec.Code)
	}

	// Without a UI folder the API answers alone.
	t.Setenv("UI_DIST_DIR", "")
	t.Chdir(t.TempDir())
	_, h = newPlainApp(t)
	if rec := doJSON(t, h, http.MethodGet, "/leads/42", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET /leads/42 without a UI = %d, want 404", rec.Code)
	}
}

// GoCake's names for the mail transport, the public URL and the embedded
// worker win; the names GopherCRM used before still work.
func TestCanonicalEnvironmentNamesWithFallbacks(t *testing.T) {
	t.Run("canonical names win", func(t *testing.T) {
		t.Setenv("APP_FULL_BASE_URL", "https://crm.example.com/")
		t.Setenv("PUBLIC_BASE_URL", "https://old.example.com")
		t.Setenv("MAILER_URL", "memory://")
		t.Setenv("MAIL_URL", "carrier-pigeon://coop")
		a, _ := newPlainApp(t)
		if out := a.Tables().Outbound; out.PublicBaseURL != "https://crm.example.com" || out.Mail == nil {
			t.Fatalf("outbound = %+v", out)
		}
	})
	t.Run("old names still work", func(t *testing.T) {
		t.Setenv("APP_FULL_BASE_URL", "")
		t.Setenv("MAILER_URL", "")
		t.Setenv("PUBLIC_BASE_URL", "https://old.example.com")
		t.Setenv("MAIL_URL", "memory://")
		a, _ := newPlainApp(t)
		if out := a.Tables().Outbound; out.PublicBaseURL != "https://old.example.com" || out.Mail == nil {
			t.Fatalf("outbound = %+v", out)
		}
	})
	t.Run("an invalid MAILER_URL is named", func(t *testing.T) {
		t.Setenv("MAILER_URL", "carrier-pigeon://coop")
		if err := bootstrapError(t); err == nil || !strings.Contains(err.Error(), "MAILER_URL") {
			t.Fatalf("bootstrap error = %v", err)
		}
	})
	for name, env := range map[string][2]string{
		"EMBEDDED_WORKER=false":                    {"false", ""},
		"EMBEDDED_WORKER=0":                        {"0", ""},
		"BACKGROUND_JOBS=off":                      {"", "off"},
		"EMBEDDED_WORKER=off over BACKGROUND_JOBS": {"off", "on"},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := newPlainApp(t)
			t.Setenv("EMBEDDED_WORKER", env[0])
			t.Setenv("BACKGROUND_JOBS", env[1])
			// With the worker disabled RunBackground returns at once
			// instead of serving until its context ends.
			if err := a.RunBackground(context.Background()); err != nil {
				t.Fatalf("RunBackground = %v", err)
			}
		})
	}
}
