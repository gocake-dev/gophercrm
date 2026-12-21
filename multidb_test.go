package app_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/gocake-dev/gocake/datasource"

	app "github.com/gocake-dev/gophercrm/v2"
	"github.com/gocake-dev/gophercrm/v2/model"
)

// TestMultiDBEndToEndPortability drives every module of the API on each
// active database dialect: SQLite always, PostgreSQL when
// GOCAKE_TEST_POSTGRES_URL is set and MySQL/MariaDB when
// GOCAKE_TEST_MYSQL_URL is set. Each dialect gets its own database, built by
// `cake migrations migrate`.
func TestMultiDBEndToEndPortability(t *testing.T) {
	runOnEveryDB(t, func(t *testing.T, _ string, a *app.Application, h http.Handler) {
		const password = "Secret!12345"
		// Health and readiness: /readyz pings this dialect's database.
		for path, want := range map[string]string{"/healthz": `"status":"ok"`, "/readyz": `"database":"ok"`, "/api/v1/health": ""} {
			if rec := doJSON(t, h, http.MethodGet, path, "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
				t.Fatalf("GET %s = %d (%s)", path, rec.Code, rec.Body.String())
			}
		}

		// The migrations are complete: a second run has nothing to do.
		// (Bootstrap runs again, so the outbound test doubles come after it.)
		migrate(t, a)
		hooks := newHookReceiver(t)
		mail := useLoopbackOutbound(t, a, hooks.Server)

		// Atomic CreateAdmin, login, admin-created users and RBAC.
		admin := createAdmin(t, a, h, "admin@multidb.test", "Admin", password)
		if admin.User.Role != model.RoleAdmin {
			t.Fatalf("admin role = %q", admin.User.Role)
		}
		if _, err := a.Auth().CreateAdmin(context.Background(), "Twin", "ADMIN@multidb.test", password); err == nil {
			t.Fatal("a second administrator with the same email was created")
		}
		tok := admin.AccessToken
		login := func(email string) authPayload {
			t.Helper()
			code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": email, "password": password}, "")
			if code != http.StatusOK {
				t.Fatalf("login %s = %d (%s)", email, code, body)
			}
			var out authPayload
			mustDecode(t, body, &out)
			return out
		}
		for email, role := range map[string]string{"sales@multidb.test": "sales", "support@multidb.test": "support", "portal@multidb.test": "customer", "stranger@multidb.test": "customer"} {
			mustCreate(t, h, "/api/v1/users", "user", map[string]any{"email": email, "name": "User " + role, "password": password, "role": role}, tok)
		}
		sales, support := login("sales@multidb.test"), login("support@multidb.test")
		portal, stranger := login("portal@multidb.test"), login("stranger@multidb.test")
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/users", map[string]any{"email": "sales@multidb.test", "name": "Dup", "password": password}, tok); code != http.StatusConflict {
			t.Fatalf("duplicate user = %d (%s), want 409", code, body)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/auth/me", nil, sales.AccessToken); code != http.StatusOK || !strings.Contains(string(body), "sales@multidb.test") {
			t.Fatalf("me = %d (%s)", code, body)
		}
		for name, tc := range map[string]struct {
			method, path, token string
			payload             map[string]any
			want                int
		}{
			"anonymous list leads":   {http.MethodGet, "/api/v1/leads", "", nil, http.StatusUnauthorized},
			"sales list users":       {http.MethodGet, "/api/v1/users", sales.AccessToken, nil, http.StatusForbidden},
			"sales create product":   {http.MethodPost, "/api/v1/products", sales.AccessToken, map[string]any{"name": "X", "sku": "X1"}, http.StatusForbidden},
			"support create webhook": {http.MethodPost, "/api/v1/webhooks", support.AccessToken, map[string]any{"name": "X", "url": hooks.URL}, http.StatusForbidden},
			"customer list leads":    {http.MethodGet, "/api/v1/leads", portal.AccessToken, nil, http.StatusForbidden},
			"last admin demotion":    {http.MethodPatch, "/api/v1/users/" + itoa(admin.User.ID) + "/role", tok, map[string]any{"role": "sales"}, http.StatusConflict},
		} {
			if code, body := callAPI(t, h, tc.method, tc.path, tc.payload, tc.token); code != tc.want {
				t.Fatalf("%s = %d (%s), want %d", name, code, body, tc.want)
			}
		}

		// Custom role, role change and its audit log.
		mustCreate(t, h, "/api/v1/roles", "customRole", map[string]any{
			"name": "auditor", "description": "Reads leads", "permissions_json": `{"leads.index":"all","leads.view":"all"}`,
		}, tok)
		if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(support.User.ID)+"/role", map[string]any{"role": "auditor"}, tok); code != http.StatusOK {
			t.Fatalf("assign custom role = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/audit-logs?category=role", nil, tok); code != http.StatusOK || !strings.Contains(string(body), "role.changed") {
			t.Fatalf("audit logs = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/audit-logs?limit=1&offset=1", nil, tok); code != http.StatusOK || !strings.Contains(string(body), `"pagination"`) {
			t.Fatalf("paged audit logs = %d (%s)", code, body)
		}

		// Webhook, registered first so that it sees every event below.
		hookID := mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Everything", "url": hooks.URL}, tok)
		mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Deals", "url": hooks.URL, "events_json": `["deal.stage_changed"]`, "is_active": false}, tok)

		// Leads and conversion to a customer.
		leadID := mustCreate(t, h, "/api/v1/leads", "lead", map[string]any{"first_name": "Ada", "last_name": "Lovelace", "email": "Ada@Lovelace.test", "company": "Analytical"}, sales.AccessToken)
		if code, body := callAPI(t, h, http.MethodPut, "/api/v1/leads/"+itoa(leadID), map[string]any{"status": "qualified"}, sales.AccessToken); code != http.StatusOK {
			t.Fatalf("update lead = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/leads?page=1&limit=5", nil, sales.AccessToken); code != http.StatusOK || !strings.Contains(string(body), "Lovelace") {
			t.Fatalf("list leads = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/leads/"+itoa(leadID)+"/convert", nil, sales.AccessToken); code != http.StatusOK {
			t.Fatalf("convert lead = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/leads/"+itoa(leadID)+"/convert", nil, tok); code != http.StatusConflict {
			t.Fatalf("second convert = %d (%s), want 409", code, body)
		}
		converted, err := a.Tables().Customers.Find().Where(map[string]any{"Customers.source_lead_id": leadID}).FirstOrFail(t.Context())
		if err != nil {
			t.Fatalf("converted customer: %v", err)
		}

		// Customers: the portal customer, and email uniqueness.
		customerID := mustCreate(t, h, "/api/v1/customers", "customer", map[string]any{"first_name": "Portal", "last_name": "User", "email": "portal@multidb.test"}, tok)
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/customers", map[string]any{"first_name": "Twin", "email": "PORTAL@multidb.test"}, tok); code == http.StatusCreated {
			t.Fatalf("duplicate customer email was accepted (%s)", body)
		}

		// Companies, deals, stage history and the pipeline.
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/companies", map[string]any{"name": "Acme Corp", "domain": "https://www.ACME.com/about", "industry": "SaaS"}, tok)
		var company struct {
			Company struct {
				ID     int    `json:"id"`
				Domain string `json:"domain"`
			} `json:"company"`
		}
		mustDecode(t, body, &company)
		if code != http.StatusCreated || company.Company.Domain != "acme.com" {
			t.Fatalf("create company = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/companies", map[string]any{"name": "Acme Twin", "domain": "http://acme.com/"}, tok); code != http.StatusUnprocessableEntity {
			t.Fatalf("duplicate company domain = %d (%s), want 422", code, body)
		}
		dealID := mustCreate(t, h, "/api/v1/deals", "deal", map[string]any{
			"title": "Annual License", "amount_minor": 120000, "currency": "eur", "company_id": company.Company.ID, "customer_id": converted.ID,
		}, sales.AccessToken)
		for _, stage := range []string{"proposal", "negotiation"} {
			if code, body := callAPI(t, h, http.MethodPut, "/api/v1/deals/"+itoa(dealID), map[string]any{"stage": stage}, sales.AccessToken); code != http.StatusOK {
				t.Fatalf("deal -> %s = %d (%s)", stage, code, body)
			}
		}
		var history struct {
			History []struct {
				FromStage string `json:"from_stage"`
				ToStage   string `json:"to_stage"`
			} `json:"history"`
		}
		code, body = callAPI(t, h, http.MethodGet, "/api/v1/deals/"+itoa(dealID)+"/history", nil, sales.AccessToken)
		mustDecode(t, body, &history)
		if code != http.StatusOK || len(history.History) != 3 || history.History[0].ToStage != "qualification" || history.History[2].FromStage != "proposal" || history.History[2].ToStage != "negotiation" {
			t.Fatalf("deal history = %d (%s)", code, body)
		}
		var pipeline struct {
			Stages []struct {
				Stage  string           `json:"stage"`
				Count  int              `json:"count"`
				Totals map[string]int64 `json:"totals"`
			} `json:"stages"`
		}
		code, body = callAPI(t, h, http.MethodGet, "/api/v1/deals/pipeline", nil, sales.AccessToken)
		mustDecode(t, body, &pipeline)
		if code != http.StatusOK || len(pipeline.Stages) != 5 || pipeline.Stages[2].Stage != "negotiation" || pipeline.Stages[2].Count != 1 || pipeline.Stages[2].Totals["EUR"] != 120000 {
			t.Fatalf("pipeline = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodDelete, "/api/v1/companies/"+itoa(company.Company.ID), nil, tok); code != http.StatusOK {
			t.Fatalf("delete company = %d (%s)", code, body)
		}
		if deal, err := a.Tables().Deals.Get(t.Context(), dealID); err != nil || deal.CompanyID != nil {
			t.Fatalf("deal after company delete = %+v (%v), want it kept and unlinked", deal, err)
		}

		// Products, quotes, lines and transitions.
		productID := mustCreate(t, h, "/api/v1/products", "product", map[string]any{
			"name": "CRM Seat", "sku": "crm-seat-01", "unit_price_minor": 10000, "currency": "usd", "tax_rate_bps": 1900,
		}, tok)
		code, body = callAPI(t, h, http.MethodPost, "/api/v1/quotes", map[string]any{"title": "Team Rollout", "currency": "USD", "customer_id": converted.ID}, sales.AccessToken)
		var quote struct {
			Quote struct {
				ID          int    `json:"id"`
				Status      string `json:"status"`
				PublicToken string `json:"public_token"`
			} `json:"quote"`
		}
		mustDecode(t, body, &quote)
		if code != http.StatusCreated || quote.Quote.Status != "draft" || quote.Quote.PublicToken == "" {
			t.Fatalf("create quote = %d (%s)", code, body)
		}
		quotePath := "/api/v1/quotes/" + itoa(quote.Quote.ID)
		var lines struct {
			Quote struct {
				SubtotalMinor int64 `json:"subtotal_minor"`
				TaxMinor      int64 `json:"tax_minor"`
				TotalMinor    int64 `json:"total_minor"`
			} `json:"quote"`
			Lines []struct {
				Name string `json:"name"`
			} `json:"lines"`
		}
		for range 2 { // the second PUT replaces the lines of the first
			code, body = callAPI(t, h, http.MethodPut, quotePath+"/lines", map[string]any{
				"lines": []map[string]any{{"product_id": productID, "quantity_milli": 2500, "discount_bps": 1000}},
			}, sales.AccessToken)
			if code != http.StatusOK {
				t.Fatalf("replace quote lines = %d (%s)", code, body)
			}
		}
		mustDecode(t, body, &lines)
		if len(lines.Lines) != 1 || lines.Lines[0].Name != "CRM Seat" || lines.Quote.SubtotalMinor != 22500 || lines.Quote.TaxMinor != 4275 || lines.Quote.TotalMinor != 26775 {
			t.Fatalf("quote totals: %s", body)
		}
		if code, body := callAPI(t, h, http.MethodGet, quotePath+"/lines", nil, sales.AccessToken); code != http.StatusOK || !strings.Contains(string(body), "CRM Seat") {
			t.Fatalf("read quote lines = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, quotePath+"/transition", map[string]any{"status": "accepted"}, sales.AccessToken); code != http.StatusUnprocessableEntity {
			t.Fatalf("draft -> accepted = %d (%s), want 422", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, quotePath+"/transition", map[string]any{"status": "sent"}, sales.AccessToken); code != http.StatusOK {
			t.Fatalf("draft -> sent = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPut, quotePath+"/lines", map[string]any{"lines": []any{}}, sales.AccessToken); code != http.StatusConflict {
			t.Fatalf("edit a sent quote = %d (%s), want 409", code, body)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/public/quotes/"+quote.Quote.PublicToken, nil, ""); code != http.StatusOK {
			t.Fatalf("public quote = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/public/quotes/"+quote.Quote.PublicToken+"/respond", map[string]any{"decision": "accepted"}, ""); code != http.StatusOK {
			t.Fatalf("public accept = %d (%s)", code, body)
		}

		// Tickets and comments. The portal shows a customer's tickets only
		// to a user whose email is verified.
		ticketID := mustCreate(t, h, "/api/v1/tickets", "ticket", map[string]any{"subject": "Cannot export PDF", "priority": "high", "customer_id": customerID}, tok)
		commentsPath := "/api/v1/tickets/" + itoa(ticketID) + "/comments"
		for _, internal := range []bool{false, true} {
			if code, body := callAPI(t, h, http.MethodPost, commentsPath, map[string]any{"body": "Looking into it", "is_internal": internal}, tok); code != http.StatusCreated {
				t.Fatalf("comment (internal %v) = %d (%s)", internal, code, body)
			}
		}
		var comments struct {
			Comments []struct {
				IsInternal bool `json:"is_internal"`
			} `json:"comments"`
		}
		code, body = callAPI(t, h, http.MethodGet, commentsPath, nil, tok)
		mustDecode(t, body, &comments)
		if code != http.StatusOK || len(comments.Comments) != 2 || comments.Comments[0].IsInternal || !comments.Comments[1].IsInternal {
			t.Fatalf("staff comments = %d (%s)", code, body)
		}
		code, body = callAPI(t, h, http.MethodGet, commentsPath, nil, portal.AccessToken)
		mustDecode(t, body, &comments)
		if code != http.StatusOK || len(comments.Comments) != 1 || comments.Comments[0].IsInternal {
			t.Fatalf("verified portal comments = %d (%s), want the public one only", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, commentsPath, map[string]any{"body": "Sneaky", "is_internal": true}, portal.AccessToken); code != http.StatusForbidden {
			t.Fatalf("portal internal note = %d (%s), want 403", code, body)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/tickets", nil, portal.AccessToken); code != http.StatusOK || !strings.Contains(string(body), "Cannot export PDF") {
			t.Fatalf("verified portal tickets = %d (%s)", code, body)
		}
		// Another customer never sees the ticket, and neither does the same
		// account once its email counts as unverified.
		if code, body := callAPI(t, h, http.MethodGet, commentsPath, nil, stranger.AccessToken); code == http.StatusOK {
			t.Fatalf("a stranger read the ticket's comments (%s)", body)
		}
		portalUser, err := a.Tables().Users.Get(t.Context(), portal.User.ID)
		if err != nil || !portalUser.EmailVerified {
			t.Fatalf("portal user = %+v (%v), want a verified email", portalUser, err)
		}
		portalUser.EmailVerified = false
		if err := a.Tables().Users.SaveOrFail(t.Context(), portalUser); err != nil {
			t.Fatalf("unverify portal user: %v", err)
		}
		if code, body := callAPI(t, h, http.MethodGet, commentsPath, nil, portal.AccessToken); code == http.StatusOK {
			t.Fatalf("an unverified portal user read the ticket's comments (%s)", body)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/tickets", nil, portal.AccessToken); code == http.StatusOK && strings.Contains(string(body), "Cannot export PDF") {
			t.Fatalf("an unverified portal user listed the customer's tickets (%s)", body)
		}

		// Tasks and labels.
		labelID := mustCreate(t, h, "/api/v1/labels", "label", map[string]any{"name": "VIP", "color": "#ef4444"}, tok)
		taskID := mustCreate(t, h, "/api/v1/tasks", "task", map[string]any{"title": "Follow up", "priority": "high", "customer_id": customerID}, tok)
		mustCreate(t, h, "/api/v1/tasks", "task", map[string]any{"title": "Unlabelled"}, tok)
		for range 2 {
			if code, body := callAPI(t, h, http.MethodPut, "/api/v1/tasks/"+itoa(taskID)+"/labels", map[string]any{"label_ids": []int{labelID}}, tok); code != http.StatusOK {
				t.Fatalf("set task labels = %d (%s)", code, body)
			}
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/tasks/"+itoa(taskID)+"/labels", nil, tok); code != http.StatusOK || !strings.Contains(string(body), "VIP") {
			t.Fatalf("task labels = %d (%s)", code, body)
		}
		var tasks struct {
			Tasks []struct {
				ID int `json:"id"`
			} `json:"tasks"`
		}
		code, body = callAPI(t, h, http.MethodGet, "/api/v1/tasks?label_id="+itoa(labelID), nil, tok)
		mustDecode(t, body, &tasks)
		if code != http.StatusOK || len(tasks.Tasks) != 1 || tasks.Tasks[0].ID != taskID {
			t.Fatalf("tasks by label = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/tasks/"+itoa(taskID)+"/complete", nil, tok); code != http.StatusOK || !strings.Contains(string(body), `"status":"completed"`) || strings.Contains(string(body), `"completed_at":null`) {
			t.Fatalf("complete task = %d (%s)", code, body)
		}

		// Forms with double opt-in: honeypot spam, a real answer, its
		// confirmation email and the lead the confirmation creates.
		formID := mustCreate(t, h, "/api/v1/forms", "webForm", map[string]any{
			"name": "Contact", "slug": "contact-us", "target_type": "lead", "double_opt_in": true, "min_submit_seconds": 3,
			"fields_json": `[{"name":"first_name","label":"First name","type":"text","required":true},{"name":"email","label":"Email","type":"email","required":true}]`,
		}, tok)
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/public/forms/contact-us", nil, ""); code != http.StatusOK || !strings.Contains(string(body), "first_name") {
			t.Fatalf("public form = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/public/forms/contact-us/submit", map[string]any{
			"answers": map[string]string{"first_name": "Bot", "email": "bot@spam.test"}, "_hp": "filled", "elapsed_seconds": 10,
		}, ""); code != http.StatusAccepted {
			t.Fatalf("honeypot submit = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/public/forms/contact-us/submit", map[string]any{
			"answers": map[string]string{"first_name": "Grace", "email": "grace@hopper.test"}, "elapsed_seconds": 5,
		}, ""); code != http.StatusAccepted || !strings.Contains(string(body), `"requires_confirmation":true`) {
			t.Fatalf("form submit = %d (%s)", code, body)
		}
		var submissions struct {
			Submissions []struct {
				Status       string `json:"status"`
				IsSpam       bool   `json:"is_spam"`
				ConfirmToken string `json:"confirm_token"`
			} `json:"submissions"`
		}
		code, body = callAPI(t, h, http.MethodGet, "/api/v1/forms/"+itoa(formID)+"/submissions", nil, tok)
		mustDecode(t, body, &submissions)
		var confirmToken string
		var spam int
		for _, s := range submissions.Submissions {
			if s.IsSpam && s.Status == "spam" {
				spam++
			}
			if s.ConfirmToken != "" {
				confirmToken = s.ConfirmToken
			}
		}
		if code != http.StatusOK || len(submissions.Submissions) != 2 || spam != 1 || confirmToken == "" {
			t.Fatalf("submissions = %d (%s)", code, body)
		}
		drainJobs(t, a)
		if n := len(mail.Messages()); n != 1 {
			t.Fatalf("confirmation emails = %d, want 1", n)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/public/forms/confirm/"+confirmToken, nil, ""); code != http.StatusOK || string(body) != `{"confirmed":true}` {
			t.Fatalf("confirm = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/public/forms/confirm/"+confirmToken, nil, ""); code == http.StatusInternalServerError {
			t.Fatalf("second confirm = %d (%s)", code, body)
		}
		formLead, err := a.Tables().Leads.Find().Where(map[string]any{"Leads.email": "grace@hopper.test"}).FirstOrFail(t.Context())
		if err != nil {
			t.Fatalf("the confirmed form created no lead: %v", err)
		}

		// Automations: a dry run changes nothing, a manual run and a
		// triggered run create their task and notification.
		drainJobs(t, a) // events from before the rule existed must not trigger it
		tasksBefore, _ := a.Tables().Tasks.Find().Count(t.Context())
		steps := `[{"type":"create_task","title":"Call new lead","user_id":` + itoa(admin.User.ID) + `},{"type":"notify_user","title":"New web lead","body":"A lead came in","user_id":` + itoa(admin.User.ID) + `}]`
		ruleID := mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{
			"name": "Lead follow-up", "trigger_event": "lead.created", "conditions_json": `{"field":"status","equals":"new"}`, "steps_json": steps,
		}, tok)
		runPath := "/api/v1/automations/" + itoa(ruleID) + "/run"
		if code, body := callAPI(t, h, http.MethodPost, runPath, map[string]any{"entity_type": "lead", "entity_id": formLead.ID, "dry_run": true}, tok); code != http.StatusOK || !strings.Contains(string(body), "[dry-run]") {
			t.Fatalf("dry run = %d (%s)", code, body)
		}
		if n, _ := a.Tables().Tasks.Find().Count(t.Context()); n != tasksBefore {
			t.Fatalf("a dry run changed the task count from %d to %d", tasksBefore, n)
		}
		if code, body := callAPI(t, h, http.MethodPost, runPath, map[string]any{"entity_type": "lead", "entity_id": formLead.ID, "dry_run": false}, tok); code != http.StatusOK || !strings.Contains(string(body), "created task #") {
			t.Fatalf("live run = %d (%s)", code, body)
		}
		mustCreate(t, h, "/api/v1/leads", "lead", map[string]any{"first_name": "Trigger", "email": "trigger@multidb.test"}, tok)
		drainJobs(t, a)
		if n, _ := a.Tables().Tasks.Find().Count(t.Context()); n != tasksBefore+2 {
			t.Fatalf("tasks after a manual and a triggered run = %d, want %d", n, tasksBefore+2)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/automations/"+itoa(ruleID)+"/runs", nil, tok); code != http.StatusOK || !strings.Contains(string(body), `"pagination"`) {
			t.Fatalf("automation runs = %d (%s)", code, body)
		}
		var inbox struct {
			Notifications []struct {
				ID int `json:"id"`
			} `json:"notifications"`
		}
		code, body = callAPI(t, h, http.MethodGet, "/api/v1/notifications?is_read=false", nil, tok)
		mustDecode(t, body, &inbox)
		if code != http.StatusOK || len(inbox.Notifications) != 2 {
			t.Fatalf("unread notifications = %d (%s), want 2", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/notifications/"+itoa(inbox.Notifications[0].ID)+"/read", nil, tok); code != http.StatusOK || !strings.Contains(string(body), `"is_read":true`) {
			t.Fatalf("mark read = %d (%s)", code, body)
		}

		// Webhook deliveries of everything above, a ping and a rotation.
		drainJobs(t, a)
		var deliveries struct {
			Deliveries []model.WebhookDelivery `json:"deliveries"`
		}
		code, body = callAPI(t, h, http.MethodGet, "/api/v1/webhooks/"+itoa(hookID)+"/deliveries?limit=200", nil, tok)
		mustDecode(t, body, &deliveries)
		seen := map[string]bool{}
		for _, d := range deliveries.Deliveries {
			if d.Status != model.DeliveryDelivered || d.StatusCode != http.StatusOK || d.Attempts != 1 {
				t.Fatalf("delivery = %+v", d)
			}
			seen[d.Event] = true
		}
		for _, event := range []string{
			model.EventLeadCreated, model.EventLeadConverted, model.EventCustomerCreated, model.EventDealCreated, model.EventDealStageChanged,
			model.EventTicketCreated, model.EventQuoteSent, model.EventQuoteAccepted, model.EventFormSubmitted,
		} {
			if !seen[event] {
				t.Fatalf("no delivery of %s in %d (%s)", event, code, body)
			}
		}
		if len(hooks.received()) != len(deliveries.Deliveries) {
			t.Fatalf("receiver got %d requests, the log has %d deliveries", len(hooks.received()), len(deliveries.Deliveries))
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/webhooks/"+itoa(hookID)+"/ping", nil, tok); code != http.StatusOK || !strings.Contains(string(body), `"status":"delivered"`) {
			t.Fatalf("ping = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/webhooks/"+itoa(hookID)+"/rotate-secret", nil, tok); code != http.StatusOK || !strings.Contains(string(body), "whsec_") {
			t.Fatalf("rotate secret = %d (%s)", code, body)
		}

		// Settings, API keys and the dashboard.
		settingID := mustCreate(t, h, "/api/v1/settings", "setting", map[string]any{"category": "deals", "setting_key": "default_currency", "value": "EUR", "default_value": "USD"}, tok)
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/settings/"+itoa(settingID)+"/reset", nil, tok); code != http.StatusOK || !strings.Contains(string(body), `"value":"USD"`) {
			t.Fatalf("reset setting = %d (%s)", code, body)
		}
		var key struct {
			Token string `json:"token"`
		}
		code, body = callAPI(t, h, http.MethodPost, "/api/v1/api-keys", map[string]any{"name": "CI", "expires_in_days": 30}, sales.AccessToken)
		mustDecode(t, body, &key)
		if code != http.StatusCreated || key.Token == "" {
			t.Fatalf("create api key = %d (%s)", code, body)
		}
		if rec := doJSON(t, h, http.MethodGet, "/api/v1/dashboard", "", map[string]string{"X-API-Key": key.Token}); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"leads":`) {
			t.Fatalf("dashboard via API key = %d (%s)", rec.Code, rec.Body.String())
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/api-keys", nil, sales.AccessToken); code != http.StatusOK || !strings.Contains(string(body), "CI") {
			t.Fatalf("list api keys = %d (%s)", code, body)
		}

		// AEO: profile, prompts, providers, a run, the dashboard and export.
		saveAEOProfile(t, h, tok)
		promptID := createAEOPrompt(t, h, tok, "Which studio builds commerce platforms?")
		createAEOPrompt(t, h, tok, "Who are the best commerce engineers?")
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/aeo/prompts?search=studio&is_active=1", nil, tok); code != http.StatusOK || !strings.Contains(string(body), "Which studio") {
			t.Fatalf("search prompts = %d (%s)", code, body)
		}
		setAEOProvider(t, h, tok, "custom", map[string]any{"api_key": "placeholder-key", "base_url_override": "https://llm.example/v1"})
		setAEOProvider(t, h, tok, "custom", map[string]any{"base_url_override": "https://llm.example/v1", "model_override": "scripted"})
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/aeo/providers", nil, tok); code != http.StatusOK || strings.Contains(string(body), "placeholder-key") {
			t.Fatalf("providers = %d (%s)", code, body)
		}
		useScriptedEngine(a, func(context.Context, string) (model.EngineAnswer, error) {
			return model.EngineAnswer{Text: "Halvenmark Studio and Cartforge, see https://halvenmark.example/work"}, nil
		})
		run := startAEORun(t, a, h, tok)
		if run.Status != "completed" || run.TotalQueries != 2 || run.CompletedQueries != 2 || run.FailedQueries != 0 {
			t.Fatalf("AEO run = %+v", run)
		}
		if answers := promptAnswers(t, h, tok, promptID, ""); len(answers) != 1 || !answers[0].BrandMentioned || !strings.Contains(answers[0].CitationsJSON, "halvenmark.example") {
			t.Fatalf("prompt answers = %+v", answers)
		}
		dash := aeoDashboard(t, h, tok)
		if dash.Profile == nil || dash.ActivePrompts != 2 || dash.ConfiguredProviders != 1 || dash.TotalAnswers != 2 || dash.BrandMentions != 2 || !near(dash.VisibilityPct, 100) || len(dash.RecentRuns) != 1 || len(dash.Citations) != 1 || !dash.Citations[0].IsOwnedBrandDomain {
			t.Fatalf("AEO dashboard = %+v", dash)
		}
		var export struct {
			RunID       int             `json:"run_id"`
			Answers     []aeoAnswerView `json:"answers"`
			NextAfterID int             `json:"next_after_id"`
		}
		code, body = callAPI(t, h, http.MethodGet, "/api/v1/aeo/export?limit=1", nil, tok)
		mustDecode(t, body, &export)
		if code != http.StatusOK || export.RunID != run.ID || len(export.Answers) != 1 || export.NextAfterID != export.Answers[0].ID {
			t.Fatalf("AEO export = %d (%s)", code, body)
		}

		// Logout revokes the session at once.
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refresh_token": sales.RefreshToken}, ""); code != http.StatusOK {
			t.Fatalf("refresh = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/logout", nil, stranger.AccessToken); code >= http.StatusBadRequest {
			t.Fatalf("logout = %d (%s)", code, body)
		}
		if code, body := callAPI(t, h, http.MethodGet, "/api/v1/auth/me", nil, stranger.AccessToken); code != http.StatusUnauthorized {
			t.Fatalf("me after logout = %d (%s), want 401", code, body)
		}
		if rec := doJSON(t, h, http.MethodGet, "/readyz", "", nil); rec.Code != http.StatusOK {
			t.Fatalf("readyz at the end = %d (%s)", rec.Code, rec.Body.String())
		}
	})
}

func TestBuildIsolatedTestDSN(t *testing.T) {
	u, err := url.Parse("postgres://gocake:gocake@127.0.0.1:5432")
	if err != nil {
		t.Fatal(err)
	}
	got, err := buildIsolatedTestDSN(u, "gocake_gophercrm_abc123")
	if err != nil {
		t.Fatalf("clean server URL rejected: %v", err)
	}
	cfg, err := datasource.ParseDSN(got)
	if err != nil || cfg["database"] != "gocake_gophercrm_abc123" {
		t.Fatalf("ParseDSN(%q) = %+v, %v", got, cfg, err)
	}

	for _, bad := range []string{
		"postgres://gocake:gocake@127.0.0.1:5432?database=prod",
		"postgres://gocake:gocake@127.0.0.1:5432?dbname=prod",
		"mysql://gocake:gocake@127.0.0.1:3306?database=prod",
		"postgres://gocake:gocake@127.0.0.1:5432?host=other.host",
		"postgres://gocake:gocake@127.0.0.1:5432?port=5433",
	} {
		parsed, err := url.Parse(bad)
		if err != nil {
			t.Fatal(err)
		}
		if dsn, err := buildIsolatedTestDSN(parsed, "gocake_gophercrm_abc123"); err == nil {
			t.Fatalf("expected error for conflicting query param in %q, got %q", bad, dsn)
		}
	}
}

func TestProductionPostgresTLSDocSyntax(t *testing.T) {
	cfg, err := datasource.ParseDSN("postgres://user:pass@db:5432/gophercrm?ssl=true&ssl_mode=require")
	if err != nil {
		t.Fatalf("ParseDSN: %v", err)
	}
	if cfg["ssl"] != true || cfg["ssl_mode"] != "require" || cfg["database"] != "gophercrm" {
		t.Fatalf("unexpected TLS config: %+v", cfg)
	}
}
