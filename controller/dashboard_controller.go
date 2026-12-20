package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// DashboardController serves GET /api/v1/dashboard with RBAC-scoped CRM KPIs.
type DashboardController struct {
	authentication.RequireAuthController
	tables *model.Tables
}

// NewDashboardController constructs DashboardController.
func NewDashboardController(t *model.Tables, policy *authorization.RolePermissionPolicy) *DashboardController {
	c := &DashboardController{tables: t}
	c.Middleware(authorization.RequireAction(policy, "dashboard.view"))
	return c
}

// Index handles GET /api/v1/dashboard.
func (c *DashboardController) Index(ctx context.Context) error {
	summary, err := c.tables.BuildDashboardSummary(ctx, authorization.RequestOwnerInt(c.Request()))
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, summary)
}
