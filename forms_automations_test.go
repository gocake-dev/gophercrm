package app_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestWebFormsAndAutomationsEndToEnd(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@auto.test", "Admin", "Secret!12345")

	// 1. Create a lead-capture form with time trap + double opt-in.
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/forms", map[string]any{
		"name":               "Website Contact",
		"slug":               "contact-us",
		"target_type":        "lead",
		"double_opt_in":      true,
		"min_submit_seconds": 3,
		"fields_json":        `[{"name":"first_name","label":"First name","type":"text","required":true},{"name":"email","label":"Email","type":"email","required":true},{"name":"company","label":"Company","type":"text"}]`,
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create form = %d (%s)", code, body)
	}
	var formResp struct {
		WebForm struct{ ID int } `json:"webForm"`
	}
	mustDecode(t, body, &formResp)

	// 2. Bot submission triggering honeypot receives identical 202 Accepted, creates NO lead, marked spam.
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/public/forms/contact-us/submit", map[string]any{
		"answers":         map[string]string{"first_name": "SpamBot", "email": "bot@spam.test"},
		"_hp":             "filled-by-bot",
		"elapsed_seconds": 10,
	}, "")
	if code != http.StatusAccepted || !strings.Contains(string(body), `"accepted":true`) {
		t.Fatalf("honeypot submit = %d (%s)", code, body)
	}

	// 3. Real visitor submission queues pending_confirm; confirming token creates the Lead!
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/public/forms/contact-us/submit", map[string]any{
		"answers":         map[string]string{"first_name": "Grace", "email": "grace@hopper.test", "company": "Compiler Inc"},
		"elapsed_seconds": 5,
	}, "")
	if code != http.StatusAccepted || !strings.Contains(string(body), `"requires_confirmation":true`) {
		t.Fatalf("real form submit = %d (%s)", code, body)
	}

	// Inspect submissions as admin to confirm spam was flagged and fetch confirm_token.
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/forms/"+itoa(formResp.WebForm.ID)+"/submissions", nil, admin.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("list submissions = %d (%s)", code, body)
	}
	var subResp struct {
		Submissions []struct {
			Status       string `json:"status"`
			IsSpam       bool   `json:"is_spam"`
			ConfirmToken string `json:"confirm_token"`
		} `json:"submissions"`
	}
	mustDecode(t, body, &subResp)
	if len(subResp.Submissions) != 2 {
		t.Fatalf("expected 2 submissions, got %+v", subResp.Submissions)
	}
	var token string
	var sawSpam bool
	for _, s := range subResp.Submissions {
		if s.IsSpam && s.Status == "spam" {
			sawSpam = true
		}
		if s.ConfirmToken != "" {
			token = s.ConfirmToken
		}
	}
	if !sawSpam || token == "" {
		t.Fatalf("unexpected submissions: %+v", subResp.Submissions)
	}

	// Confirm double opt-in -> creates Lead!
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/public/forms/confirm/"+token, nil, "")
	if code != http.StatusOK {
		t.Fatalf("confirm form = %d (%s)", code, body)
	}
	if string(body) != `{"confirmed":true}` {
		t.Fatalf("confirm response = %s", body)
	}
	lead, err := a.Tables().Leads.Find().Where(map[string]any{"Leads.email": "grace@hopper.test"}).FirstOrFail(t.Context())
	if err != nil {
		t.Fatalf("confirmed lead: %v", err)
	}
	confResp := struct{ LeadID int }{lead.ID}

	// 4. Automation rule: dry-run creates 0 tasks/notifications; live run creates task + notification!
	stepsJSON := `[{"type":"create_task","title":"Call new web lead","user_id":` + itoa(admin.User.ID) + `},{"type":"notify_user","title":"New web lead","body":"Grace signed up","user_id":` + itoa(admin.User.ID) + `}]`
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/automations", map[string]any{
		"name":            "Web Lead Follow-Up",
		"trigger_event":   "lead.created",
		"conditions_json": `{"field":"status","equals":"new"}`,
		"steps_json":      stepsJSON,
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create automation = %d (%s)", code, body)
	}
	var ruleResp struct {
		AutomationRule struct{ ID int } `json:"automationRule"`
	}
	mustDecode(t, body, &ruleResp)

	// Dry run -> creates 0 tasks
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/automations/"+itoa(ruleResp.AutomationRule.ID)+"/run", map[string]any{
		"entity_type": "lead",
		"entity_id":   confResp.LeadID,
		"dry_run":     true,
	}, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "[dry-run]") {
		t.Fatalf("dry-run automation = %d (%s)", code, body)
	}
	if n, _ := a.Tables().Tasks.Find().Count(t.Context()); n != 0 {
		t.Fatalf("dry-run mutated tasks count = %d, want 0", n)
	}

	// Live run -> creates 1 task + 1 notification
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/automations/"+itoa(ruleResp.AutomationRule.ID)+"/run", map[string]any{
		"entity_type": "lead",
		"entity_id":   confResp.LeadID,
		"dry_run":     false,
	}, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "created task #") {
		t.Fatalf("live automation = %d (%s)", code, body)
	}
	if n, _ := a.Tables().Tasks.Find().Count(t.Context()); n != 1 {
		t.Fatalf("tasks count after live run = %d, want 1", n)
	}
	if n, _ := a.Tables().Notifications.Find().Count(t.Context()); n != 1 {
		t.Fatalf("notifications count after live run = %d, want 1", n)
	}

	// Notification inbox shows notification and MarkRead works
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/notifications?is_read=false", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "New web lead") {
		t.Fatalf("list notifications = %d (%s)", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/notifications/1/read", nil, admin.AccessToken); code != http.StatusOK || !strings.Contains(string(body), `"is_read":true`) {
		t.Fatalf("mark notification read = %d (%s)", code, body)
	}
}
