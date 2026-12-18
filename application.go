// Package app wires GopherCRM 2.0's pure headless JSON API backend on GoCake.
// Zero HTML templates, zero webroot, zero custom error-renderer workarounds:
// uses GoCake's native headless middleware, JWT + refresh-token authentication,
// RBAC RolePermissionPolicy, and scaffold.NewAPI primitives directly.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/cakeerror"
	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/cakehttp/client"
	"github.com/gocake-dev/gocake/command"
	"github.com/gocake-dev/gocake/console"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/database"
	"github.com/gocake-dev/gocake/datasource"
	"github.com/gocake-dev/gocake/jobs"
	"github.com/gocake-dev/gocake/mailer"
	"github.com/gocake-dev/gocake/routing"
	"github.com/gocake-dev/gocake/utility"

	"gophercrm-v2/config"
	appcontroller "gophercrm-v2/controller"
	appmigrations "gophercrm-v2/migrations"
	"gophercrm-v2/model"

	// Register SQLite, MySQL, and PostgreSQL database drivers.
	_ "github.com/gocake-dev/gocake/database"
)

// Application is GopherCRM 2.0's headless JSON API application.
type Application struct {
	routes         *routing.RouteCollection
	controllers    *controller.Factory
	tables         *model.Tables
	auth           *model.AuthService
	allowedOrigins []string
	debug          bool
}

// New constructs the headless GopherCRM 2.0 application.
func New() *Application {
	routes := routing.NewRouteCollection()
	config.Routes(routing.NewRouteBuilder(routes, "/", nil))

	debug := os.Getenv("DEBUG") == "true"
	origins := parseAllowedOrigins(os.Getenv("CORS_ALLOWED_ORIGINS"))

	tables := model.NewTables()
	auth := model.NewAuthService(tables, os.Getenv("JWT_SECRET"))
	policy := auth.Policy()

	controllers := controller.NewFactory().
		Register("Health", func() controller.Controller {
			return appcontroller.NewHealthController()
		}).
		Register("Auth", func() controller.Controller {
			return appcontroller.NewAuthController(auth)
		}).
		Register("Leads", func() controller.Controller {
			return appcontroller.NewLeadsController(tables, policy)
		}).
		Register("Customers", func() controller.Controller {
			return appcontroller.NewCustomersController(tables, policy)
		}).
		Register("Companies", func() controller.Controller {
			return appcontroller.NewCompaniesController(tables, policy)
		}).
		Register("Deals", func() controller.Controller {
			return appcontroller.NewDealsController(tables, policy)
		}).
		Register("Products", func() controller.Controller {
			return appcontroller.NewProductsController(tables, policy)
		}).
		Register("Quotes", func() controller.Controller {
			return appcontroller.NewQuotesController(tables, policy)
		}).
		Register("PublicQuotes", func() controller.Controller {
			return appcontroller.NewPublicQuotesController(tables)
		}).
		Register("Tickets", func() controller.Controller {
			return appcontroller.NewTicketsController(tables, policy)
		}).
		Register("Tasks", func() controller.Controller {
			return appcontroller.NewTasksController(tables, policy)
		}).
		Register("Labels", func() controller.Controller {
			return appcontroller.NewLabelsController(tables, policy)
		}).
		Register("Users", func() controller.Controller {
			return appcontroller.NewUsersController(tables, auth)
		}).
		Register("Roles", func() controller.Controller {
			return appcontroller.NewRolesController(tables, policy)
		}).
		Register("APIKeys", func() controller.Controller {
			return appcontroller.NewAPIKeysController(auth)
		}).
		Register("Webhooks", func() controller.Controller {
			return appcontroller.NewWebhooksController(tables, policy)
		}).
		Register("Settings", func() controller.Controller {
			return appcontroller.NewSettingsController(tables, policy)
		}).
		Register("Notifications", func() controller.Controller {
			return appcontroller.NewNotificationsController(tables, policy)
		}).
		Register("Dashboard", func() controller.Controller {
			return appcontroller.NewDashboardController(tables, policy)
		}).
		Register("Forms", func() controller.Controller {
			return appcontroller.NewFormsController(tables, policy)
		}).
		Register("PublicForms", func() controller.Controller {
			return appcontroller.NewPublicFormsController(tables)
		}).
		Register("Automations", func() controller.Controller {
			return appcontroller.NewAutomationsController(tables, policy)
		}).
		Register("AEO", func() controller.Controller {
			return appcontroller.NewAEOController(tables, policy)
		}).
		Register("AEOPrompts", func() controller.Controller {
			return appcontroller.NewAEOPromptsController(tables, policy)
		})

	return &Application{
		routes:         routes,
		controllers:    controllers,
		tables:         tables,
		auth:           auth,
		allowedOrigins: origins,
		debug:          debug,
	}
}

// Tables returns the wired ORM table registry.
func (a *Application) Tables() *model.Tables {
	return a.tables
}

// Auth returns the wired AuthService.
func (a *Application) Auth() *model.AuthService {
	return a.auth
}

// RouteCollection returns the application's route collection for `cake routes` and `cake inspect`.
func (a *Application) RouteCollection() *routing.RouteCollection {
	return a.routes
}

// ControllerFactory returns the controller factory for `cake inspect`.
func (a *Application) ControllerFactory() *controller.Factory {
	return a.controllers
}

// Bootstrap configures the local dev salt and database connection (defaulting to tmp/dev.sqlite).
func (a *Application) Bootstrap(_ context.Context) error {
	salt, err := utility.LoadOrCreateDevSalt("tmp/security-salt")
	if err != nil {
		return fmt.Errorf("security salt: %w", err)
	}
	utility.SetSalt(salt)

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		tmpDir, err := filepath.Abs("tmp")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(tmpDir, 0o750); err != nil {
			return err
		}
		dsn = "sqlite:///" + filepath.Join(tmpDir, "dev.sqlite")
	}
	cfg, err := datasource.ParseDSN(dsn)
	if err != nil {
		return fmt.Errorf("DATABASE_URL: %w", err)
	}
	if a.tables.Outbound, err = outboundFromEnv(); err != nil {
		return err
	}
	return datasource.SetConfig("default", cfg)
}

// Console registers GoCake's default CLI commands (migrations, routes,
// inspect, server, deploy) and, once the database is configured, the
// background job commands (jobs work, jobs status, jobs retry-dead).
func (a *Application) Console(commands *console.CommandCollection) *console.CommandCollection {
	commands = command.AddDefaultCommands(commands, a, a.routes, appmigrations.Source())
	conn, err := a.tables.Users.Connection()
	if err != nil {
		return commands
	}
	sched, err := a.scheduler(conn)
	if err != nil {
		return commands
	}
	return command.AddJobsCommands(commands, conn, a.tables.JobRegistry(), sched)
}

// RunBackground runs the job worker and the daily scheduler beside the HTTP
// server of `cake server` (command.BackgroundRunner). BACKGROUND_JOBS=off
// leaves them to a separate `cake jobs work` process.
func (a *Application) RunBackground(ctx context.Context) error {
	if strings.EqualFold(os.Getenv("BACKGROUND_JOBS"), "off") {
		return nil
	}
	conn, err := a.tables.Users.Connection()
	if err != nil {
		return err
	}
	sched, err := a.scheduler(conn)
	if err != nil {
		return err
	}
	return jobs.RunEmbedded(ctx, conn, a.tables.JobRegistry(), sched, jobs.WithPollInterval(time.Second))
}

// scheduler returns the cron scheduler: the daily automation rules.
func (a *Application) scheduler(conn *database.Connection) (*jobs.Scheduler, error) {
	sched := jobs.NewScheduler(conn, jobs.NewQueue(conn))
	err := sched.Schedule("automations-daily", "@daily", model.JobAutomationDaily, struct{}{})
	return sched, err
}

// outboundFromEnv reads how the application reaches the outside world:
// OUTBOUND_ALLOWED_CIDRS and OUTBOUND_ALLOWED_PORTS widen the SSRF guard of
// webhook deliveries (which by default refuses private addresses and ports
// other than 80 and 443), MAIL_URL names the mail transport (a DSN such as
// smtp://user:pass@host:587; emails are only logged without it), MAIL_FROM
// the sender, and PUBLIC_BASE_URL the origin of the UI used in email links.
func outboundFromEnv() (model.Outbound, error) {
	out := model.Outbound{
		Egress:        client.DefaultEgressPolicy(),
		Mail:          mailer.NewDebugTransport(),
		MailFrom:      envOr("MAIL_FROM", "noreply@gophercrm.local"),
		PublicBaseURL: envOr("PUBLIC_BASE_URL", "http://localhost:5173"),
	}
	for _, raw := range splitList(os.Getenv("OUTBOUND_ALLOWED_CIDRS")) {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return out, fmt.Errorf("OUTBOUND_ALLOWED_CIDRS: %w", err)
		}
		out.Egress.AllowedCIDRs = append(out.Egress.AllowedCIDRs, prefix)
	}
	for _, raw := range splitList(os.Getenv("OUTBOUND_ALLOWED_PORTS")) {
		port, err := strconv.Atoi(raw)
		if err != nil {
			return out, fmt.Errorf("OUTBOUND_ALLOWED_PORTS: %w", err)
		}
		out.Egress.AllowedPorts = append(out.Egress.AllowedPorts, port)
	}
	if dsn := os.Getenv("MAIL_URL"); dsn != "" {
		// A store of the application's own: Bootstrap may run again.
		store := mailer.NewTransportFactoryStore()
		if err := store.SetConfig("default", dsn); err != nil {
			return out, fmt.Errorf("MAIL_URL: %w", err)
		}
		transport, err := store.Get("default")
		if err != nil {
			return out, fmt.Errorf("MAIL_URL: %w", err)
		}
		out.Mail = transport
	}
	return out, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// splitList splits a comma-separated value, dropping empty items.
func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// Middleware configures GopherCRM 2.0's native headless JSON API stack including
// Bearer JWT authentication (with live user + token_version verification).
func (a *Application) Middleware(queue *cakehttp.MiddlewareQueue) *cakehttp.MiddlewareQueue {
	return queue.Add(
		cakehttp.NewRequestIDMiddleware(cakehttp.RequestIDConfig{TrustIncoming: true}),
		cakehttp.NewCORSMiddleware(cakehttp.CORSConfig{
			AllowedOrigins:   a.allowedOrigins,
			AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
			ExposedHeaders:   []string{"X-Request-ID"},
			AllowCredentials: true,
		}),
		cakehttp.NewSecurityHeadersMiddleware().
			NoSniff().
			SetXFrameOptions(cakehttp.FrameDeny, "").
			SetReferrerPolicy(cakehttp.ReferrerNoReferrer),
		cakehttp.NewHealthMiddleware(cakehttp.HealthConfig{}),
		cakeerror.NewMiddleware(cakeerror.Config{
			Debug:      a.debug,
			RenderJSON: true,
		}),
		routing.NewRoutingMiddleware(a.routes),
		cakehttp.NewBodyParserMiddleware(cakehttp.BodyParserConfig{}),
		authentication.NewMiddleware(a.auth.ServiceProvider()),
	)
}

// Handle dispatches a routed API request to its controller and maps domain
// errors centrally into HTTP status errors for cakeerror's JSON renderer.
func (a *Application) Handle(req *cakehttp.ServerRequest) (*cakehttp.Response, error) {
	resp, err := a.controllers.Handle(req)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return resp, nil
}

func mapDomainError(err error) error {
	switch {
	case errors.Is(err, model.ErrInvalidLeadID), errors.Is(err, model.ErrLeadMissingEmail), errors.Is(err, model.ErrWeakPassword),
		errors.Is(err, model.ErrInvalidQuoteLine), errors.Is(err, model.ErrInvalidQuoteTransition),
		errors.Is(err, model.ErrInvalidAutomationEntity),
		errors.Is(err, model.ErrUnsupportedAEOEngine), errors.Is(err, model.ErrMissingAEOProfile), errors.Is(err, model.ErrNoActiveAEOPrompts),
		errors.Is(err, model.ErrNoAEOProviders):
		return cakehttp.NewBadRequestError(err.Error())
	case errors.Is(err, authentication.ErrInvalidCredentials), errors.Is(err, authentication.ErrInvalidRefreshToken):
		return cakehttp.NewHTTPError(http.StatusUnauthorized, err.Error())
	case errors.Is(err, model.ErrForbidden):
		return cakehttp.NewForbiddenError(err.Error())
	case errors.Is(err, model.ErrLeadAlreadyConverted), errors.Is(err, model.ErrCustomerEmailConflict),
		errors.Is(err, model.ErrCustomerConflict), errors.Is(err, model.ErrEmailAlreadyRegistered),
		errors.Is(err, model.ErrQuoteNotDraft), errors.Is(err, model.ErrLastActiveAdmin),
		errors.Is(err, model.ErrAEORunInProgress), errors.Is(err, model.ErrAEORunNotQueued):
		return cakehttp.NewHTTPError(http.StatusConflict, err.Error())
	default:
		return err
	}
}

func parseAllowedOrigins(raw string) []string {
	if origins := splitList(raw); len(origins) > 0 {
		return origins
	}
	return []string{"http://localhost:3000", "http://localhost:5173", "http://127.0.0.1:3000", "http://127.0.0.1:5173"}
}
