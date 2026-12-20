package controller

import (
	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// CompaniesController serves /api/v1/companies via GoCake's scaffold.NewAPI
// with RBAC scoping and normalized-domain uniqueness.
type CompaniesController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Company]
}

// NewCompaniesController constructs the RBAC-protected headless JSON Companies controller.
func NewCompaniesController(t *model.Tables, policy *authorization.RolePermissionPolicy) *CompaniesController {
	s := scaffold.NewAPI(t.Companies.Table)
	s.Paginate.Order = []paging.Order{{Field: "Companies.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "industry"},
		{Field: "country"},
		{Field: "name", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "companies", "owner_id")
	strictFields(s)
	return &CompaniesController{Scaffold: s}
}
