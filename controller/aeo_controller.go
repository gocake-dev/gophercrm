package controller

import (
	"context"
	"encoding/json"
	"net/http"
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

// Answers handles GET /api/v1/aeo/prompts/{id}/answers.
func (c *AEOPromptsController) Answers(ctx context.Context, id int) error {
	rows, err := c.tables.AEO.Answers.Find().
		Where(map[string]any{"AEOAnswers.prompt_id": id}).
		OrderBy(map[string]string{"AEOAnswers.id": "DESC"}).
		All(ctx)
	if err != nil {
		return err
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
	c.Middleware(authorization.RequireAction(policy, "aeo.view"), controller.MiddlewareOnly("dashboard", "export"))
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

// Export handles GET /api/v1/aeo/export (pure JSON export of answers + dashboard).
func (c *AEOController) Export(ctx context.Context) error {
	dash, err := c.tables.BuildAEODashboard(ctx)
	if err != nil {
		return err
	}
	answers, err := c.tables.AEO.Answers.Find().OrderBy(map[string]string{"AEOAnswers.id": "DESC"}).All(ctx)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"summary": dash, "answers": answers})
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
	p, err := c.tables.AEO.Profiles.Find().First(ctx)
	if err != nil {
		return err
	}
	if p == nil {
		p = &model.AEOProfile{}
	}
	p.BrandName = strings.TrimSpace(in.BrandName)
	p.Description = strings.TrimSpace(in.Description)
	aliasesRaw, _ := json.Marshal(in.Aliases)
	domainsRaw, _ := json.Marshal(in.Domains)
	compsRaw, _ := json.Marshal(in.Competitors)
	p.AliasesJSON = string(aliasesRaw)
	p.DomainsJSON = string(domainsRaw)
	p.CompetitorsJSON = string(compsRaw)
	if strings.TrimSpace(in.GenerationEngine) != "" {
		p.GenerationEngine = strings.ToLower(strings.TrimSpace(in.GenerationEngine))
	} else if p.GenerationEngine == "" {
		p.GenerationEngine = "anthropic"
	}
	if err := c.tables.AEO.Profiles.SaveOrFail(ctx, p); err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"profile": p})
}

type aeoProviderPayload struct {
	APIKey          string `json:"api_key"`
	ModelOverride   string `json:"model_override"`
	BaseURLOverride string `json:"base_url_override"`
}

// Providers handles GET /api/v1/aeo/providers.
func (c *AEOController) Providers(ctx context.Context) error {
	rows, err := c.tables.AEO.Providers.Find().OrderBy(map[string]string{"AEOProviders.engine": "ASC"}).All(ctx)
	if err != nil {
		return err
	}
	byEngine := map[string]model.AEOProvider{}
	for _, r := range rows {
		byEngine[r.Engine] = r
	}
	out := make([]model.AEOProvider, 0, len(model.SupportedAEOEngines))
	for _, eng := range model.SupportedAEOEngines {
		if r, ok := byEngine[eng]; ok {
			out = append(out, r)
		} else {
			out = append(out, model.AEOProvider{Engine: eng, IsConfigured: false})
		}
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"providers": out})
}

// UpsertProvider handles PUT /api/v1/aeo/providers/{engine}.
func (c *AEOController) UpsertProvider(ctx context.Context, engine string) error {
	in, err := cakehttp.BindJSON[aeoProviderPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	prov, err := c.tables.UpsertAEOProvider(ctx, engine, in.APIKey, in.ModelOverride, in.BaseURLOverride)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"provider": prov})
}

// Run handles POST /api/v1/aeo/runs.
func (c *AEOController) Run(ctx context.Context) error {
	var uid *int
	if u, ok := authentication.IdentityEntity[model.User](c.Request()); ok {
		uid = &u.ID
	}
	run, err := c.tables.RunAEOVisibility(ctx, uid)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusCreated, map[string]any{"run": run})
}
