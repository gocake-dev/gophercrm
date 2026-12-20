package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/controller"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// AuthController exposes GopherCRM 2.0's headless JWT + refresh-token endpoints
// under /api/v1/auth/*.
type AuthController struct {
	controller.BaseController
	auth *model.AuthService
}

// NewAuthController constructs AuthController.
func NewAuthController(auth *model.AuthService) *AuthController {
	return &AuthController{auth: auth}
}

// BeforeFilter allows public auth endpoints (register/login/refresh) while
// requiring a valid Bearer JWT on logout and me.
func (c *AuthController) BeforeFilter(_ context.Context) error {
	return authentication.RequireIdentity(c, "register", "login", "refresh")
}

type registerPayload struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

type loginPayload struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshPayload struct {
	RefreshToken string `json:"refresh_token"`
}

// Register handles POST /api/v1/auth/register: 403 unless public
// registration is enabled (ALLOW_PUBLIC_REGISTRATION=true), and then only
// ever a non-admin account.
func (c *AuthController) Register(ctx context.Context) error {
	if !c.auth.PublicRegistrationAllowed() {
		return model.ErrRegistrationDisabled
	}
	in, err := cakehttp.BindJSON[registerPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	res, err := c.auth.Register(ctx, in.Email, in.Name, in.Password)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusCreated, res)
}

// Login handles POST /api/v1/auth/login.
func (c *AuthController) Login(ctx context.Context) error {
	in, err := cakehttp.BindJSON[loginPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	res, err := c.auth.Login(ctx, in.Email, in.Password)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, res)
}

// Refresh handles POST /api/v1/auth/refresh (single-use rotation + family replay detection).
func (c *AuthController) Refresh(ctx context.Context) error {
	in, err := cakehttp.BindJSON[refreshPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	res, err := c.auth.Refresh(ctx, in.RefreshToken)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, res)
}

// Logout handles POST /api/v1/auth/logout, revoking all refresh tokens and bumping token_version.
func (c *AuthController) Logout(ctx context.Context) error {
	user, ok := authentication.IdentityEntity[model.User](c.Request())
	if !ok {
		return authentication.ErrUnauthenticated
	}
	if err := c.auth.Logout(ctx, user.ID); err != nil {
		return err
	}
	return c.RespondJSON(http.StatusNoContent, nil)
}

// Me handles GET /api/v1/auth/me returning the authenticated user and effective permissions.
func (c *AuthController) Me(ctx context.Context) error {
	user, ok := authentication.IdentityEntity[model.User](c.Request())
	if !ok {
		return authentication.ErrUnauthenticated
	}
	return c.RespondJSON(http.StatusOK, map[string]any{
		"user":        user,
		"permissions": c.auth.EffectivePermissions(ctx, user),
	})
}
