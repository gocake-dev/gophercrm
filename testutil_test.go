package app_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/console"
	"github.com/gocake-dev/gocake/console/consoletest"
	"github.com/gocake-dev/gocake/datasource"
	"github.com/gocake-dev/gocake/jobs"
	"github.com/gocake-dev/gocake/mailer"

	app "github.com/gocake-dev/gophercrm/v2"
	"github.com/gocake-dev/gophercrm/v2/model"
)

type authPayload struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         struct {
		ID    int    `json:"id"`
		Email string `json:"email"`
		Role  string `json:"role"`
	} `json:"user"`
}

func newTestApp(t *testing.T) (*app.Application, http.Handler) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "gophercrm_v2.sqlite")
	t.Setenv("DATABASE_URL", "sqlite:///"+dbPath)
	setTestSecrets(t)
	t.Cleanup(func() { datasource.Drop("default") })

	a := app.New()
	migrate(t, a)
	h := cakehttp.NewServer(a, cakehttp.ServerConfig{}, slog.New(slog.DiscardHandler))
	testApps.Store(http.Handler(h), a)
	t.Cleanup(func() { testApps.Delete(http.Handler(h)) })
	return a, h
}

// Secrets of the test processes: random, and long enough for production
// mode, which the tests run in (DEBUG is not set).
const (
	testSecuritySalt = "gophercrm-test-security-salt-for-unit-tests-only"
	testJWTSecret    = "gophercrm-test-jwt-secret-for-unit-tests-only"
)

func setTestSecrets(t *testing.T) {
	t.Helper()
	t.Setenv("DEBUG", "false")
	t.Setenv("SECURITY_SALT", testSecuritySalt)
	t.Setenv("JWT_SECRET", testJWTSecret)
}

// testApps maps the handler of newTestApp to its application.
var testApps sync.Map

// createAdmin creates an administrator the way `cake admin create` does
// and logs in as it.
func createAdmin(t *testing.T, a *app.Application, h http.Handler, email, name, password string) authPayload {
	t.Helper()
	if _, err := a.Auth().CreateAdmin(context.Background(), name, email, password); err != nil {
		t.Fatalf("create admin %s: %v", email, err)
	}
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": email, "password": password}, "")
	if code != http.StatusOK {
		t.Fatalf("login %s = %d (%s)", email, code, body)
	}
	var out authPayload
	mustDecode(t, body, &out)
	return out
}

// migrate runs the pending migrations and leaves a bootstrapped.
func migrate(t *testing.T, a *app.Application) {
	t.Helper()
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
}

func callAPI(t *testing.T, h http.Handler, method, target string, payload any, token string) (int, []byte) {
	t.Helper()
	var body string
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = string(b)
	}
	var hdr map[string]string
	if token != "" {
		hdr = bearer(token)
	}
	rec := doJSON(t, h, method, target, body, hdr)
	return rec.Code, rec.Body.Bytes()
}

// registerUser adds a verified user to the application of h (from newTestApp):
// the first one as an administrator (`cake admin create`), and subsequent
// users as admin-created sales staff, then logs in and returns the tokens.
func registerUser(t *testing.T, h http.Handler, email, name, password string) authPayload {
	t.Helper()
	if v, ok := testApps.Load(h); ok {
		a := v.(*app.Application)
		n, err := a.Tables().Users.Find().Count(context.Background())
		if err != nil {
			t.Fatalf("count users: %v", err)
		}
		if n == 0 {
			return createAdmin(t, a, h, email, name, password)
		}
		if _, err := a.Auth().CreateUser(context.Background(), 0, name, email, password, model.RoleSales); err != nil {
			t.Fatalf("create sales user %s: %v", email, err)
		}
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": email, "password": password}, "")
		if code != http.StatusOK {
			t.Fatalf("login %s = %d (%s)", email, code, body)
		}
		var out authPayload
		mustDecode(t, body, &out)
		return out
	}
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":    email,
		"name":     name,
		"password": password,
	}, "")
	if code != http.StatusCreated {
		t.Fatalf("register %s = %d (%s)", email, code, body)
	}
	var out authPayload
	mustDecode(t, body, &out)
	return out
}

func mustDecode(t *testing.T, body []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(body, dst); err != nil {
		t.Fatalf("decode JSON %q: %v", string(body), err)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// useLoopbackOutbound captures the application's emails and lets it
// deliver webhooks to the given httptest servers (loopback addresses and
// their ports are refused by default); it returns the capturing transport.
func useLoopbackOutbound(t *testing.T, a *app.Application, servers ...*httptest.Server) *mailer.MemoryTransport {
	t.Helper()
	mem := mailer.NewMemoryTransport()
	out := &a.Tables().Outbound
	out.Mail = mem
	out.Egress.AllowedCIDRs = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	for _, srv := range servers {
		u, err := url.Parse(srv.URL)
		if err != nil {
			t.Fatalf("server URL: %v", err)
		}
		port, err := strconv.Atoi(u.Port())
		if err != nil {
			t.Fatalf("server port: %v", err)
		}
		out.Egress.AllowedPorts = append(out.Egress.AllowedPorts, port)
	}
	return mem
}

// drainJobs runs the queued background jobs until none is ready and
// returns how many ran; failing jobs stay queued for their retry.
func drainJobs(t *testing.T, a *app.Application) int {
	t.Helper()
	conn, err := a.Tables().Users.Connection()
	if err != nil {
		t.Fatalf("connection: %v", err)
	}
	n, err := jobs.RunAllPending(t.Context(), conn, a.Tables().JobRegistry())
	if err != nil {
		t.Fatalf("run jobs: %v", err)
	}
	return n
}

// hookReceiver is a webhook endpoint that records what it receives and
// answers with status (200 when zero).
type hookReceiver struct {
	*httptest.Server
	mu       sync.Mutex
	status   int
	requests []hookRequest
}

type hookRequest struct {
	Header http.Header
	Body   []byte
}

func newHookReceiver(t *testing.T) *hookReceiver {
	t.Helper()
	r := &hookReceiver{}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.requests = append(r.requests, hookRequest{Header: req.Header.Clone(), Body: body})
		status := r.status
		r.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
		}
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *hookReceiver) setStatus(status int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status = status
}

func (r *hookReceiver) received() []hookRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]hookRequest(nil), r.requests...)
}

// events returns the names of the events received, in order.
func (r *hookReceiver) events() []string {
	var names []string
	for _, req := range r.received() {
		names = append(names, req.Header.Get("X-GopherCRM-Event"))
	}
	return names
}

// mustCreate POSTs payload to path as token and returns the id of the
// created record, found under key in the 201 response.
func mustCreate(t *testing.T, h http.Handler, path, key string, payload map[string]any, token string) int {
	t.Helper()
	code, body := callAPI(t, h, http.MethodPost, path, payload, token)
	if code != http.StatusCreated {
		t.Fatalf("POST %s = %d (%s)", path, code, body)
	}
	var out map[string]struct {
		ID int `json:"id"`
	}
	mustDecode(t, body, &out)
	if out[key].ID <= 0 {
		t.Fatalf("POST %s: no %q id in %s", path, key, body)
	}
	return out[key].ID
}

// jsonBody encodes payload as a JSON request body.
func jsonBody(payload any) (string, error) {
	b, err := json.Marshal(payload)
	return string(b), err
}

// bootstrapError returns the error a new application's Bootstrap gives
// under the current environment.
func bootstrapError(t *testing.T) error {
	t.Helper()
	t.Setenv("DATABASE_URL", "sqlite:///"+filepath.Join(t.TempDir(), "boot.sqlite"))
	setTestSecrets(t)
	datasource.Drop("default")
	t.Cleanup(func() { datasource.Drop("default") })
	return app.New().Bootstrap(context.Background())
}
