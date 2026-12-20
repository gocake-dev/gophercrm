package controller

import (
	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// ProductsController serves /api/v1/products via GoCake's scaffold.NewAPI.
type ProductsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Product]
}

// NewProductsController constructs the RBAC-protected headless JSON Products controller.
func NewProductsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *ProductsController {
	s := scaffold.NewAPI(t.Products.Table)
	s.Paginate.Order = []paging.Order{{Field: "Products.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "currency"},
		{Field: "is_active"},
		{Field: "name", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "products", "")
	strictFields(s)
	return &ProductsController{Scaffold: s}
}
