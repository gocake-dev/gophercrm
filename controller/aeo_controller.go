package controller

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"gophercrm-v2/model"
)

// AEOPromptsController serves /api/v1/aeo/prompts via GoCake's scaffold.NewAPI
// plus per-prompt recorded answers (GET /api/v1/aeo/prompts/{id}/answers).
type AEOPromptsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.AEOPrompt]
	tables *model.Tables
}

// NewAEOPromptsController constructs AEOPromptsController.
func NewAEOPromptsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *AEOPromptsController {
	s := scaffold.NewAPI(t.AEO.Prompts)
	s.Paginate.Order = []paging.Order{{Field: "AEOPrompts.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "category"},
		{Field: "is_active"},
		{Field: "prompt_text", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "aeo_prompts", "")
	c := &AEOPromptsController{Scaffold: s, tables: t}
	c.Middleware(authorization.RequireAction(policy, "aeo.view"), controller.MiddlewareOnly("answers"))
	return c
}

// Answers handles GET /api/v1/aeo/prompts/{id}/answers: the prompt's newest
// recorded answers, optionally of one run (?run_id=) and bounded by ?limit=.
func (c *AEOPromptsController) Answers(ctx context.Context, id int) error {
	rows, found, err := c.tables.AEOPromptAnswers(ctx, id, queryInt(c.Request(), "run_id"), queryInt(c.Request(), "limit"))
	if err != nil {
		return err
	}
	if !found {
		return cakehttp.NewNotFoundError("prompt not found")
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"prompt_id": id, "answers": rows})
}

// AEOController exposes GEO / Answer-Engine Visibility endpoints with
// declarative RBAC middleware per action.
type AEOController struct {
	authentication.RequireAuthController
	tables *model.Tables
}

// NewAEOController constructs AEOController.
func NewAEOController(t *model.Tables, policy *authorization.RolePermissionPolicy) *AEOController {
	c := &AEOController{tables: t}
	c.Middleware(authorization.RequireAction(policy, "aeo.view"), controller.MiddlewareOnly("dashboard", "export", "viewRun"))
	c.Middleware(authorization.RequireAction(policy, "aeo.manage"), controller.MiddlewareOnly("run"))
	c.Middleware(authorization.RequireAction(policy, "settings.index"), controller.MiddlewareOnly("providers"))
	c.Middleware(authorization.RequireAction(policy, "settings.edit"), controller.MiddlewareOnly("upsertProvider"))
	c.Middleware(cakehttp.MiddlewareFunc(func(req *cakehttp.ServerRequest, next cakehttp.Handler) (*cakehttp.Response, error) {
		perm := "aeo.manage"
		if req.Method() == http.MethodGet {
			perm = "aeo.view"
		}
		return authorization.RequireAction(policy, perm).Process(req, next)
	}), controller.MiddlewareOnly("profile"))
	return c
}

// Dashboard handles GET /api/v1/aeo/dashboard.
func (c *AEOController) Dashboard(ctx context.Context) error {
	dash, err := c.tables.BuildAEODashboard(ctx)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, dash)
}

// Export handles GET /api/v1/aeo/export: the dashboard summary plus one page
// of one run's answers. ?run_id= selects the run (the latest by default);
// ?after_id= and ?limit= page through its answers, next_after_id being the
// cursor of the following page (0 on the last one).
func (c *AEOController) Export(ctx context.Context) error {
	dash, err := c.tables.BuildAEODashboard(ctx)
	if err != nil {
		return err
	}
	runID := queryInt(c.Request(), "run_id")
	if runID == 0 && len(dash.RecentRuns) > 0 {
		runID = dash.RecentRuns[0].ID
	}
	limit := model.AEOPageLimit(queryInt(c.Request(), "limit"))
	answers, err := c.tables.AEORunAnswers(ctx, runID, queryInt(c.Request(), "after_id"), limit)
	if err != nil {
		return err
	}
	next := 0
	if len(answers) == limit {
		next = answers[len(answers)-1].ID
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"summary": dash, "run_id": runID, "answers": answers, "next_after_id": next})
}

type aeoProfilePayload struct {
	BrandName        string   `json:"brand_name"`
	Description      string   `json:"description"`
	Aliases          []string `json:"aliases"`
	Domains          []string `json:"domains"`
	Competitors      []string `json:"competitors"`
	GenerationEngine string   `json:"generation_engine"`
}

// Profile handles GET/PUT /api/v1/aeo/profile.
func (c *AEOController) Profile(ctx context.Context) error {
	if c.Request().Method() == http.MethodGet {
		p, err := c.tables.AEO.Profiles.Find().First(ctx)
		if err != nil {
			return err
		}
		return c.RespondJSON(http.StatusOK, map[string]any{"profile": p})
	}
	in, err := cakehttp.BindJSON[aeoProfilePayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	if strings.TrimSpace(in.BrandName) == "" {
		return cakehttp.NewBadRequestError("brand_name is required")
	}
	p, err := c.tables.SaveAEOProfile(ctx, model.AEOProfileInput{
		BrandName:        in.BrandName,
		Description:      in.Description,
		Aliases:          in.Aliases,
		Domains:          in.Domains,
		Competitors:      in.Competitors,
		GenerationEngine: in.GenerationEngine,
	})
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"profile": p})
}

// aeoProviderPayload is a partial update: an omitted override keeps the stored
// value, a blank api_key keeps the stored key, clear_api_key removes it.
type aeoProviderPayload struct {
	APIKey          string  `json:"api_key"`
	ClearAPIKey     bool    `json:"clear_api_key"`
	ModelOverride   *string `json:"model_override"`
	BaseURLOverride *string `json:"base_url_override"`
}

// Providers handles GET /api/v1/aeo/providers. API keys are never returned.
func (c *AEOController) Providers(ctx context.Context) error {
	statuses, err := c.tables.AEOProviderStatuses(ctx)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"providers": statuses})
}

// UpsertProvider handles PUT /api/v1/aeo/providers/{engine}.
func (c *AEOController) UpsertProvider(ctx context.Context, engine string) error {
	in, err := cakehttp.BindJSON[aeoProviderPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	prov, err := c.tables.UpsertAEOProvider(ctx, engine, model.AEOProviderInput{
		APIKey:          in.APIKey,
		ClearAPIKey:     in.ClearAPIKey,
		ModelOverride:   in.ModelOverride,
		BaseURLOverride: in.BaseURLOverride,
	})
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"provider": prov.Status()})
}

// Run handles POST /api/v1/aeo/runs: it records the run, then asks every
// active prompt on every configured answer engine and responds with the
// finished run.
func (c *AEOController) Run(ctx context.Context) error {
	var uid *int
	if u, ok := authentication.IdentityEntity[model.User](c.Request()); ok {
		uid = &u.ID
	}
	run, err := c.tables.QueueAEORun(ctx, uid)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusAccepted, map[string]any{"run": run})
}

// ViewRun handles GET /api/v1/aeo/runs/{id}: the run's status and progress.
func (c *AEOController) ViewRun(ctx context.Context, id int) error {
	run, err := c.tables.AEO.Runs.Get(ctx, id)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"run": run})
}

// queryInt reads a non-negative integer query parameter; anything else is 0.
func queryInt(req *cakehttp.ServerRequest, name string) int {
	n, err := strconv.Atoi(req.Query().Get(name))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
