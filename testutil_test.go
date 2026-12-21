package app_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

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
	return newTestAppOn(t, newTestDB(t, defaultTestDialect(t)))
}

// newTestAppOn builds a migrated application on the database dsn names.
func newTestAppOn(t *testing.T, dsn string) (*app.Application, http.Handler) {
	t.Helper()
	t.Setenv("DATABASE_URL", dsn)
	setTestSecrets(t)
	t.Cleanup(func() { datasource.Drop("default") })

	a := app.New()
	migrate(t, a)
	h := cakehttp.NewServer(a, cakehttp.ServerConfig{}, slog.New(slog.DiscardHandler))
	testApps.Store(http.Handler(h), a)
	t.Cleanup(func() { testApps.Delete(http.Handler(h)) })
	return a, h
}

// The database dialects the tests can run on. SQLite is always active;
// PostgreSQL and MySQL/MariaDB join when the URL of a test server is set
// (scheme://user:password@host:port, without a database name).
const (
	dialectSQLite   = "sqlite"
	dialectPostgres = "postgres"
	dialectMySQL    = "mysql"

	envTestPostgresURL = "GOCAKE_TEST_POSTGRES_URL"
	envTestMySQLURL    = "GOCAKE_TEST_MYSQL_URL"
	envTestDialect     = "GOPHERCRM_TEST_DIALECT"
)

// defaultTestDialect is the dialect of newTestApp, the application every
// test other than the multi-database one runs on: SQLite, or the one
// GOPHERCRM_TEST_DIALECT names (postgres or mysql, with its server URL set)
// to run the whole suite on that database.
func defaultTestDialect(t *testing.T) string {
	t.Helper()
	switch d := strings.ToLower(strings.TrimSpace(os.Getenv(envTestDialect))); d {
	case "", dialectSQLite:
		return dialectSQLite
	case dialectPostgres, dialectMySQL:
		return d
	default:
		t.Fatalf("%s=%q: want sqlite, postgres or mysql", envTestDialect, d)
		return ""
	}
}

// activeDialects returns the dialects enabled in the current environment.
func activeDialects() []string {
	dialects := []string{dialectSQLite}
	if strings.TrimSpace(os.Getenv(envTestPostgresURL)) != "" {
		dialects = append(dialects, dialectPostgres)
	}
	if strings.TrimSpace(os.Getenv(envTestMySQLURL)) != "" {
		dialects = append(dialects, dialectMySQL)
	}
	return dialects
}

// runOnEveryDB runs fn as a subtest per active dialect, each on a fresh,
// migrated application with its own isolated database.
func runOnEveryDB(t *testing.T, fn func(t *testing.T, dialect string, a *app.Application, h http.Handler)) {
	t.Helper()
	for _, dialect := range activeDialects() {
		t.Run(dialect, func(t *testing.T) {
			a, h := newTestAppOn(t, newTestDB(t, dialect))
			fn(t, dialect, a, h)
		})
	}
}

// newTestDB provisions an isolated database for dialect and returns its
// DSN. A SQLite database is a file in the test's temporary folder; on a
// server a database named gocake_gophercrm_<random> is created and dropped again when
// the test ends.
func newTestDB(t *testing.T, dialect string) string {
	t.Helper()
	name := "gocake_gophercrm_" + randomHex(6)
	switch dialect {
	case dialectSQLite:
		return "sqlite:///" + filepath.Join(t.TempDir(), name+".sqlite")
	case dialectPostgres:
		server := testServerURL(t, envTestPostgresURL)
		adminURL := *server
		adminURL.Path = "/postgres"
		cc, err := pgx.ParseConfig(adminURL.String())
		if err != nil {
			t.Fatalf("%s: %v", envTestPostgresURL, err)
		}
		admin := sql.OpenDB(stdlib.GetConnector(*cc))
		createTestDB(t, admin, `CREATE DATABASE "`+name+`"`, `DROP DATABASE IF EXISTS "`+name+`" WITH (FORCE)`)
	case dialectMySQL:
		server := testServerURL(t, envTestMySQLURL)
		cfg := mysql.NewConfig()
		if server.User != nil {
			cfg.User = server.User.Username()
			cfg.Passwd, _ = server.User.Password()
		}
		cfg.Net, cfg.Addr = "tcp", server.Host
		connector, err := mysql.NewConnector(cfg)
		if err != nil {
			t.Fatalf("%s: %v", envTestMySQLURL, err)
		}
		createTestDB(t, sql.OpenDB(connector), "CREATE DATABASE `"+name+"`", "DROP DATABASE IF EXISTS `"+name+"`")
	default:
		t.Fatalf("unsupported database dialect %q", dialect)
	}
	env := envTestPostgresURL
	if dialect == dialectMySQL {
		env = envTestMySQLURL
	}
	dsn, err := buildIsolatedTestDSN(testServerURL(t, env), name)
	if err != nil {
		t.Fatalf("%s: %v", env, err)
	}
	return dsn
}

func buildIsolatedTestDSN(server *url.URL, dbName string) (string, error) {
	u := *server
	q := u.Query()
	for k := range q {
		lower := strings.ToLower(k)
		if lower == "database" || lower == "dbname" || lower == "host" || lower == "port" {
			return "", fmt.Errorf("test server URL must not override %q query parameter", k)
		}
	}
	u.Path = "/" + dbName
	u.RawQuery = q.Encode()
	dsn := u.String()
	parsed, err := datasource.ParseDSN(dsn)
	if err != nil {
		return "", fmt.Errorf("parse isolated DSN: %w", err)
	}
	if db, _ := parsed["database"].(string); db != dbName {
		return "", fmt.Errorf("isolated DSN resolved database %q, want %q", db, dbName)
	}
	return dsn, nil
}

func testServerURL(t *testing.T, env string) *url.URL {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv(env))
	if raw == "" {
		t.Fatalf("%s is not set", env)
	}
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil {
		t.Fatalf("%s: %v", env, err)
	}
	return u
}

// createTestDB runs createSQL on the server now and dropSQL when the test
// ends, after the application's own connections were dropped.
func createTestDB(t *testing.T, admin *sql.DB, createSQL, dropSQL string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := admin.ExecContext(ctx, createSQL); err != nil {
		_ = admin.Close()
		t.Fatalf("%s: %v", createSQL, err)
	}
	t.Cleanup(func() {
		defer func() { _ = admin.Close() }()
		datasource.Drop("default")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for wait := 50 * time.Millisecond; ; wait = min(2*wait, time.Second) {
			_, err := admin.ExecContext(ctx, dropSQL)
			if err == nil {
				return
			}
			select {
			case <-ctx.Done():
				t.Errorf("%s: %v", dropSQL, err)
				return
			case <-time.After(wait):
			}
		}
	})
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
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
