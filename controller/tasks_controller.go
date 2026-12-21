package controller

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/datasource/paging"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/scaffold"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// TasksController serves /api/v1/tasks via GoCake's scaffold.NewAPI plus
// label filtering (?label_id=), completion (POST /tasks/{id}/complete),
// and label tagging (GET/PUT /tasks/{id}/labels).
type TasksController struct {
	authentication.RequireAuthController
	*scaffold.Scaffold[model.Task]
	tables *model.Tables
}

// NewTasksController constructs the RBAC-protected headless JSON Tasks controller.
func NewTasksController(t *model.Tables, policy *authorization.RolePermissionPolicy) *TasksController {
	s := scaffold.NewAPI(t.Tasks.Table)
	s.Paginate.Order = []paging.Order{{Field: "Tasks.id", Direction: paging.Desc}}
	s.Filters = []scaffold.Filter{
		{Field: "status"},
		{Field: "priority"},
		{Field: "lead_id"},
		{Field: "customer_id"},
		{Field: "deal_id"},
		{Field: "title", Param: "search", Mode: scaffold.FilterSearch},
	}
	authorization.BindScaffold(s, policy, "tasks", "assigned_to_id")
	strictFields(s)

	baseScope := s.ScopeQuery
	s.ScopeQuery = func(ctx context.Context, ctrl controller.Controller, q *orm.Query[model.Task]) (*orm.Query[model.Task], error) {
		q, err := baseScope(ctx, ctrl, q)
		if err != nil {
			return nil, err
		}
		if rh, ok := ctrl.(interface {
			Request() *cakehttp.ServerRequest
		}); ok {
			if raw := rh.Request().Query().Get("label_id"); raw != "" {
				lid, err := strconv.Atoi(raw)
				if err != nil || lid <= 0 {
					return q.Where(map[string]any{"Tasks.id": -1}), nil
				}
				conn, err := t.Tasks.Connection()
				if err != nil {
					return nil, err
				}
				rows, err := conn.Query(ctx, "SELECT task_id FROM task_labels WHERE label_id = ?", lid)
				if err != nil {
					return nil, err
				}
				defer func() { _ = rows.Close() }()
				var ids []any
				for rows.Next() {
					var tid int
					if err := rows.Scan(&tid); err != nil {
						return nil, err
					}
					ids = append(ids, tid)
				}
				if len(ids) == 0 {
					return q.Where(map[string]any{"Tasks.id": -1}), nil
				}
				return q.Where(map[string]any{"Tasks.id IN": ids}), nil
			}
		}
		return q, nil
	}
	c := &TasksController{Scaffold: s, tables: t}
	c.Middleware(authorization.RequireAction(policy, "tasks.edit"), controller.MiddlewareOnly("complete"))
	return c
}

// Complete handles POST /api/v1/tasks/{id}/complete (RBAC enforced by RequireAction).
func (c *TasksController) Complete(ctx context.Context, id int) error {
	task, err := c.tables.CompleteTask(ctx, id, authorization.RequestOwnerInt(c.Request()))
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"task": task})
}

type taskLabelsPayload struct {
	LabelIDs []int `json:"label_ids"`
}

// Labels handles GET/PUT /api/v1/tasks/{id}/labels using scaffold LoadAuthorized.
func (c *TasksController) Labels(ctx context.Context, id int) error {
	if c.Request().Method() == http.MethodGet {
		task, err := c.LoadAuthorized(ctx, c, "view", id)
		if err != nil {
			return err
		}
		conn, err := c.tables.Tasks.Connection()
		if err != nil {
			return err
		}
		rows, err := conn.Query(ctx, "SELECT label_id FROM task_labels WHERE task_id = ?", task.ID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		var ids []any
		for rows.Next() {
			var lid int
			if err := rows.Scan(&lid); err != nil {
				return err
			}
			ids = append(ids, lid)
		}
		labels := []model.Label{}
		if len(ids) > 0 {
			labels, err = c.tables.Labels.Find().Where(map[string]any{"Labels.id IN": ids}).All(ctx)
			if err != nil {
				return err
			}
		}
		return c.RespondJSON(http.StatusOK, map[string]any{"task_id": task.ID, "labels": labels})
	}
	task, err := c.LoadAuthorized(ctx, c, "edit", id)
	if err != nil {
		return err
	}
	in, err := cakehttp.BindJSON[taskLabelsPayload](c.Request(), cakehttp.WithDisallowUnknownFields())
	if err != nil {
		return err
	}
	labels, err := c.tables.SetTaskLabels(ctx, task.ID, nil, in.LabelIDs)
	if err != nil {
		return err
	}
	return c.RespondJSON(http.StatusOK, map[string]any{"task_id": task.ID, "labels": labels})
}
