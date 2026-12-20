package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// DealsController serves /api/v1/deals via GoCake's scaffold.NewAPI plus
// pipeline board aggregation (GET /api/v1/deals/pipeline) and stage history
// (GET /api/v1/deals/{id}/history) reusing scaffold ScopedFind & LoadAuthorized.
type DealsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Deal]
	tables *model.Tables
}

// NewDealsController constructs the RBAC-protected headless JSON Deals controller.
func NewDealsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *DealsController {
	s := scaffold.NewAPI(t.Deals.Table)
	s.Paginate.Order = []paging.Order{{Field: "Deals.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "stage"},
		{Field: "currency"},
		{Field: "company_id"},
		{Field: "customer_id"},
		{Field: "title", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "deals", "owner_id")
	strictFields(s)
	return &DealsController{Scaffold: s, tables: t}
}

// Pipeline handles GET /api/v1/deals/pipeline returning RBAC-scoped deals grouped
// across the 5 stages with totals per currency.
func (c *DealsController) Pipeline(ctx context.Context) error {
	q, err := c.ScopedFind(ctx, c)
	if err != nil {
		return err
	}
	if cid := c.Request().Query().Get("company_id"); cid != "" {
		q = q.Where(map[string]any{"Deals.company_id": cid})
	}
	stages, err := model.PipelineSummary(ctx, q)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"stages": stages})
}

// History handles GET /api/v1/deals/{id}/history returning the ordered stage
// history for a deal the caller is authorized to view.
func (c *DealsController) History(ctx context.Context, id int) error {
	deal, err := c.LoadAuthorized(ctx, c, "view", id)
	if err != nil {
		return err
	}
	window, err := listWindowOf(c.Request())
	if err != nil {
		return err
	}
	rows, page, err := listPage(ctx, c.tables.Deals.History.Find().
		Where(map[string]any{"DealStageHistory.deal_id": deal.ID}).
		OrderBy(map[string]string{"DealStageHistory.id": "ASC"}), window)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{
		"deal_id":    deal.ID,
		"history":    rows,
		"pagination": page,
	})
}
