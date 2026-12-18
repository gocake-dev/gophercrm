// Package config declares GopherCRM 2.0's headless /api/v1 REST routes
// using GoCake's canonical routing.Resources mapped directly to scaffold.NewAPI controllers.
package config

import (
	"net/http"

	"github.com/gocake-dev/gocake/routing"
)

// Routes connects GopherCRM 2.0's /api/v1 endpoints.
func Routes(routes *routing.RouteBuilder) {
	routes.Scope("/api/v1", nil, func(v1 *routing.RouteBuilder) {
		v1.Connect("/health", map[string]string{
			"controller": "Health",
			"action":     "index",
		}, routing.RouteOptions{Methods: []string{http.MethodGet}})

		// Headless JWT + refresh-token authentication endpoints.
		v1.Scope("/auth", map[string]string{"controller": "Auth"}, func(auth *routing.RouteBuilder) {
			auth.Connect("/register", map[string]string{"action": "register"}, routing.RouteOptions{Methods: []string{http.MethodPost}})
			auth.Connect("/login", map[string]string{"action": "login"}, routing.RouteOptions{Methods: []string{http.MethodPost}})
			auth.Connect("/refresh", map[string]string{"action": "refresh"}, routing.RouteOptions{Methods: []string{http.MethodPost}})
			auth.Connect("/logout", map[string]string{"action": "logout"}, routing.RouteOptions{Methods: []string{http.MethodPost}})
			auth.Connect("/me", map[string]string{"action": "me"}, routing.RouteOptions{Methods: []string{http.MethodGet}})
		})

		// Standard REST CRUD + domain sub-action POST /leads/{id}/convert.
		v1.Resources("Leads", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{
					Name:    "convert",
					Action:  "convert",
					Methods: []string{http.MethodPost},
					Path:    "{id}/convert",
				},
			},
		}, nil)

		// Standard REST CRUD for Customers & Companies.
		v1.Resources("Customers", routing.ResourceOptions{
			ID: routing.IDPattern,
		}, nil)
		v1.Resources("Companies", routing.ResourceOptions{
			ID: routing.IDPattern,
		}, nil)

		// Deals pipeline summary + standard REST CRUD + stage history sub-action.
		v1.Connect("/deals/pipeline", map[string]string{
			"controller": "Deals",
			"action":     "pipeline",
		}, routing.RouteOptions{Methods: []string{http.MethodGet}})
		v1.Resources("Deals", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{
					Name:    "history",
					Action:  "history",
					Methods: []string{http.MethodGet},
					Path:    "{id}/history",
				},
			},
		}, nil)
		// Products catalogue and Quotes with line items + transitions + public quote token view/respond.
		v1.Resources("Products", routing.ResourceOptions{
			ID: routing.IDPattern,
		}, nil)
		v1.Resources("Quotes", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{
					Name:    "lines",
					Action:  "lines",
					Methods: []string{http.MethodGet, http.MethodPut},
					Path:    "{id}/lines",
				},
				{
					Name:    "transition",
					Action:  "transition",
					Methods: []string{http.MethodPost},
					Path:    "{id}/transition",
				},
			},
		}, nil)
		v1.Scope("/public/quotes", map[string]string{"controller": "PublicQuotes"}, func(pub *routing.RouteBuilder) {
			pub.Connect("/{token}", map[string]string{"action": "view"}, routing.RouteOptions{Methods: []string{http.MethodGet}, Pass: []string{"token"}})
			pub.Connect("/{token}/respond", map[string]string{"action": "respond"}, routing.RouteOptions{Methods: []string{http.MethodPost}, Pass: []string{"token"}})
		})

		// Support Tickets (+ comments/notes), Tasks (+ complete, labels), and Labels.
		v1.Resources("Tickets", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{
					Name:    "comments",
					Action:  "comments",
					Methods: []string{http.MethodGet, http.MethodPost},
					Path:    "{id}/comments",
				},
			},
		}, nil)
		v1.Resources("Tasks", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{
					Name:    "complete",
					Action:  "complete",
					Methods: []string{http.MethodPost},
					Path:    "{id}/complete",
				},
				{
					Name:    "labels",
					Action:  "labels",
					Methods: []string{http.MethodGet, http.MethodPut},
					Path:    "{id}/labels",
				},
			},
		}, nil)
		v1.Resources("Labels", routing.ResourceOptions{
			ID: routing.IDPattern,
		}, nil)

		// Dashboard KPIs, Admin Users/Roles/Audit, API Keys, Webhooks, Settings, Notifications.
		v1.Connect("/dashboard", map[string]string{
			"controller": "Dashboard",
			"action":     "index",
		}, routing.RouteOptions{Methods: []string{http.MethodGet}})
		v1.Connect("/audit-logs", map[string]string{
			"controller": "Users",
			"action":     "auditLogs",
		}, routing.RouteOptions{Methods: []string{http.MethodGet}})
		v1.Resources("Users", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{Name: "role", Action: "role", Methods: []string{http.MethodPatch}, Path: "{id}/role"},
				{Name: "active", Action: "active", Methods: []string{http.MethodPatch}, Path: "{id}/active"},
			},
		}, nil)
		v1.Resources("Roles", routing.ResourceOptions{ID: routing.IDPattern}, nil)
		v1.Scope("/api-keys", map[string]string{"controller": "APIKeys"}, func(ak *routing.RouteBuilder) {
			ak.Connect("", map[string]string{"action": "index"}, routing.RouteOptions{Methods: []string{http.MethodGet}})
			ak.Connect("", map[string]string{"action": "add"}, routing.RouteOptions{Methods: []string{http.MethodPost}})
			ak.Connect("/{id}", map[string]string{"action": "delete"}, routing.RouteOptions{
				Methods:  []string{http.MethodDelete},
				Pass:     []string{"id"},
				Patterns: map[string]string{"id": routing.IDPattern},
			})
		})
		v1.Resources("Webhooks", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{Name: "rotateSecret", Action: "rotateSecret", Methods: []string{http.MethodPost}, Path: "{id}/rotate-secret"},
				{Name: "ping", Action: "ping", Methods: []string{http.MethodPost}, Path: "{id}/ping"},
				{Name: "deliveries", Action: "deliveries", Methods: []string{http.MethodGet}, Path: "{id}/deliveries"},
			},
		}, nil)
		v1.Resources("Settings", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{Name: "reset", Action: "reset", Methods: []string{http.MethodPost}, Path: "{id}/reset"},
			},
		}, nil)
		v1.Resources("Notifications", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{Name: "markRead", Action: "markRead", Methods: []string{http.MethodPost}, Path: "{id}/read"},
			},
		}, nil)

		// Web Forms (+ public spam-protected submit & double opt-in confirm) and Follow-Up Automations.
		v1.Resources("Forms", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{Name: "submissions", Action: "submissions", Methods: []string{http.MethodGet}, Path: "{id}/submissions"},
			},
		}, nil)
		v1.Scope("/public/forms", map[string]string{"controller": "PublicForms"}, func(pf *routing.RouteBuilder) {
			pf.Connect("/confirm/{token}", map[string]string{"action": "confirm"}, routing.RouteOptions{Methods: []string{http.MethodPost}, Pass: []string{"token"}})
			pf.Connect("/{slug}/submit", map[string]string{"action": "submit"}, routing.RouteOptions{Methods: []string{http.MethodPost}, Pass: []string{"slug"}})
			pf.Connect("/{slug}", map[string]string{"action": "view"}, routing.RouteOptions{Methods: []string{http.MethodGet}, Pass: []string{"slug"}})
		})
		v1.Resources("Automations", routing.ResourceOptions{
			ID: routing.IDPattern,
			Map: []routing.ResourceRoute{
				{Name: "execute", Action: "execute", Methods: []string{http.MethodPost}, Path: "{id}/run"},
				{Name: "runs", Action: "runs", Methods: []string{http.MethodGet}, Path: "{id}/runs"},
			},
		}, nil)

		// GEO / Answer-Engine Visibility (AEO): dashboard, profile, encrypted providers, runs, export, prompts.
		v1.Scope("/aeo", nil, func(aeo *routing.RouteBuilder) {
			aeo.Connect("/dashboard", map[string]string{"controller": "AEO", "action": "dashboard"}, routing.RouteOptions{Methods: []string{http.MethodGet}})
			aeo.Connect("/export", map[string]string{"controller": "AEO", "action": "export"}, routing.RouteOptions{Methods: []string{http.MethodGet}})
			aeo.Connect("/profile", map[string]string{"controller": "AEO", "action": "profile"}, routing.RouteOptions{Methods: []string{http.MethodGet, http.MethodPut}})
			aeo.Connect("/providers", map[string]string{"controller": "AEO", "action": "providers"}, routing.RouteOptions{Methods: []string{http.MethodGet}})
			aeo.Connect("/providers/{engine}", map[string]string{"controller": "AEO", "action": "upsertProvider"}, routing.RouteOptions{Methods: []string{http.MethodPut}, Pass: []string{"engine"}})
			aeo.Connect("/runs", map[string]string{"controller": "AEO", "action": "run"}, routing.RouteOptions{Methods: []string{http.MethodPost}})
			aeo.Connect("/runs/{id}", map[string]string{"controller": "AEO", "action": "viewRun"}, routing.RouteOptions{Methods: []string{http.MethodGet}, Pass: []string{"id"}})
			aeo.Resources("AEOPrompts", routing.ResourceOptions{
				Path: "/prompts",
				ID:   routing.IDPattern,
				Map: []routing.ResourceRoute{
					{Name: "answers", Action: "answers", Methods: []string{http.MethodGet}, Path: "{id}/answers"},
				},
			}, nil)
		})
	})
}
