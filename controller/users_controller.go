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

	"gophercrm-v2/model"
)

// UsersController exposes admin user management, role/active transitions (with
// last-active-admin guard & audit log), and audit log listing.
type UsersController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.User]
	tables *model.Tables
	auth   *model.AuthService
}

// NewUsersController constructs UsersController with declarative RBAC middleware.
func NewUsersController(t *model.Tables, auth *model.AuthService) *UsersController {
	policy := auth.Policy()
	s := scaffold.NewAPI(t.Users.Table)
	s.Paginate.Order = []paging.Order{{Field: "Users.id", Direction: paging.Asc}}
	s.Filters = []scaffold.Filter{
		{Field: "role"},
		{Field: "is_active"},
		{Field: "email", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "users", "")
	c := &UsersController{Scaffold: s, tables: t, auth: auth}
	c.Middleware(authorization.RequireAction(policy, "users.edit"), controller.MiddlewareOnly("role", "active"))
	c.Middleware(authorization.RequireAction(policy, "audit.index"), controller.MiddlewareOnly("auditLogs"))
	return c
}

type updateRolePayload struct {
	Role string `json:"role"`
}

type updateActivePayload struct {
	IsActive bool `json:"is_active"`
}

// Role handles PATCH /api/v1/users/{id}/role.
func (c *UsersController) Role(ctx context.Context, id int) error {
	actor, _ := authentication.IdentityEntity[model.User](c.Request())
	in, err := cakehttp.BindJSON[updateRolePayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	u, err := c.auth.AdminUpdateUserRole(ctx, actor.ID, id, in.Role)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"user": u})
}

// Active handles PATCH /api/v1/users/{id}/active.
func (c *UsersController) Active(ctx context.Context, id int) error {
	actor, _ := authentication.IdentityEntity[model.User](c.Request())
	in, err := cakehttp.BindJSON[updateActivePayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	u, err := c.auth.AdminSetUserActive(ctx, actor.ID, id, in.IsActive)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"user": u})
}

// AuditLogs handles GET /api/v1/audit-logs.
func (c *UsersController) AuditLogs(ctx context.Context) error {
	q := c.tables.AuditLogs.Find().OrderBy(map[string]string{"AuditLogs.id": "DESC"})
	if cat := c.Request().Query().Get("category"); cat != "" {
		q = q.Where(map[string]any{"AuditLogs.category": cat})
	}
	rows, err := q.All(ctx)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"audit_logs": rows})
}
