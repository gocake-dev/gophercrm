// Package controller implements GopherCRM 2.0's headless JSON REST controllers.
package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/controller"
)

// HealthController serves headless JSON API health status at GET /api/v1/health.
type HealthController struct {
	controller.BaseController
}

// NewHealthController constructs the API health controller.
func NewHealthController() *HealthController {
	return &HealthController{}
}

// Index returns the JSON API health status using GoCake's BaseController.RespondJSON.
func (c *HealthController) Index(_ context.Context) error {
	return c.RespondJSON(http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "github.com/gocake-dev/gophercrm/v2",
		"mode":    "headless-json-api",
	})
}
