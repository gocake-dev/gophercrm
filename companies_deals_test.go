package app_test

import (
	"net/http"
	"testing"
)

func TestCompaniesAndDealsPipelineEndToEnd(t *testing.T) {
	a, runner := newTestApp(t)

	// Bootstrap admin + sales user
	adminAuth := registerUser(t, runner, "admin@crm.test", "Admin", "Secret!12345")
	salesAuth := registerUser(t, runner, "sales@crm.test", "Sales", "Secret!12345")

	// 1. Company domain normalization & uniqueness
	code, body := callAPI(t, runner, http.MethodPost, "/api/v1/companies", map[string]any{
		"name":     "Acme Corp",
		"domain":   "https://www.ACME.com/about",
		"industry": "SaaS",
	}, adminAuth.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create company = %d (%s)", code, body)
	}
	var compResp struct {
		Company struct {
			ID     int    `json:"id"`
			Domain string `json:"domain"`
		} `json:"company"`
	}
	mustDecode(t, body, &compResp)
	if compResp.Company.Domain != "acme.com" {
		t.Fatalf("normalized domain = %q, want acme.com", compResp.Company.Domain)
	}

	// Duplicate normalized domain rejected
	code, _ = callAPI(t, runner, http.MethodPost, "/api/v1/companies", map[string]any{
		"name":   "Acme Duplicate",
		"domain": "http://acme.com/",
	}, adminAuth.AccessToken)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate company domain = %d, want 422", code)
	}

	// 2. Create deal as sales -> defaults to qualification (20%) and writes initial stage history
	code, body = callAPI(t, runner, http.MethodPost, "/api/v1/deals", map[string]any{
		"title":        "Acme Annual License",
		"amount_minor": 120000,
		"currency":     "eur",
		"company_id":   compResp.Company.ID,
	}, salesAuth.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create deal = %d (%s)", code, body)
	}
	var dealResp struct {
		Deal struct {
			ID          int    `json:"id"`
			Stage       string `json:"stage"`
			Probability int    `json:"probability"`
			Currency    string `json:"currency"`
		} `json:"deal"`
	}
	mustDecode(t, body, &dealResp)
	if dealResp.Deal.Stage != "qualification" || dealResp.Deal.Probability != 20 || dealResp.Deal.Currency != "EUR" {
		t.Fatalf("unexpected deal defaults: %+v", dealResp.Deal)
	}

	// 3. Advance deal stage to proposal -> probability updates to 50 and stage history appends
	code, body = callAPI(t, runner, http.MethodPut, "/api/v1/deals/"+itoa(dealResp.Deal.ID), map[string]any{
		"stage": "proposal",
	}, salesAuth.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("update deal stage = %d (%s)", code, body)
	}
	code, body = callAPI(t, runner, http.MethodGet, "/api/v1/deals/"+itoa(dealResp.Deal.ID)+"/history", nil, salesAuth.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("deal history = %d (%s)", code, body)
	}
	var histResp struct {
		History []struct {
			FromStage string `json:"from_stage"`
			ToStage   string `json:"to_stage"`
		} `json:"history"`
	}
	mustDecode(t, body, &histResp)
	if len(histResp.History) != 2 || histResp.History[0].ToStage != "qualification" ||
		histResp.History[1].FromStage != "qualification" || histResp.History[1].ToStage != "proposal" {
		t.Fatalf("unexpected deal stage history: %+v", histResp.History)
	}

	// 4. Pipeline endpoint groups by 5 stages with currency totals
	code, body = callAPI(t, runner, http.MethodGet, "/api/v1/deals/pipeline", nil, salesAuth.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("pipeline = %d (%s)", code, body)
	}
	var pipeResp struct {
		Stages []struct {
			Stage  string           `json:"stage"`
			Count  int              `json:"count"`
			Totals map[string]int64 `json:"totals"`
		} `json:"stages"`
	}
	mustDecode(t, body, &pipeResp)
	if len(pipeResp.Stages) != 5 || pipeResp.Stages[1].Stage != "proposal" || pipeResp.Stages[1].Count != 1 || pipeResp.Stages[1].Totals["EUR"] != 120000 {
		t.Fatalf("unexpected pipeline summary: %+v", pipeResp.Stages)
	}

	// 5. Sales cannot delete company (403); admin deleting company keeps deal and unlinks company_id
	code, _ = callAPI(t, runner, http.MethodDelete, "/api/v1/companies/"+itoa(compResp.Company.ID), nil, salesAuth.AccessToken)
	if code != http.StatusForbidden {
		t.Fatalf("sales delete company = %d, want 403", code)
	}
	code, _ = callAPI(t, runner, http.MethodDelete, "/api/v1/companies/"+itoa(compResp.Company.ID), nil, adminAuth.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("admin delete company = %d, want 200", code)
	}
	dealAfter, err := a.Tables().Deals.Get(t.Context(), dealResp.Deal.ID)
	if err != nil {
		t.Fatalf("deal after company delete: %v", err)
	}
	if dealAfter.CompanyID != nil {
		t.Fatalf("deal.CompanyID = %v, want nil after company delete", *dealAfter.CompanyID)
	}
}
