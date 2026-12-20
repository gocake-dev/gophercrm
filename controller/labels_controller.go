package controller

import (
	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// LabelsController serves /api/v1/labels via GoCake's scaffold.NewAPI.
type LabelsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Label]
}

// NewLabelsController constructs the RBAC-protected headless JSON Labels controller.
func NewLabelsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *LabelsController {
	s := scaffold.NewAPI(t.Labels.Table)
	s.Paginate.Order = []paging.Order{{Field: "Labels.name", Direction: paging.Asc}}
	s.Filters = []scaffold.Filter{{Field: "name", Param: "search", Mode: scaffold.FilterSearch}}
	authorization.BindScaffold(s, policy, "labels", "")
	strictFields(s)
	return &LabelsController{Scaffold: s}
}
