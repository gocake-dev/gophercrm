package controller

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/validation"

	"github.com/gocake-dev/gophercrm/v2/model"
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
	Name string `json:"name"`
	// ExpiresIn is the lifetime in days, 1 to maxAPIKeyDays; a key without
	// it lives maxAPIKeyDays.
	ExpiresIn *int `json:"expires_in_days"`
}

// maxAPIKeyDays is the longest lifetime an API key can be given, and the
// one it gets by default: GoCake's JWTFlow.IssueAPIKey accepts up to 365
// days and silently gives anything else 365, so a longer or absent lifetime
// is never promised here.
const maxAPIKeyDays = 365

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
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return requiredField("name")
	}
	if len(name) > 120 {
		return validation.NewFieldError("name", "maxLength", "name must be at most 120 characters")
	}
	ttl := maxAPIKeyDays * 24 * time.Hour
	if in.ExpiresIn != nil {
		if *in.ExpiresIn < 1 || *in.ExpiresIn > maxAPIKeyDays {
			return validation.NewFieldError("expires_in_days", "range", fmt.Sprintf("expires_in_days must be from 1 to %d", maxAPIKeyDays))
		}
		ttl = time.Duration(*in.ExpiresIn) * 24 * time.Hour
	}
	raw, rec, err := c.auth.IssueAPIKey(ctx, user.ID, name, ttl)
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
