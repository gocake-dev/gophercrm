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

// SettingsController serves /api/v1/settings via scaffold.NewAPI plus Reset.
type SettingsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Setting]
	tables *model.Tables
}

// NewSettingsController constructs SettingsController.
func NewSettingsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *SettingsController {
	s := scaffold.NewAPI(t.Settings)
	s.Paginate.Order = []paging.Order{{Field: "Settings.setting_key", Direction: paging.Asc}}
	s.Filters = []scaffold.Filter{{Field: "category"}}
	authorization.BindScaffold(s, policy, "settings", "")
	strictFields(s)
	return &SettingsController{Scaffold: s, tables: t}
}

// Reset handles POST /api/v1/settings/{id}/reset restoring default_value.
func (c *SettingsController) Reset(ctx context.Context, id int) error {
	st, err := c.LoadAuthorized(ctx, c, "edit", id)
	if err != nil {
		return err
	}
	st.Value = st.DefaultValue
	if err := c.tables.Settings.SaveOrFail(ctx, st); err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"setting": st})
}
