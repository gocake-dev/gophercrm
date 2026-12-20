package controller

import (
	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// CustomersController delegates 100% of /api/v1/customers JSON CRUD, pagination,
// filtering, RBAC scoping, and GDPR soft-delete to *scaffold.Scaffold[model.Customer].
type CustomersController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Customer]
}

// NewCustomersController constructs the RBAC-protected headless JSON Customers controller.
func NewCustomersController(t *model.Tables, policy *authorization.RolePermissionPolicy) *CustomersController {
	s := scaffold.NewAPI(t.Customers.Table)
	s.Paginate.Order = []paging.Order{{Field: "Customers.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "city"},
		{Field: "country"},
		{Field: "company", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "customers", "assigned_to_id")
	strictFields(s)
	return &CustomersController{Scaffold: s}
}
