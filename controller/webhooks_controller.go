package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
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
	strictFields(s)
	c := &WebhooksController{Scaffold: s, tables: t}
	c.Middleware(authorization.RequireAction(policy, "webhooks.edit"), controller.MiddlewareOnly("rotateSecret", "ping"))
	c.Middleware(authorization.RequireAction(policy, "webhooks.view"), controller.MiddlewareOnly("deliveries"))
	return c
}

// RotateSecret handles POST /api/v1/webhooks/{id}/rotate-secret.
func (c *WebhooksController) RotateSecret(ctx context.Context, id int) error {
	w, err := c.LoadAuthorized(ctx, c, "edit", id)
	if err != nil {
		return err
	}
	secret, err := c.tables.RotateWebhookSecret(ctx, w.ID)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"secret": secret})
}

// Ping handles POST /api/v1/webhooks/{id}/ping: it sends a signed
// webhook.ping to the endpoint and returns the recorded delivery.
func (c *WebhooksController) Ping(ctx context.Context, id int) error {
	w, err := c.LoadAuthorized(ctx, c, "edit", id)
	if err != nil {
		return err
	}
	d, err := c.tables.PingWebhook(ctx, w)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"delivery": d})
}

// Deliveries handles GET /api/v1/webhooks/{id}/deliveries.
func (c *WebhooksController) Deliveries(ctx context.Context, id int) error {
	w, err := c.LoadAuthorized(ctx, c, "view", id)
	if err != nil {
		return err
	}
	window, err := listWindowOf(c.Request())
	if err != nil {
		return err
	}
	rows, page, err := listPage(ctx, c.tables.Webhooks.Deliveries.Find().
		Where(map[string]any{"WebhookDeliveries.webhook_id": w.ID}).
		OrderBy(map[string]string{"WebhookDeliveries.id": "DESC"}), window)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"webhook_id": w.ID, "deliveries": rows, "events": model.DomainEvents, "pagination": page})
}
