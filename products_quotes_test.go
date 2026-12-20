package app_test

import (
	"net/http"
	"testing"
)

func TestProductsAndQuotesWorkflowEndToEnd(t *testing.T) {
	_, h := newTestApp(t)
	admin := registerUser(t, h, "admin@quotes.test", "Admin", "Secret!12345")
	sales := registerUser(t, h, "sales@quotes.test", "Sales", "Secret!12345")

	// 1. Admin creates product; sales cannot create product (403) but can view it.
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/products", map[string]any{
		"name":             "CRM Seat",
		"sku":              "crm-seat-01",
		"unit_price_minor": 10000, // $100.00
		"currency":         "usd",
		"tax_rate_bps":     1900, // 19%
	}, admin.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create product = %d (%s)", code, body)
	}
	var prodResp struct {
		Product struct {
			ID  int    `json:"id"`
			SKU string `json:"sku"`
		} `json:"product"`
	}
	mustDecode(t, body, &prodResp)
	if prodResp.Product.SKU != "CRM-SEAT-01" {
		t.Fatalf("SKU = %q, want CRM-SEAT-01", prodResp.Product.SKU)
	}
	if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/products", map[string]any{"name": "X", "sku": "X1"}, sales.AccessToken); code != http.StatusForbidden {
		t.Fatalf("sales create product = %d, want 403", code)
	}

	// 2. Sales creates draft quote & attaches lines with 3-decimal quantity + discount + tax.
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/quotes", map[string]any{
		"title":    "Q1 Team Rollout",
		"currency": "USD",
	}, sales.AccessToken)
	if code != http.StatusCreated {
		t.Fatalf("create quote = %d (%s)", code, body)
	}
	var quoteResp struct {
		Quote struct {
			ID          int    `json:"id"`
			Status      string `json:"status"`
			PublicToken string `json:"public_token"`
		} `json:"quote"`
	}
	mustDecode(t, body, &quoteResp)
	if quoteResp.Quote.Status != "draft" || quoteResp.Quote.PublicToken == "" {
		t.Fatalf("unexpected quote: %+v", quoteResp.Quote)
	}

	// Qty = 2.500 (2500 milli) * $100.00 = $250.00; 10% discount (1000 bps) -> net $225.00 (22500);
	// 19% tax (from product) -> tax $42.75 (4275); gross = $267.75 (26775).
	code, body = callAPI(t, h, http.MethodPut, "/api/v1/quotes/"+itoa(quoteResp.Quote.ID)+"/lines", map[string]any{
		"lines": []map[string]any{
			{
				"product_id":     prodResp.Product.ID,
				"quantity_milli": 2500,
				"discount_bps":   1000,
			},
		},
	}, sales.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("replace lines = %d (%s)", code, body)
	}
	var linesResp struct {
		Quote struct {
			SubtotalMinor int64 `json:"subtotal_minor"`
			TaxMinor      int64 `json:"tax_minor"`
			TotalMinor    int64 `json:"total_minor"`
		} `json:"quote"`
		Lines []struct {
			Name       string `json:"name"`
			NetMinor   int64  `json:"net_minor"`
			TaxMinor   int64  `json:"tax_minor"`
			GrossMinor int64  `json:"gross_minor"`
		} `json:"lines"`
	}
	mustDecode(t, body, &linesResp)
	if linesResp.Quote.SubtotalMinor != 22500 || linesResp.Quote.TaxMinor != 4275 || linesResp.Quote.TotalMinor != 26775 || linesResp.Lines[0].Name != "CRM Seat" {
		t.Fatalf("unexpected computed totals: %+v", linesResp)
	}

	// 3. Invalid transition draft -> accepted rejected (422); draft -> sent succeeds.
	if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/quotes/"+itoa(quoteResp.Quote.ID)+"/transition", map[string]any{"status": "accepted"}, sales.AccessToken); code != http.StatusUnprocessableEntity {
		t.Fatalf("draft->accepted = %d, want 422", code)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/quotes/"+itoa(quoteResp.Quote.ID)+"/transition", map[string]any{"status": "sent"}, sales.AccessToken); code != http.StatusOK {
		t.Fatalf("draft->sent = %d (%s)", code, body)
	}

	// 4. Editing lines on a sent quote is rejected (409).
	if code, _ := callAPI(t, h, http.MethodPut, "/api/v1/quotes/"+itoa(quoteResp.Quote.ID)+"/lines", map[string]any{"lines": []any{}}, sales.AccessToken); code != http.StatusConflict {
		t.Fatalf("edit sent quote lines = %d, want 409", code)
	}

	// 5. Public token view and customer accept (no JWT required).
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/public/quotes/"+quoteResp.Quote.PublicToken, nil, "")
	if code != http.StatusOK {
		t.Fatalf("public view quote = %d (%s)", code, body)
	}
	code, body = callAPI(t, h, http.MethodPost, "/api/v1/public/quotes/"+quoteResp.Quote.PublicToken+"/respond", map[string]any{"decision": "accepted"}, "")
	if code != http.StatusOK {
		t.Fatalf("public accept quote = %d (%s)", code, body)
	}
	// Second respond on accepted quote rejected (422).
	if code, _ := callAPI(t, h, http.MethodPost, "/api/v1/public/quotes/"+quoteResp.Quote.PublicToken+"/respond", map[string]any{"decision": "rejected"}, ""); code != http.StatusUnprocessableEntity {
		t.Fatalf("re-respond accepted quote = %d, want 422", code)
	}
}
