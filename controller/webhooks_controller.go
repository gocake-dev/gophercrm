package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"gophercrm-v2/model"
)

// WebhooksController serves /api/v1/webhooks via scaffold.NewAPI plus secret
// rotation, test ping, and delivery log endpoints with declarative RBAC middleware.
type WebhooksController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Webhook]
	tables *model.Tables
}

// NewWebhooksController constructs WebhooksController.
func NewWebhooksController(t *model.Tables, policy *authorization.RolePermissionPolicy) *WebhooksController {
	s := scaffold.NewAPI(t.Webhooks.Table)
	s.Paginate.Order = []paging.Order{{Field: "Webhooks.id", Direction: paging.Desc}}
	authorization.BindScaffold(s, policy, "webhooks", "owner_id")
	c := &WebhooksController{Scaffold: s, tables: t}
	c.Middleware(authorization.RequireAction(policy, "webhooks.edit"), controller.MiddlewareOnly("rotateSecret", "ping"))
	c.Middleware(authorization.RequireAction(policy, "webhooks.view"), controller.MiddlewareOnly("deliveries"))
	return c
}

// RotateSecret handles POST /api/v1/webhooks/{id}/rotate-secret.
func (c *WebhooksController) RotateSecret(ctx context.Context, id int) error {
	secret, err := c.tables.RotateWebhookSecret(ctx, id)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"secret": secret})
}

// Ping handles POST /api/v1/webhooks/{id}/ping.
func (c *WebhooksController) Ping(ctx context.Context, id int) error {
	d, err := c.tables.RecordWebhookPing(ctx, id)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"delivery": d})
}

// Deliveries handles GET /api/v1/webhooks/{id}/deliveries.
func (c *WebhooksController) Deliveries(ctx context.Context, id int) error {
	rows, err := c.tables.Webhooks.Deliveries.Find().
		Where(map[string]any{"WebhookDeliveries.webhook_id": id}).
		OrderBy(map[string]string{"WebhookDeliveries.id": "DESC"}).
		All(ctx)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"webhook_id": id, "deliveries": rows})
}
