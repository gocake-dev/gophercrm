package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/utility"
)

// MinSecretBytes is the shortest SECURITY_SALT and JWT_SECRET a production
// (non-debug) process starts with; `cake deploy check` asks the same of
// SECURITY_SALT.
const MinSecretBytes = 32

// Default requests per minute and client address on the rate-limited
// endpoints: each of login, register and refresh, and the public
// (unauthenticated) quote and form endpoints together.
const (
	DefaultAuthRateLimit   = 20
	DefaultPublicRateLimit = 120
)

// settings is the environment-driven configuration read once by New.
type settings struct {
	debug             bool
	allowedOrigins    []string
	trustedProxies    []string
	authRateLimit     int
	publicRateLimit   int
	uiDistDir         string
	allowRegistration bool
	registrationRole  string
}

// loadSettings reads the environment. It returns every problem at once, and
// settings that are safe to construct the application with even then;
// Bootstrap refuses to start on the error.
func loadSettings() (settings, error) {
	s := settings{
		debug:             isDebug(),
		allowedOrigins:    parseAllowedOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
		authRateLimit:     DefaultAuthRateLimit,
		publicRateLimit:   DefaultPublicRateLimit,
		allowRegistration: strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_PUBLIC_REGISTRATION")), "true"),
		registrationRole:  os.Getenv("PUBLIC_REGISTRATION_ROLE"),
	}
	var errs []error

	if raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); raw != "" {
		if _, err := cakehttp.ParseTrustedProxies(raw); err != nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %w", err))
		} else {
			s.trustedProxies = splitList(raw)
		}
	}
	// TRUST_PROXY=true (read by `cake server`) trusts X-Forwarded-For from
	// any client. Production must say which proxies it means.
	if raw := strings.TrimSpace(os.Getenv("TRUST_PROXY")); raw != "" {
		trust, err := strconv.ParseBool(raw)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("TRUST_PROXY: must be true or false, not %q", raw))
		case trust && !s.debug && strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")) == "":
			errs = append(errs, errors.New("TRUST_PROXY=true needs TRUSTED_PROXIES (the addresses or CIDR ranges of your reverse proxies) unless DEBUG=true: without it any client could forge X-Forwarded-For"))
		}
	}
	for _, limit := range []struct {
		name string
		dst  *int
	}{
		{"RATE_LIMIT_AUTH", &s.authRateLimit},
		{"RATE_LIMIT_PUBLIC", &s.publicRateLimit},
	} {
		raw := strings.TrimSpace(os.Getenv(limit.name))
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("%s: must be a positive number of requests per minute, not %q", limit.name, raw))
			continue
		}
		*limit.dst = n
	}

	if dir := strings.TrimSpace(os.Getenv("UI_DIST_DIR")); dir != "" {
		if !hasIndexHTML(dir) {
			errs = append(errs, fmt.Errorf("UI_DIST_DIR: no index.html in %q", dir))
		} else {
			s.uiDistDir = dir
		}
	} else if dir := filepath.Join("ui", "dist"); hasIndexHTML(dir) {
		s.uiDistDir = dir
	}
	return s, errors.Join(errs...)
}

// isDebug reports whether DEBUG is "true": the only value that turns on
// development mode (verbose errors, generated dev salt). Anything else,
// unset included, is production and fails closed.
func isDebug() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("DEBUG")), "true")
}

func hasIndexHTML(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "index.html"))
	return err == nil && info.Mode().IsRegular()
}

// envFirst returns the first non-blank value among keys: the canonical
// GoCake name first, then the names GopherCRM used before.
func envFirst(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

// loadSecrets installs the security salt. In debug mode a missing
// SECURITY_SALT is generated and kept in tmp/security-salt. Otherwise the
// process refuses to start unless SECURITY_SALT and JWT_SECRET are each at
// least MinSecretBytes long: production never runs on a generated, shared or
// guessable secret.
func loadSecrets(debug bool) error {
	if debug {
		salt, err := utility.LoadOrCreateDevSalt("tmp/security-salt")
		if err != nil {
			return fmt.Errorf("security salt: %w", err)
		}
		utility.SetSalt(salt)
		return nil
	}
	salt := strings.TrimSpace(os.Getenv("SECURITY_SALT"))
	var errs []error
	if err := checkSecret("SECURITY_SALT", salt); err != nil {
		errs = append(errs, err)
	}
	if err := checkSecret("JWT_SECRET", strings.TrimSpace(os.Getenv("JWT_SECRET"))); err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	utility.SetSalt(salt)
	return nil
}

func checkSecret(name, value string) error {
	const hint = "generate one with `openssl rand -hex 32`, or set DEBUG=true for local development"
	if value == "" {
		return fmt.Errorf("%s is not set: it is required unless DEBUG=true (%s)", name, hint)
	}
	if len(value) < MinSecretBytes {
		return fmt.Errorf("%s is too short (%d bytes; minimum %d) (%s)", name, len(value), MinSecretBytes, hint)
	}
	return nil
}

// embeddedWorkerEnabled reports whether `cake server` runs the job worker
// and scheduler in its own process: EMBEDDED_WORKER (false, 0, no or off
// disables), else the older BACKGROUND_JOBS=off. On by default.
func embeddedWorkerEnabled() bool {
	switch strings.ToLower(envFirst("EMBEDDED_WORKER", "BACKGROUND_JOBS")) {
	case "false", "0", "no", "off", "f":
		return false
	default:
		return true
	}
}
