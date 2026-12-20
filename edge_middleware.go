package app

import (
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/routing"
)

// trustedProxyMiddleware tells each request which reverse proxies
// (TRUSTED_PROXIES) may speak for the client through X-Forwarded-For and
// X-Forwarded-Proto. A request from any other address keeps its connection's
// address, so a client cannot spoof its way around the rate limits. With no
// proxies configured nobody is trusted, whatever the server was told
// (TRUST_PROXY): a forwarded address is then just a header the client wrote.
func trustedProxyMiddleware(proxies []string) cakehttp.Middleware {
	return cakehttp.MiddlewareFunc(func(req *cakehttp.ServerRequest, next cakehttp.Handler) (*cakehttp.Response, error) {
		return next.Handle(req.WithTrustedProxies(proxies))
	})
}

// apiPrefix is where the API lives; the UI never answers under it.
const apiPrefix = "/api/"

// Rate-limited endpoints, named by the controller and action of the route
// that matched: never by the raw path, which a client can spell in many ways
// (a trailing slash, percent-encoded letters) that all reach the same
// action. Login, register, refresh and logout each have their own budget per
// client address; the public endpoints share one.
var authLimiters = map[string]string{
	"login":    "auth-login",
	"register": "auth-register",
	"refresh":  "auth-refresh",
	"logout":   "auth-logout",
}

// publicControllers are the controllers of the unauthenticated endpoints.
var publicControllers = map[string]bool{
	"PublicForms":  true,
	"PublicQuotes": true,
}

// rateLimiterFor names the limiter of req, "" for an endpoint without one.
// It reads the parameters the routing middleware set, so it must run after
// routing.
func rateLimiterFor(req *cakehttp.ServerRequest) string {
	params, ok := routing.RequestParams(req)
	if !ok {
		return ""
	}
	if params.Controller == "Auth" {
		return authLimiters[params.Action]
	}
	if publicControllers[params.Controller] {
		return "public"
	}
	return ""
}

// newRateLimitMiddleware limits the unauthenticated endpoints per client
// address (the address behind the trusted proxies) and minute, answering
// 429 with Retry-After beyond that. Counters live in this process. It goes
// after the routing middleware (see rateLimiterFor) and before the body is
// parsed or the request authenticated.
func newRateLimitMiddleware(authLimit, publicLimit int) (cakehttp.Middleware, error) {
	limiters := map[string]cakehttp.RateLimiterOptions{
		"public": {Limit: publicLimit, Window: time.Minute},
	}
	for _, name := range authLimiters {
		limiters[name] = cakehttp.RateLimiterOptions{Limit: authLimit, Window: time.Minute}
	}
	return cakehttp.NewRateLimitMiddleware(cakehttp.RateLimitConfig{
		Window:          time.Minute,
		Identifier:      []string{cakehttp.RateLimitByIP},
		IPHeader:        []string{cakehttp.ClientIPAddr},
		Limiters:        limiters,
		LimiterResolver: rateLimiterFor,
		SkipCheck:       func(req *cakehttp.ServerRequest) bool { return rateLimiterFor(req) == "" },
	})
}

// spaMiddleware serves the built UI (UI_DIST_DIR) from the same origin as
// the API, so one binary or container is the whole application. GET and HEAD
// requests outside /api/ get the file they name, or index.html when there is
// none (the UI routes in the browser); a missing file with an extension is a
// 404 rather than HTML. Everything else goes on to the API, and so do the
// health endpoints however the path spells them.
type spaMiddleware struct {
	root *os.Root
}

func newSPAMiddleware(dir string) (*spaMiddleware, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &spaMiddleware{root: root}, nil
}

// Process implements cakehttp.Middleware.
func (m *spaMiddleware) Process(req *cakehttp.ServerRequest, next cakehttp.Handler) (*cakehttp.Response, error) {
	if !req.IsMethod(http.MethodGet, http.MethodHead) {
		return next.Handle(req)
	}
	// Classify the decoded path, as the router does: "/%61pi/v1/leads" is
	// an API request and "/%68ealthz" a health check, never a UI page. A
	// path that does not decode is nobody's page either.
	decoded, err := url.PathUnescape(req.Path())
	if err != nil {
		return next.Handle(req)
	}
	p := path.Clean("/" + decoded)
	if p == "/api" || strings.HasPrefix(p, apiPrefix) ||
		p == cakehttp.DefaultHealthLivePath || p == cakehttp.DefaultHealthReadyPath {
		return next.Handle(req)
	}
	name := strings.TrimPrefix(p, "/")
	if name == "" {
		name = "index.html"
	}
	// os.Root keeps the lookup inside the UI folder whatever the path says.
	body, err := m.readFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		if path.Ext(name) != "" {
			return nil, cakehttp.NewNotFoundError("Not Found")
		}
		name = "index.html"
		body, err = m.readFile(name)
	}
	if err != nil {
		return nil, err
	}
	contentType := mime.TypeByExtension(path.Ext(name))
	if contentType == "" {
		contentType = http.DetectContentType(body)
	}
	resp := cakehttp.NewResponse().SetStatus(http.StatusOK).SetBody(string(body))
	resp.Header().Set("Content-Type", contentType)
	if strings.HasPrefix(name, "assets/") {
		// Vite gives the files in assets/ content-hashed names.
		resp.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		resp.Header().Set("Cache-Control", "no-cache")
	}
	return resp, nil
}

// readFile returns the regular file name inside the UI folder, and
// fs.ErrNotExist for a folder or anything that cannot be a file there.
func (m *spaMiddleware) readFile(name string) ([]byte, error) {
	info, err := m.root.Stat(name)
	if err != nil {
		return nil, fs.ErrNotExist
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	return m.root.ReadFile(name)
}
