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
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/scaffold"
	"github.com/gocake-dev/gocake/validation"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// TicketsController serves /api/v1/tickets via GoCake's scaffold.NewAPI with
// support/sales/customer-portal RBAC scoping and public/internal comments.
type TicketsController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Ticket]
	tables *model.Tables
}

// NewTicketsController constructs the RBAC-protected headless JSON Tickets controller.
func NewTicketsController(t *model.Tables, policy *authorization.RolePermissionPolicy) *TicketsController {
	s := scaffold.NewAPI(t.Tickets.Table)
	s.Paginate.Order = []paging.Order{{Field: "Tickets.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "status"},
		{Field: "priority"},
		{Field: "customer_id"},
		{Field: "subject", Param: "search", Mode: scaffold.FilterSearch},
	}

	customerScope := func(ctx context.Context, ident authentication.Identity, tk *model.Ticket) (bool, error) {
		u, ok := ident.OriginalData().(*model.User)
		if !ok || u == nil {
			return false, nil
		}
		if u.Role == model.RoleCustomer {
			cust, err := portalCustomer(ctx, t, u)
			if err != nil || cust == nil || tk.CustomerID == nil {
				return false, err
			}
			return *tk.CustomerID == cust.ID, nil
		}
		return tk.AssignedToID != nil && *tk.AssignedToID == u.ID, nil
	}

	authorization.BindScaffold(s, policy, "tickets", "assigned_to_id", authorization.WithCustomScope(customerScope))
	strictFields(s)

	// Override index scoping for customer-role portal users so they see only their own customer's tickets.
	baseScope := s.ScopeQuery
	s.ScopeQuery = func(ctx context.Context, ctrl controller.Controller, q *orm.Query[model.Ticket]) (*orm.Query[model.Ticket], error) {
		if rh, ok := ctrl.(interface {
			Request() *cakehttp.ServerRequest
		}); ok {
			if u, ok := authentication.IdentityEntity[model.User](rh.Request()); ok && u.Role == model.RoleCustomer {
				cust, err := portalCustomer(ctx, t, u)
				if err != nil {
					return nil, err
				}
				if cust == nil {
					return q.Where(map[string]any{"Tickets.id": -1}), nil
				}
				return q.Where(map[string]any{"Tickets.customer_id": cust.ID}), nil
			}
		}
		return baseScope(ctx, ctrl, q)
	}

	prevMarshal := s.BeforeMarshal
	s.BeforeMarshal = func(ctx context.Context, ctrl controller.Controller, action string, data map[string]any) error {
		if err := prevMarshal(ctx, ctrl, action, data); err != nil {
			return err
		}
		if action == "add" {
			if rh, ok := ctrl.(interface {
				Request() *cakehttp.ServerRequest
			}); ok {
				if u, ok := authentication.IdentityEntity[model.User](rh.Request()); ok {
					data["created_by_id"] = u.ID
				}
			}
		}
		return nil
	}

	return &TicketsController{Scaffold: s, tables: t}
}

// portalCustomer returns the CRM customer a customer-role user speaks for:
// the one with the user's email, and only when that email is verified. An
// unverified account (public self-registration) has merely claimed the
// address, so it gets nil: no customer, and none of that customer's tickets
// or comments.
func portalCustomer(ctx context.Context, t *model.Tables, u *model.User) (*model.Customer, error) {
	if u == nil || !u.EmailVerified || u.Email == "" {
		return nil, nil
	}
	return t.Customers.Find().Where(map[string]any{"Customers.email": u.Email}).First(ctx)
}

type commentPayload struct {
	Body       string `json:"body"`
	IsInternal bool   `json:"is_internal"`
}

// Comments handles GET/POST /api/v1/tickets/{id}/comments. Customers only see
// non-internal comments and cannot create internal notes.
func (c *TicketsController) Comments(ctx context.Context, id int) error {
	tk, err := c.LoadAuthorized(ctx, c, "view", id)
	if err != nil {
		return err
	}
	user, ok := authentication.IdentityEntity[model.User](c.Request())
	if !ok {
		return authentication.ErrUnauthenticated
	}

	if c.Request().Method() == http.MethodGet {
		q := c.tables.Tickets.Comments.Find().
			Where(map[string]any{"TicketComments.ticket_id": tk.ID}).
			OrderBy(map[string]string{"TicketComments.id": "ASC"})
		if user.Role == model.RoleCustomer {
			q = q.Where(map[string]any{"TicketComments.is_internal": false})
		}
		window, err := listWindowOf(c.Request())
		if err != nil {
			return err
		}
		rows, page, err := listPage(ctx, q, window)
		if err != nil {
			return err
		}
		return c.RespondJSON(http.StatusOK, map[string]any{"ticket_id": tk.ID, "comments": rows, "pagination": page})
	}

	in, err := cakehttp.BindJSON[commentPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	if in.IsInternal && user.Role == model.RoleCustomer {
		return model.ErrForbidden
	}
	comment, err := c.tables.Tickets.Comments.NewEntity(ctx, map[string]any{
		"ticket_id":   tk.ID,
		"author_id":   user.ID,
		"body":        strings.TrimSpace(in.Body),
		"is_internal": in.IsInternal,
	})
	if err != nil {
		return err
	}
	if comment.HasErrors() {
		return validation.NewFailedError(comment.Errors())
	}
	if err := c.tables.Tickets.Comments.SaveOrFail(ctx, comment); err != nil {
		return err
	}
	return c.RespondJSON(http.StatusCreated, map[string]any{"comment": comment})
}
