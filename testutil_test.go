package app_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/console"
	"github.com/gocake-dev/gocake/console/consoletest"
	"github.com/gocake-dev/gocake/datasource"

	app "gophercrm-v2"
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
	t.Setenv("SECURITY_SALT", "gophercrm-v2-test-salt-at-least-32-chars-long")
	t.Setenv("JWT_SECRET", "gophercrm-v2-jwt-secret-at-least-32-chars-long")
	t.Cleanup(func() { datasource.Drop("default") })

	a := app.New()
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
	return a, cakehttp.NewServer(a, cakehttp.ServerConfig{}, slog.New(slog.DiscardHandler))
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

func registerUser(t *testing.T, h http.Handler, email, name, password string) authPayload {
	t.Helper()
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
