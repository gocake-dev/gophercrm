package controller

import (
	"context"
	"net/http"
	"time"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/cakehttp"

	"gophercrm-v2/model"
)

// APIKeysController exposes per-user revocable API key management backed by
// GoCake's authentication.JWTFlow TokenStore.
type APIKeysController struct {
	authentication.RequireAuthController
	auth *model.AuthService
}

// NewAPIKeysController constructs APIKeysController with declarative RBAC middleware.
func NewAPIKeysController(auth *model.AuthService) *APIKeysController {
	c := &APIKeysController{auth: auth}
	c.Middleware(authorization.RequireAction(auth.Policy(), "apikeys.manage"))
	return c
}

type createAPIKeyPayload struct {
	Name      string `json:"name"`
	ExpiresIn int    `json:"expires_in_days"`
}

// Index handles GET /api/v1/api-keys.
func (c *APIKeysController) Index(ctx context.Context) error {
	user, _ := authentication.IdentityEntity[model.User](c.Request())
	keys, err := c.auth.ListAPIKeys(ctx, user.ID)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"api_keys": keys})
}

// Add handles POST /api/v1/api-keys.
func (c *APIKeysController) Add(ctx context.Context) error {
	user, _ := authentication.IdentityEntity[model.User](c.Request())
	in, err := cakehttp.BindJSON[createAPIKeyPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	if in.Name == "" {
		return cakehttp.NewBadRequestError("name is required")
	}
	ttl := time.Duration(in.ExpiresIn) * 24 * time.Hour
	raw, rec, err := c.auth.IssueAPIKey(ctx, user.ID, in.Name, ttl)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusCreated, map[string]any{"api_key": rec, "token": raw})
}

// Delete handles DELETE /api/v1/api-keys/{id}.
func (c *APIKeysController) Delete(ctx context.Context, id int) error {
	user, _ := authentication.IdentityEntity[model.User](c.Request())
	revoked, err := c.auth.RevokeAPIKey(ctx, user.ID, int64(id))
	if err != nil {
		return err
	}
	if !revoked {
		return cakehttp.NewNotFoundError("API key not found")
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"revoked": true})
}
