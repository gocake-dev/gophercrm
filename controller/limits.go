package controller

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/gocake-dev/gocake/cakehttp"
	"github.com/gocake-dev/gocake/controller"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/scaffold"
	"github.com/gocake-dev/gocake/validation"
)

// Bounds of the lists that are not scaffold indexes (audit logs, deal stage
// history, ticket comments, webhook deliveries, automation runs, form
// submissions): ?limit= rows from ?offset=, defaultListLimit when no limit
// is given and never more than maxListLimit.
const (
	defaultListLimit = 100
	maxListLimit     = 200
)

// listWindow is the slice of a list a request asks for.
type listWindow struct {
	Limit  int
	Offset int
}

// listWindowOf reads ?limit= and ?offset=. A limit above maxListLimit is
// lowered to it; a limit under 1, a negative offset or a value that is not
// a number is a validation error (422).
func listWindowOf(req *cakehttp.ServerRequest) (listWindow, error) {
	w := listWindow{Limit: defaultListLimit}
	query := req.Query()
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return w, validation.NewFieldError("limit", "range", fmt.Sprintf("limit must be a number from 1 to %d", maxListLimit))
		}
		w.Limit = min(n, maxListLimit)
	}
	if raw := query.Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return w, validation.NewFieldError("offset", "range", "offset must be a number, 0 or more")
		}
		w.Offset = n
	}
	return w, nil
}

// listPage runs q for the window w and returns its rows with the
// "pagination" object of the response: the limit and offset applied and
// whether more rows follow.
func listPage[E any](ctx context.Context, q *orm.Query[E], w listWindow) ([]E, map[string]any, error) {
	rows, err := q.Limit(w.Limit + 1).Offset(w.Offset).All(ctx)
	if err != nil {
		return nil, nil, err
	}
	hasMore := len(rows) > w.Limit
	if hasMore {
		rows = rows[:w.Limit]
	}
	return rows, map[string]any{"limit": w.Limit, "offset": w.Offset, "has_more": hasMore}, nil
}

// requiredField is the 422 validation error of a missing field.
func requiredField(field string) error {
	return validation.NewFieldError(field, "required", field+" is required")
}

// strictFields makes the add and edit actions of s refuse (400) a JSON
// body with a field the entity does not have, instead of dropping it
// silently: a typo or a field the client wrongly believes it can set (a
// forged "password_hash", say) is reported. Fields the entity has but the
// client may not write (id, timestamps, owner) are still accepted and
// ignored, so a client can send back what it was given. extra names
// further accepted keys.
func strictFields[E any](s *scaffold.Scaffold[E], extra ...string) {
	known := append(jsonFieldNames(reflect.TypeFor[E]()), extra...)
	prev := s.BeforeMarshal
	s.BeforeMarshal = func(ctx context.Context, ctrl controller.Controller, action string, data map[string]any) error {
		if rh, ok := ctrl.(interface {
			Request() *cakehttp.ServerRequest
		}); ok {
			for key := range rh.Request().ParsedBody() {
				if !slices.Contains(known, key) {
					return cakehttp.NewBadRequestError(fmt.Sprintf("unknown field %q", key))
				}
			}
		}
		if prev != nil {
			return prev(ctx, ctrl, action, data)
		}
		return nil
	}
}

// jsonFieldNames lists the JSON names of the exported fields of struct t,
// embedded structs included, without those hidden from JSON.
func jsonFieldNames(t reflect.Type) []string {
	var names []string
	for f := range t.Fields() {
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			continue
		}
		if f.Anonymous && name == "" {
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				names = append(names, jsonFieldNames(ft)...)
			}
			continue
		}
		if name == "" {
			name = f.Name
		}
		names = append(names, name)
	}
	return names
}
