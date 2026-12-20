package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// Rules run by themselves when their trigger event happens: every step
// type works, conditions skip, and inactive rules stay quiet.
func TestAutomationRulesRunOnTheirTriggers(t *testing.T) {
	a, h := newTestApp(t)
	useLoopbackOutbound(t, a)
	admin := registerUser(t, h, "admin@rules.test", "Admin", "Secret!12345")
	rep := registerUser(t, h, "rep@rules.test", "Rep", "Secret!12345")
	tok := admin.AccessToken
	uid := itoa(rep.User.ID)

	leadRule := mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{
		"name": "New web leads", "trigger_event": model.EventLeadCreated,
		"conditions_json": `{"field":"source","equals":"web"}`,
		"steps_json": `[{"type":"assign_owner","user_id":` + uid + `},{"type":"create_task","title":"Call","body":"Within a day","user_id":` + uid +
			`},{"type":"notify_user","title":"New lead","body":"Check it","user_id":` + uid + `}]`,
	}, tok)
	mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{
		"name": "Paused", "trigger_event": model.EventLeadCreated, "is_active": false,
		"steps_json": `[{"type":"create_task","title":"Never"}]`,
	}, tok)
	dealRule := mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{
		"name": "Won deals", "trigger_event": model.EventDealStageChanged,
		"conditions_json": `{"field":"stage","equals":"won"}`,
		"steps_json":      `[{"type":"create_task"},{"type":"assign_owner","user_id":` + uid + `}]`,
	}, tok)
	ticketRule := mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{
		"name": "Urgent tickets", "trigger_event": model.EventTicketCreated,
		"conditions_json": `{"field":"priority","equals":"urgent"}`,
		"steps_json":      `[{"type":"assign_owner","user_id":` + uid + `},{"type":"create_task","title":"Triage"}]`,
	}, tok)
	dailyRule := mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{
		"name": "Daily digest", "trigger_event": model.EventSchedulerDaily,
		"steps_json": `[{"type":"notify_user","title":"Daily review","user_id":` + uid + `},{"type":"assign_owner","user_id":` + uid + `}]`,
	}, tok)

	webLead := mustCreate(t, h, "/api/v1/leads", "lead", map[string]any{"first_name": "Web", "source": "web"}, tok)
	mustCreate(t, h, "/api/v1/leads", "lead", map[string]any{"first_name": "Manual"}, tok)
	deal := mustCreate(t, h, "/api/v1/deals", "deal", map[string]any{"title": "Big"}, tok)
	for _, stage := range []string{"proposal", "won"} {
		if code, body := callAPI(t, h, http.MethodPut, "/api/v1/deals/"+itoa(deal), map[string]any{"stage": stage}, tok); code != http.StatusOK {
			t.Fatalf("deal -> %s = %d (%s)", stage, code, body)
		}
	}
	ticket := mustCreate(t, h, "/api/v1/tickets", "ticket", map[string]any{"subject": "Fire", "priority": "urgent"}, tok)
	drainJobs(t, a)

	tb := a.Tables()
	ctx := t.Context()
	runs := func(rule int) []model.AutomationRun {
		t.Helper()
		code, body := callAPI(t, h, http.MethodGet, "/api/v1/automations/"+itoa(rule)+"/runs", nil, tok)
		var out struct {
			Runs []model.AutomationRun `json:"runs"`
		}
		mustDecode(t, body, &out)
		if code != http.StatusOK {
			t.Fatalf("runs = %d (%s)", code, body)
		}
		return out.Runs
	}

	// Lead rule: one completed run (web lead) and one skipped (manual lead).
	lr := runs(leadRule)
	if len(lr) != 2 || lr[0].Status != model.RunSkipped || lr[1].Status != model.RunCompleted || lr[1].EntityID == nil || *lr[1].EntityID != webLead || lr[1].DryRun {
		t.Fatalf("lead rule runs = %+v", lr)
	}
	if !strings.Contains(lr[0].LogJSON, `condition source==\"web\" not met`) || !strings.Contains(lr[1].LogJSON, "assigned lead #") {
		t.Fatalf("lead rule logs = %s / %s", lr[0].LogJSON, lr[1].LogJSON)
	}
	if l, _ := tb.Leads.Get(ctx, webLead); l.OwnerID == nil || *l.OwnerID != rep.User.ID {
		t.Fatalf("web lead owner = %v", l.OwnerID)
	}
	task, err := tb.Tasks.Find().Where(map[string]any{"Tasks.title": "Call"}).FirstOrFail(ctx)
	if err != nil || task.LeadID == nil || *task.LeadID != webLead || task.AssignedToID == nil || *task.AssignedToID != rep.User.ID || task.Description != "Within a day" {
		t.Fatalf("task = %+v err %v", task, err)
	}
	if n, _ := tb.Tasks.Find().Where(map[string]any{"Tasks.title": "Never"}).Count(ctx); n != 0 {
		t.Fatal("an inactive rule ran")
	}

	// Deal rule: skipped at proposal, completed at won, with the default task title.
	dr := runs(dealRule)
	if len(dr) != 2 || dr[0].Status != model.RunCompleted || dr[1].Status != model.RunSkipped {
		t.Fatalf("deal rule runs = %+v", dr)
	}
	dealTask, err := tb.Tasks.Find().Where(map[string]any{"Tasks.title": "Follow up on deal"}).FirstOrFail(ctx)
	if err != nil || dealTask.DealID == nil || *dealTask.DealID != deal {
		t.Fatalf("deal task = %+v err %v", dealTask, err)
	}
	if d, _ := tb.Deals.Get(ctx, deal); d.OwnerID == nil || *d.OwnerID != rep.User.ID {
		t.Fatalf("deal owner = %v", d.OwnerID)
	}

	// Ticket rule: the assignee is set; a ticket task links to no lead or deal.
	if tr := runs(ticketRule); len(tr) != 1 || tr[0].Status != model.RunCompleted {
		t.Fatalf("ticket rule runs = %+v", tr)
	}
	if tk, _ := tb.Tickets.Get(ctx, ticket); tk.AssignedToID == nil || *tk.AssignedToID != rep.User.ID {
		t.Fatalf("ticket assignee = %v", tk.AssignedToID)
	}
	if n, _ := tb.Notifications.Find().Where(map[string]any{"Notifications.user_id": rep.User.ID}).Count(ctx); n != 1 {
		t.Fatalf("notifications = %d, want 1", n)
	}

	// The daily schedule job runs the schedule rules, which have no record.
	queue, err := tb.Queue()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Enqueue(ctx, model.JobAutomationDaily, struct{}{}); err != nil {
		t.Fatal(err)
	}
	drainJobs(t, a)
	sr := runs(dailyRule)
	if len(sr) != 1 || sr[0].EntityType != model.AutomationEntitySchedule || sr[0].EntityID != nil || !strings.Contains(sr[0].LogJSON, "assign_owner needs a record") {
		t.Fatalf("daily rule runs = %+v", sr)
	}
	if n, _ := tb.Notifications.Find().Where(map[string]any{"Notifications.title": "Daily review"}).Count(ctx); n != 1 {
		t.Fatalf("daily notifications = %d", n)
	}
}

// Manual runs: dry run writes nothing but the run, bad input is refused,
// and a rule is validated when it is saved.
func TestAutomationManualRunsAndValidation(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@manual.test", "Admin", "Secret!12345")
	tok := admin.AccessToken
	uid := itoa(admin.User.ID)
	lead := mustCreate(t, h, "/api/v1/leads", "lead", map[string]any{"first_name": "Grace"}, tok)
	rule := mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{
		"name": "Follow up", "trigger_event": model.EventLeadCreated,
		"steps_json": `[{"type":"create_task","title":"Call"},{"type":"assign_owner","user_id":` + uid + `},{"type":"notify_user","title":"Hi","user_id":` + uid + `}]`,
	}, tok)
	run := func(payload map[string]any) (int, string) {
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/automations/"+itoa(rule)+"/run", payload, tok)
		return code, string(body)
	}

	code, body := run(map[string]any{"entity_type": "lead", "entity_id": lead, "dry_run": true})
	if code != http.StatusOK || strings.Count(body, "[dry-run]") != 3 {
		t.Fatalf("dry run = %d (%s)", code, body)
	}
	tb := a.Tables()
	if n, _ := tb.Tasks.Find().Count(t.Context()); n != 0 {
		t.Fatalf("dry run created %d tasks", n)
	}
	if n, _ := tb.Notifications.Find().Count(t.Context()); n != 0 {
		t.Fatalf("dry run created %d notifications", n)
	}
	if code, body = run(map[string]any{"entity_type": "lead", "entity_id": lead}); code != http.StatusOK || !strings.Contains(body, "created task #") {
		t.Fatalf("live run = %d (%s)", code, body)
	}
	if code, body = run(map[string]any{"entity_type": "invoice", "entity_id": 1}); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown entity type = %d (%s)", code, body)
	}
	for _, typ := range []string{"lead", "deal", "ticket"} {
		if code, body = run(map[string]any{"entity_type": typ, "entity_id": 99999}); code != http.StatusNotFound {
			t.Fatalf("missing %s = %d (%s)", typ, code, body)
		}
	}
	if code, body = run(map[string]any{"entity_type": "lead", "entity_id": lead, "extra": true}); code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d (%s)", code, body)
	}
	if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/automations/99999/run", map[string]any{"entity_type": "lead", "entity_id": lead}, tok); code != http.StatusNotFound {
		t.Fatalf("run of a missing rule = %d", code)
	}
	if code, _ := callAPI(t, h, http.MethodGet, "/api/v1/automations/99999/runs", nil, tok); code != http.StatusNotFound {
		t.Fatalf("runs of a missing rule = %d", code)
	}
	// A failed run leaves no half-done work behind: the task of step 1 is rolled back.
	failing := mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{
		"name": "Breaks", "trigger_event": model.EventLeadCreated,
		"steps_json": `[{"type":"create_task","title":"Rolled back"},{"type":"notify_user","title":"x","user_id":` + uid + `}]`,
	}, tok)
	// A step that cannot be performed any more: its user is gone.
	conn, err := tb.Users.Connection()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Execute(t.Context(), "UPDATE automation_rules SET steps_json = ? WHERE id = ?",
		`[{"type":"create_task","title":"Rolled back"},{"type":"notify_user","title":"x","user_id":99999}]`, failing); err != nil {
		t.Fatal(err)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/automations/"+itoa(failing)+"/run", map[string]any{"entity_type": "lead", "entity_id": lead}, tok); code < 400 {
		t.Fatalf("run with a step that fails = %d (%s)", code, body)
	}
	if n, _ := tb.Tasks.Find().Where(map[string]any{"Tasks.title": "Rolled back"}).Count(t.Context()); n != 0 {
		t.Fatal("a failed run kept the task of an earlier step")
	}

	for name, payload := range map[string]map[string]any{
		"unknown trigger":     {"name": "x", "trigger_event": "lead.exploded"},
		"steps not a list":    {"name": "x", "trigger_event": model.EventLeadCreated, "steps_json": `{}`},
		"unknown step":        {"name": "x", "trigger_event": model.EventLeadCreated, "steps_json": `[{"type":"send_fax"}]`},
		"notify without user": {"name": "x", "trigger_event": model.EventLeadCreated, "steps_json": `[{"type":"notify_user","title":"t"}]`},
		"notify untitled":     {"name": "x", "trigger_event": model.EventLeadCreated, "steps_json": `[{"type":"notify_user","user_id":1}]`},
		"assign without user": {"name": "x", "trigger_event": model.EventLeadCreated, "steps_json": `[{"type":"assign_owner"}]`},
		"condition not json":  {"name": "x", "trigger_event": model.EventLeadCreated, "conditions_json": `status=new`},
		"condition unknown":   {"name": "x", "trigger_event": model.EventLeadCreated, "conditions_json": `{"op":"gt"}`},
	} {
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/automations", payload, tok); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: create rule = %d (%s)", name, code, body)
		}
	}
}

func formFields() string {
	return `[{"name":"first_name","label":"First name","type":"text","required":true,"max_length":40},` +
		`{"name":"email","label":"Email","type":"email","required":true},` +
		`{"name":"topic","label":"Topic","type":"select","options":["sales","support"]},` +
		`{"name":"notes","label":"Message","type":"textarea"},{"name":"terms","label":"I agree","type":"checkbox","required":true}]`
}

// A public submission is checked against the form's own fields; spam is
// absorbed; an accepted one becomes a lead or a ticket and raises events.
func TestPublicFormValidationSpamAndTargets(t *testing.T) {
	a, h := newTestApp(t)
	recv := newHookReceiver(t)
	useLoopbackOutbound(t, a, recv.Server)
	admin := registerUser(t, h, "admin@forms.test", "Admin", "Secret!12345")
	tok := admin.AccessToken
	mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Forms", "url": recv.URL, "events_json": `["form.submitted","lead.created","ticket.created"]`}, tok)
	formID := mustCreate(t, h, "/api/v1/forms", "webForm", map[string]any{
		"name": "Contact", "slug": "Contact-Us", "fields_json": formFields(), "min_submit_seconds": 2,
		"allowed_origins": "https://www.example.com, https://example.com",
	}, tok)
	mustCreate(t, h, "/api/v1/forms", "webForm", map[string]any{
		"name": "Support", "slug": "support", "target_type": "ticket", "min_submit_seconds": 0,
		"fields_json": `[{"name":"subject","label":"Subject","type":"text"},{"name":"details","label":"Details","type":"textarea","required":true}]`,
	}, tok)
	submit := func(slug string, payload map[string]any, origin string) (int, string) {
		t.Helper()
		b, _ := jsonBody(payload)
		hdr := map[string]string{}
		if origin != "" {
			hdr["Origin"] = origin
		}
		rec := doJSON(t, h, http.MethodPost, "/api/v1/public/forms/"+slug+"/submit", b, hdr)
		return rec.Code, rec.Body.String()
	}

	// The public schema is served without internal settings.
	code, body := callAPI(t, h, http.MethodGet, "/api/v1/public/forms/contact-us", nil, "")
	if code != http.StatusOK || !strings.Contains(string(body), `\"name\":\"topic\"`) || strings.Contains(string(body), "allowed_origins") || strings.Contains(string(body), "owner_id") {
		t.Fatalf("public form = %d (%s)", code, body)
	}
	if code, _ := callAPI(t, h, http.MethodGet, "/api/v1/public/forms/nope", nil, ""); code != http.StatusNotFound {
		t.Fatalf("missing public form = %d", code)
	}

	// Field rules.
	code, resp := submit("contact-us", map[string]any{"elapsed_seconds": 9, "answers": map[string]string{
		"first_name": strings.Repeat("x", 41), "email": "not-an-email", "topic": "billing",
	}}, "")
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid submission = %d (%s)", code, resp)
	}
	code, resp = submit("contact-us", map[string]any{"elapsed_seconds": 9, "answers": map[string]string{"notes": "hi"}}, "")
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("missing required answers = %d (%s)", code, resp)
	}
	// Origin allowlist.
	ok := map[string]any{"elapsed_seconds": 9, "answers": map[string]string{
		"first_name": " Ada ", "email": "ada@lovelace.test", "topic": "sales", "notes": "Hello", "is_admin": "true", "terms": "true",
	}}
	unticked := map[string]any{"elapsed_seconds": 9, "answers": map[string]string{"first_name": "Ada", "email": "ada@lovelace.test", "terms": "false"}}
	if code, resp = submit("contact-us", unticked, ""); code != http.StatusUnprocessableEntity || !strings.Contains(resp, `"terms"`) {
		t.Fatalf("required checkbox left unticked = %d (%s)", code, resp)
	}
	if code, resp = submit("contact-us", ok, "https://evil.example"); code != http.StatusForbidden {
		t.Fatalf("foreign origin = %d (%s)", code, resp)
	}
	// Spam: honeypot, and too fast. Same answer as a real submission, no lead.
	for _, spam := range []map[string]any{
		{"elapsed_seconds": 9, "_hp": "x", "answers": map[string]string{"first_name": "Bot"}},
		{"elapsed_seconds": 1, "answers": map[string]string{"first_name": "Fast", "email": "f@a.test"}},
	} {
		if code, resp = submit("contact-us", spam, ""); code != http.StatusAccepted || resp != `{"accepted":true}` {
			t.Fatalf("spam = %d (%s)", code, resp)
		}
	}
	if n, _ := a.Tables().Leads.Find().Count(t.Context()); n != 0 {
		t.Fatalf("spam or invalid input created %d leads", n)
	}

	// A real submission from an allowed origin creates the lead; unknown answers are dropped.
	if code, resp = submit("contact-us", ok, "https://EXAMPLE.com"); code != http.StatusAccepted || resp != `{"accepted":true}` {
		t.Fatalf("submission = %d (%s)", code, resp)
	}
	lead, err := a.Tables().Leads.Find().FirstOrFail(t.Context())
	if err != nil || lead.FirstName != "Ada" || lead.Email != "ada@lovelace.test" || lead.Source != "web_form:contact-us" ||
		strings.Contains(lead.Notes, "is_admin") || lead.OwnerID == nil || *lead.OwnerID != admin.User.ID {
		t.Fatalf("lead = %+v err %v", lead, err)
	}

	// Ticket target, with and without a subject; no email needed without opt-in.
	if code, resp = submit("support", map[string]any{"answers": map[string]string{"subject": "Printer", "details": "On fire"}}, ""); code != http.StatusAccepted {
		t.Fatalf("ticket submission = %d (%s)", code, resp)
	}
	if code, resp = submit("support", map[string]any{"answers": map[string]string{"details": "No subject"}}, ""); code != http.StatusAccepted {
		t.Fatalf("ticket submission = %d (%s)", code, resp)
	}
	subjects := map[string]bool{}
	tickets, _ := a.Tables().Tickets.Find().All(t.Context())
	for _, tk := range tickets {
		subjects[tk.Subject] = true
	}
	if len(tickets) != 2 || !subjects["Printer"] || !subjects["Support request via Support"] {
		t.Fatalf("tickets = %v", subjects)
	}

	code, body = callAPI(t, h, http.MethodGet, "/api/v1/forms/"+itoa(formID)+"/submissions", nil, tok)
	if code != http.StatusOK || strings.Count(string(body), `"status":"spam"`) != 2 || strings.Count(string(body), `"status":"accepted"`) != 1 {
		t.Fatalf("submissions = %d (%s)", code, body)
	}
	if code, _ := callAPI(t, h, http.MethodGet, "/api/v1/forms/99999/submissions", nil, tok); code != http.StatusNotFound {
		t.Fatalf("submissions of a missing form = %d", code)
	}

	drainJobs(t, a)
	counts := map[string]int{}
	for _, e := range recv.events() {
		counts[e]++
	}
	if counts[model.EventFormSubmitted] != 3 || counts[model.EventLeadCreated] != 1 || counts[model.EventTicketCreated] != 2 {
		t.Fatalf("events = %v", counts)
	}

	// Form definitions are validated.
	for name, fields := range map[string]string{
		"not a list":     `{}`,
		"no name":        `[{"label":"X","type":"text"}]`,
		"duplicate name": `[{"name":"a","type":"text"},{"name":"a","type":"text"}]`,
		"unknown type":   `[{"name":"a","type":"file"}]`,
		"negative max":   `[{"name":"a","type":"text","max_length":-1}]`,
	} {
		if code, body := callAPI(t, h, http.MethodPost, "/api/v1/forms", map[string]any{"name": "Bad", "slug": "bad", "fields_json": fields}, tok); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: create form = %d (%s)", name, code, body)
		}
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/forms", map[string]any{"name": "Dup", "slug": "contact-us"}, tok); code != http.StatusUnprocessableEntity {
		t.Errorf("duplicate slug = %d (%s)", code, body)
	}
}

// Double opt-in: the visitor gets an email with a confirmation link, and
// the lead exists only after the link is used, once.
func TestPublicFormDoubleOptInByEmail(t *testing.T) {
	a, h := newTestApp(t)
	mem := useLoopbackOutbound(t, a)
	a.Tables().Outbound.PublicBaseURL = "https://crm.example.com/"
	a.Tables().Outbound.MailFrom = "crm@example.com"
	admin := registerUser(t, h, "admin@optin.test", "Admin", "Secret!12345")
	mustCreate(t, h, "/api/v1/forms", "webForm", map[string]any{
		"name": "Newsletter", "slug": "news", "double_opt_in": true, "min_submit_seconds": 0,
		"fields_json": `[{"name":"first_name","label":"Name","type":"text"},{"name":"email","label":"Email","type":"email"}]`,
	}, admin.AccessToken)
	submit := func(answers map[string]string) (int, string) {
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/public/forms/news/submit", map[string]any{"answers": answers}, "")
		return code, string(body)
	}

	// Opt-in needs an address to write to, even when the field is optional.
	if code, body := submit(map[string]string{"first_name": "NoMail"}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "email") {
		t.Fatalf("opt-in without email = %d (%s)", code, body)
	}
	code, body := submit(map[string]string{"first_name": "Grace", "email": "grace@hopper.test"})
	if code != http.StatusAccepted || body != `{"accepted":true,"requires_confirmation":true}` {
		t.Fatalf("opt-in submission = %d (%s)", code, body)
	}
	if n, _ := a.Tables().Leads.Find().Count(t.Context()); n != 0 {
		t.Fatal("the lead was created before the confirmation")
	}
	mem.AssertNotSent(t)
	drainJobs(t, a)
	mem.AssertCount(t, 1)
	mem.AssertSentTo(t, "grace@hopper.test")
	mem.AssertSentFrom(t, "crm@example.com")
	mem.AssertSubjectContains(t, "Newsletter")

	sub, err := a.Tables().WebForms.Submissions.Find().FirstOrFail(t.Context())
	if err != nil || sub.Status != model.SubmissionPendingConfirm || len(sub.ConfirmToken) != 32 {
		t.Fatalf("submission = %+v err %v", sub, err)
	}
	mem.AssertBodyContains(t, "https://crm.example.com/public/forms/confirm/"+sub.ConfirmToken)

	if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/public/forms/confirm/wrong", nil, ""); code != http.StatusNotFound {
		t.Fatalf("wrong token = %d", code)
	}
	code2, body2 := callAPI(t, h, http.MethodPost, "/api/v1/public/forms/confirm/"+sub.ConfirmToken, nil, "")
	if code2 != http.StatusOK || string(body2) != `{"confirmed":true}` {
		t.Fatalf("confirm = %d (%s)", code2, body2)
	}
	lead, err := a.Tables().Leads.Find().FirstOrFail(t.Context())
	if err != nil || lead.Email != "grace@hopper.test" {
		t.Fatalf("lead = %+v err %v", lead, err)
	}
	if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/public/forms/confirm/"+sub.ConfirmToken, nil, ""); code != http.StatusNotFound {
		t.Fatalf("second use of the token = %d", code)
	}
}

// Sub-resources of a record follow the record's own-scope rule.
func TestSubResourcesFollowOwnerScope(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@scope.test", "Admin", "Secret!12345")
	other := registerUser(t, h, "other@scope.test", "Other", "Secret!12345")
	tok := admin.AccessToken
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/roles", map[string]any{
		"name":             "integrator",
		"permissions_json": `{"webhooks.index":"own","webhooks.view":"own","webhooks.edit":"own","automations.index":"own","automations.view":"own","automations.edit":"own","forms.index":"own","forms.view":"own"}`,
	}, tok)
	if code != http.StatusCreated {
		t.Fatalf("create role = %d (%s)", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(other.User.ID)+"/role", map[string]any{"role": "integrator"}, tok); code != http.StatusOK {
		t.Fatalf("assign role = %d (%s)", code, body)
	}
	hook := mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "Admin's", "url": "https://example.com/h"}, tok)
	rule := mustCreate(t, h, "/api/v1/automations", "automationRule", map[string]any{"name": "Admin's", "trigger_event": model.EventLeadCreated}, tok)
	form := mustCreate(t, h, "/api/v1/forms", "webForm", map[string]any{"name": "Admin's", "slug": "admins"}, tok)
	_ = a

	otherTok := other.AccessToken
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/webhooks/" + itoa(hook) + "/deliveries"},
		{http.MethodPost, "/api/v1/webhooks/" + itoa(hook) + "/ping"},
		{http.MethodPost, "/api/v1/webhooks/" + itoa(hook) + "/rotate-secret"},
		{http.MethodGet, "/api/v1/automations/" + itoa(rule) + "/runs"},
		{http.MethodGet, "/api/v1/forms/" + itoa(form) + "/submissions"},
	} {
		if code, body := callAPI(t, h, c.method, c.path, nil, otherTok); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("%s %s as a non-owner = %d (%s)", c.method, c.path, code, body)
		}
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/automations/"+itoa(rule)+"/run", map[string]any{"entity_type": "schedule"}, otherTok); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Errorf("run of another user's rule = %d (%s)", code, body)
	}
}

// `cake server` runs the worker: RunBackground processes queued jobs until
// its context ends, and BACKGROUND_JOBS=off leaves them alone.
func TestRunBackgroundProcessesJobs(t *testing.T) {
	a, h := newTestApp(t)
	recv := newHookReceiver(t)
	useLoopbackOutbound(t, a, recv.Server)
	admin := registerUser(t, h, "admin@bg.test", "Admin", "Secret!12345")
	mustCreate(t, h, "/api/v1/webhooks", "webhook", map[string]any{"name": "BG", "url": recv.URL, "events_json": `["ticket.created"]`}, admin.AccessToken)
	mustCreate(t, h, "/api/v1/tickets", "ticket", map[string]any{"subject": "Queued"}, admin.AccessToken)

	t.Setenv("BACKGROUND_JOBS", "off")
	if err := a.RunBackground(t.Context()); err != nil || len(recv.received()) != 0 {
		t.Fatalf("BACKGROUND_JOBS=off: err %v, %d requests", err, len(recv.received()))
	}

	t.Setenv("BACKGROUND_JOBS", "")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- a.RunBackground(ctx) }()
	for deadline := time.Now().Add(20 * time.Second); len(recv.received()) == 0 && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil && ctx.Err() == nil {
		t.Fatalf("RunBackground: %v", err)
	}
	if got := recv.events(); len(got) != 1 || got[0] != model.EventTicketCreated {
		t.Fatalf("the embedded worker delivered %v", got)
	}
}
