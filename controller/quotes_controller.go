package controller

import (
	"context"
	"net/http"
	"strings"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// QuotesController serves /api/v1/quotes via GoCake's scaffold.NewAPI plus
// line-item replacement (GET/PUT /api/v1/quotes/{id}/lines) and status transitions
// (POST /api/v1/quotes/{id}/transition).
type QuotesController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Quote]
	tables *model.Tables
}

// NewQuotesController constructs the RBAC-protected headless JSON Quotes controller.
func NewQuotesController(t *model.Tables, policy *authorization.RolePermissionPolicy) *QuotesController {
	s := scaffold.NewAPI(t.Quotes.Table)
	s.Paginate.Order = []paging.Order{{Field: "Quotes.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "status"},
		{Field: "currency"},
		{Field: "customer_id"},
		{Field: "deal_id"},
		{Field: "title", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "quotes", "owner_id")
	strictFields(s)
	c := &QuotesController{Scaffold: s, tables: t}
	c.Middleware(authorization.RequireAction(policy, "quotes.edit"), controller.MiddlewareOnly("transition"))
	return c
}

type replaceLinesPayload struct {
	Lines []model.QuoteLineInput `json:"lines"`
}

type transitionQuotePayload struct {
	Status string `json:"status"`
}

// Lines handles GET/PUT /api/v1/quotes/{id}/lines using scaffold LoadAuthorized.
func (c *QuotesController) Lines(ctx context.Context, id int) error {
	if c.Request().Method() == http.MethodGet {
		q, err := c.LoadAuthorized(ctx, c, "view", id)
		if err != nil {
			return err
		}
		lines, err := c.tables.Quotes.Lines.Find().Where(map[string]any{"QuoteLines.quote_id": q.ID}).OrderBy(map[string]string{"QuoteLines.id": "ASC"}).All(ctx)
		if err != nil {
			return err
		}
		return c.RespondJSON(http.StatusOK, model.QuoteWithLines{Quote: q, Lines: lines})
	}
	q, err := c.LoadAuthorized(ctx, c, "edit", id)
	if err != nil {
		return err
	}
	in, err := cakehttp.BindJSON[replaceLinesPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	out, err := c.tables.ReplaceQuoteLines(ctx, q.ID, nil, in.Lines)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, out)
}

// Transition handles POST /api/v1/quotes/{id}/transition (RBAC enforced by RequireAction).
func (c *QuotesController) Transition(ctx context.Context, id int) error {
	in, err := cakehttp.BindJSON[transitionQuotePayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	q, err := c.tables.TransitionQuote(ctx, id, authorization.RequestOwnerInt(c.Request()), strings.TrimSpace(in.Status))
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"quote": q})
}

// PublicQuotesController serves unauthenticated customer quote viewing and
// accept/decline endpoints keyed by public_token.
type PublicQuotesController struct {
	controller.BaseController
	tables *model.Tables
}

// NewPublicQuotesController constructs PublicQuotesController.
func NewPublicQuotesController(t *model.Tables) *PublicQuotesController {
	return &PublicQuotesController{tables: t}
}

// View handles GET /api/v1/public/quotes/{token}.
func (c *PublicQuotesController) View(ctx context.Context, token string) error {
	q, err := c.tables.Quotes.Find().Where(map[string]any{"Quotes.public_token": strings.TrimSpace(token)}).FirstOrFail(ctx)
	if err != nil {
		return err
	}
	lines, err := c.tables.Quotes.Lines.Find().Where(map[string]any{"QuoteLines.quote_id": q.ID}).OrderBy(map[string]string{"QuoteLines.id": "ASC"}).All(ctx)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, model.QuoteWithLines{Quote: q, Lines: lines})
}

type publicDecisionPayload struct {
	Decision string `json:"decision"`
}

// Respond handles POST /api/v1/public/quotes/{token}/respond.
func (c *PublicQuotesController) Respond(ctx context.Context, token string) error {
	in, err := cakehttp.BindJSON[publicDecisionPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	q, err := c.tables.RespondPublicQuote(ctx, token, strings.TrimSpace(in.Decision))
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"quote": q})
}
