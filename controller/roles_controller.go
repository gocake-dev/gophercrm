package controller

import (
	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// RolesController serves /api/v1/roles via GoCake's scaffold.NewAPI for admin-defined custom roles.
type RolesController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.CustomRole]
}

// NewRolesController constructs RolesController.
func NewRolesController(t *model.Tables, policy *authorization.RolePermissionPolicy) *RolesController {
	s := scaffold.NewAPI(t.CustomRoles)
	s.Paginate.Order = []paging.Order{{Field: "CustomRoles.name", Direction: paging.Asc}}
	authorization.BindScaffold(s, policy, "roles", "")
	strictFields(s)
	return &RolesController{Scaffold: s}
}
