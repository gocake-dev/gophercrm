package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// LeadsController serves /api/v1/leads via GoCake's *scaffold.Scaffold[model.Lead]
// with declarative RBAC middleware on Convert.
type LeadsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Lead]
	tables *model.Tables
}

// NewLeadsController constructs the RBAC-protected headless JSON Leads controller.
func NewLeadsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *LeadsController {
	s := scaffold.NewAPI(t.Leads.Table)
	s.Paginate.Order = []paging.Order{{Field: "Leads.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "status"},
		{Field: "source"},
		{Field: "company", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "leads", "owner_id")
	strictFields(s)
	c := &LeadsController{Scaffold: s, tables: t}
	c.Middleware(authorization.RequireAction(policy, "leads.convert"), controller.MiddlewareOnly("convert"))
	return c
}

// Convert handles POST /api/v1/leads/{id}/convert (RBAC enforced by RequireAction).
func (c *LeadsController) Convert(ctx context.Context, id int) error {
	out, err := c.tables.ConvertLead(ctx, id, authorization.RequestOwnerInt(c.Request()))
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, out)
}
