package controller

import (
	"context"
	"net/http"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// FormsController serves /api/v1/forms via scaffold.NewAPI plus submission logs.
type FormsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.WebForm]
	tables *model.Tables
}

// NewFormsController constructs FormsController.
func NewFormsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *FormsController {
	s := scaffold.NewAPI(t.WebForms.Table)
	s.Paginate.Order = []paging.Order{{Field: "WebForms.id", Direction: paging.Desc}}
	authorization.BindScaffold(s, policy, "forms", "owner_id")
	strictFields(s)
	c := &FormsController{Scaffold: s, tables: t}
	c.Middleware(authorization.RequireAction(policy, "forms.view"), controller.MiddlewareOnly("submissions"))
	return c
}

// Submissions handles GET /api/v1/forms/{id}/submissions.
func (c *FormsController) Submissions(ctx context.Context, id int) error {
	form, err := c.LoadAuthorized(ctx, c, "view", id)
	if err != nil {
		return err
	}
	window, err := listWindowOf(c.Request())
	if err != nil {
		return err
	}
	rows, page, err := listPage(ctx, c.tables.WebForms.Submissions.Find().
		Where(map[string]any{"FormSubmissions.form_id": form.ID}).
		OrderBy(map[string]string{"FormSubmissions.id": "DESC"}), window)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"form_id": form.ID, "submissions": rows, "pagination": page})
}

// PublicFormsController serves unauthenticated lead/ticket web form capture
// and double opt-in confirmation endpoints.
type PublicFormsController struct {
	controller.BaseController
	tables *model.Tables
}

// NewPublicFormsController constructs PublicFormsController.
func NewPublicFormsController(t *model.Tables) *PublicFormsController {
	return &PublicFormsController{tables: t}
}

// View handles GET /api/v1/public/forms/{slug} returning active form metadata
// and its fields_json schema for dynamic public rendering.
func (c *PublicFormsController) View(ctx context.Context, slug string) error {
	form, err := c.tables.WebForms.Find().Where(map[string]any{
		"WebForms.slug":      slug,
		"WebForms.is_active": true,
	}).FirstOrFail(ctx)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{
		"form": map[string]any{
			"name":               form.Name,
			"slug":               form.Slug,
			"target_type":        form.TargetType,
			"fields_json":        form.FieldsJSON,
			"double_opt_in":      form.DoubleOptIn,
			"min_submit_seconds": form.MinSubmitSeconds,
		},
	})
}

// Submit handles POST /api/v1/public/forms/{slug}/submit. Spam receives the
// exact same 202 response as real submissions so bots gain no oracle.
func (c *PublicFormsController) Submit(ctx context.Context, slug string) error {
	in, err := cakehttp.BindJSON[model.FormSubmitInput](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	sub, err := c.tables.SubmitWebForm(ctx, slug, c.Request().HeaderLine("Origin"), in)
	if err != nil {
		return err
	}
	resp := map[string]any{"accepted": true}
	if sub.Status == model.SubmissionPendingConfirm {
		resp["requires_confirmation"] = true
	}
	return c.RespondJSON(http.StatusAccepted, resp)
}

// Confirm handles POST /api/v1/public/forms/confirm/{token}. It is a POST
// because it creates the lead or ticket: a mail scanner that follows the
// link of the opt-in email only loads the UI page, which confirms on a click.
func (c *PublicFormsController) Confirm(ctx context.Context, token string) error {
	sub, err := c.tables.ConfirmWebFormSubmission(ctx, token)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"confirmed": sub.Status == model.SubmissionAccepted})
}
