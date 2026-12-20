package app_test

import (
	"net/http"
	"testing"

	"github.com/gocake-dev/gophercrm/v2/model"
)

func TestTicketsTasksAndLabelsEndToEnd(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@support.test", "Admin", "Secret!12345")
	custUser := registerUser(t, h, "client@acme.test", "Client User", "Secret!12345")

	// Set custUser role to "customer" (as admin would) and create matching Customer record.
	u, err := a.Tables().Users.Get(t.Context(), custUser.User.ID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	u.Role = model.RoleCustomer
	// The portal links a user to a customer only through a verified email.
	u.EmailVerified = true
	if err := a.Tables().Users.SaveOrFail(t.Context(), u); err != nil {
		t.Fatalf("promote to customer role: %v", err)
	}

	code, body := callAPI(t, h, http.MethodPost, "/api/v1/customers", map[string]any{
		"first_name": "Client",
		"last_name":  "Acme",
		"email":      "client@acme.test",
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create customer = %d (%s)", code, body)
	}
	var custResp struct {
		Customer struct{ ID int } `json:"customer"`
	}
	mustDecode(t, body, &custResp)

	// 1. Admin creates ticket for customer + posts both a public reply and an internal note.
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/tickets", map[string]any{
		"subject":     "Cannot export PDF",
		"priority":    "high",
		"customer_id": custResp.Customer.ID,
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create ticket = %d (%s)", code, body)
	}
	var tkResp struct {
		Ticket struct{ ID int } `json:"ticket"`
	}
	mustDecode(t, body, &tkResp)

	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/tickets/"+itoa(tkResp.Ticket.ID)+"/comments", map[string]any{
		"body":        "We are looking into this now.",
		"is_internal": false,
	}, admin.AccessToken); code != http.StatusCreated {
		t.Fatalf("public comment = %d (%s)", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/tickets/"+itoa(tkResp.Ticket.ID)+"/comments", map[string]any{
		"body":        "Internal triage: check worker memory",
		"is_internal": true,
	}, admin.AccessToken); code != http.StatusCreated {
		t.Fatalf("internal comment = %d (%s)", code, body)
	}

	// 2. Customer portal user sees only public comments and is forbidden from posting internal notes.
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/tickets/"+itoa(tkResp.Ticket.ID)+"/comments", nil, custUser.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("customer get comments = %d (%s)", code, body)
	}
	var cmResp struct {
		Comments []struct {
			Body       string `json:"body"`
			IsInternal bool   `json:"is_internal"`
		} `json:"comments"`
	}
	mustDecode(t, body, &cmResp)
	if len(cmResp.Comments) != 1 || cmResp.Comments[0].IsInternal {
		t.Fatalf("customer saw wrong comments: %+v", cmResp.Comments)
	}
	if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/tickets/"+itoa(tkResp.Ticket.ID)+"/comments", map[string]any{
		"body":        "Trying internal note",
		"is_internal": true,
	}, custUser.AccessToken); code != http.StatusForbidden {
		t.Fatalf("customer internal comment = %d, want 403", code)
	}

	// 3. Labels + Tasks tagging + label filtering + task completion.
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/labels", map[string]any{
		"name":  "VIP",
		"color": "#ef4444",
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create label = %d (%s)", code, body)
	}
	var lblResp struct {
		Label struct{ ID int } `json:"label"`
	}
	mustDecode(t, body, &lblResp)

	code, body = callAPI(t, h, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title":       "Follow up with VIP client",
		"priority":    "high",
		"customer_id": custResp.Customer.ID,
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create task = %d (%s)", code, body)
	}
	var taskResp struct {
		Task struct{ ID int } `json:"task"`
	}
	mustDecode(t, body, &taskResp)

	// Tag task with VIP label & filter GET /api/v1/tasks?label_id=...
	if code, body := callAPI(t, h, http.MethodPut, "/api/v1/tasks/"+itoa(taskResp.Task.ID)+"/labels", map[string]any{
		"label_ids": []int{lblResp.Label.ID},
	}, admin.AccessToken); code != http.StatusOK {
		t.Fatalf("set task labels = %d (%s)", code, body)
	}
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/tasks?label_id="+itoa(lblResp.Label.ID), nil, admin.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("filter tasks by label = %d (%s)", code, body)
	}
	var listResp struct {
		Tasks []struct{ ID int } `json:"tasks"`
	}
	mustDecode(t, body, &listResp)
	if len(listResp.Tasks) != 1 || listResp.Tasks[0].ID != taskResp.Task.ID {
		t.Fatalf("filtered tasks = %+v, want [%d]", listResp.Tasks, taskResp.Task.ID)
	}

	// Complete task
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/tasks/"+itoa(taskResp.Task.ID)+"/complete", nil, admin.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("complete task = %d (%s)", code, body)
	}
	var doneResp struct {
		Task struct {
			Status      string  `json:"status"`
			CompletedAt *string `json:"completed_at"`
		} `json:"task"`
	}
	mustDecode(t, body, &doneResp)
	if doneResp.Task.Status != "completed" || doneResp.Task.CompletedAt == nil {
		t.Fatalf("completed task = %+v", doneResp.Task)
	}
}
