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

// NotificationsController serves each user's notification inbox via scaffold.NewAPI
// plus MarkRead (POST /api/v1/notifications/{id}/read).
type NotificationsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Notification]
	tables *model.Tables
}

// NewNotificationsController constructs NotificationsController.
func NewNotificationsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *NotificationsController {
	s := scaffold.NewAPI(t.Notifications)
	s.Paginate.Order = []paging.Order{{Field: "Notifications.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{{Field: "is_read"}}
	authorization.BindScaffold(s, policy, "notifications", "user_id")
	strictFields(s)
	return &NotificationsController{Scaffold: s, tables: t}
}

// MarkRead handles POST /api/v1/notifications/{id}/read.
func (c *NotificationsController) MarkRead(ctx context.Context, id int) error {
	n, err := c.LoadAuthorized(ctx, c, "edit", id)
	if err != nil {
		return err
	}
	n.IsRead = true
	if err := c.tables.Notifications.SaveOrFail(ctx, n); err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"notification": n})
}
