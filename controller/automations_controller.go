package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// AutomationsController serves /api/v1/automations via scaffold.NewAPI plus
// dry-run/live execution and run history inspection.
type AutomationsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.AutomationRule]
	tables *model.Tables
}

// NewAutomationsController constructs AutomationsController.
func NewAutomationsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *AutomationsController {
	s := scaffold.NewAPI(t.Automations.Table)
	s.Paginate.Order = []paging.Order{{Field: "AutomationRules.id", Direction: paging.Desc}}
	authorization.BindScaffold(s, policy, "automations", "owner_id")
	strictFields(s)
	c := &AutomationsController{Scaffold: s, tables: t}
	c.Middleware(authorization.RequireAction(policy, "automations.edit"), controller.MiddlewareOnly("execute"))
	c.Middleware(authorization.RequireAction(policy, "automations.view"), controller.MiddlewareOnly("runs"))
	return c
}

type runAutomationPayload struct {
	EntityType string `json:"entity_type"`
	EntityID   int    `json:"entity_id"`
	DryRun     bool   `json:"dry_run"`
}

// Execute handles POST /api/v1/automations/{id}/run.
func (c *AutomationsController) Execute(ctx context.Context, id int) error {
	in, err := cakehttp.BindJSON[runAutomationPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	rule, err := c.LoadAuthorized(ctx, c, "edit", id)
	if err != nil {
		return err
	}
	run, err := c.tables.ExecuteAutomationRule(ctx, rule.ID, in.EntityType, in.EntityID, in.DryRun)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"run": run})
}

// Runs handles GET /api/v1/automations/{id}/runs.
func (c *AutomationsController) Runs(ctx context.Context, id int) error {
	rule, err := c.LoadAuthorized(ctx, c, "view", id)
	if err != nil {
		return err
	}
	window, err := listWindowOf(c.Request())
	if err != nil {
		return err
	}
	rows, page, err := listPage(ctx, c.tables.Automations.Runs.Find().
		Where(map[string]any{"AutomationRuns.rule_id": rule.ID}).
		OrderBy(map[string]string{"AutomationRuns.id": "DESC"}), window)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"rule_id": rule.ID, "runs": rows, "pagination": page})
}
