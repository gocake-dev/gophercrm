package model

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Quote lifecycle statuses.
const (
	QuoteStatusDraft    = "draft"
	QuoteStatusSent     = "sent"
	QuoteStatusAccepted = "accepted"
	QuoteStatusRejected = "rejected"
	QuoteStatusExpired  = "expired"
)

// ValidQuoteStatuses enumerates allowed quote statuses.
var ValidQuoteStatuses = []any{
	QuoteStatusDraft, QuoteStatusSent, QuoteStatusAccepted, QuoteStatusRejected, QuoteStatusExpired,
}

// Quote domain errors.
var (
	ErrQuoteNotDraft          = errors.New("only draft quotes can be modified")
	ErrInvalidQuoteTransition = errors.New("invalid quote status transition")
	ErrInvalidQuoteLine       = errors.New("quote line must have name, positive quantity_milli, non-negative price, and valid discount/tax bps")
)

const quoteTransitionOption = "gophercrm.quote_transition"

// Quote represents a customer sales quote with server-computed minor-unit totals.
type Quote struct {
	orm.Entity
	ID            int        `json:"id"`
	QuoteNumber   string     `json:"quote_number" orm:"quote_number"`
	Title         string     `json:"title"`
	Status        string     `json:"status"`
	Currency      string     `json:"currency"`
	SubtotalMinor int64      `json:"subtotal_minor" orm:"subtotal_minor"`
	TaxMinor      int64      `json:"tax_minor" orm:"tax_minor"`
	TotalMinor    int64      `json:"total_minor" orm:"total_minor"`
	Notes         string     `json:"notes"`
	ValidUntil    string     `json:"valid_until" orm:"valid_until"`
	PublicToken   string     `json:"public_token" orm:"public_token"`
	CustomerID    *int       `json:"customer_id,omitempty" orm:"customer_id"`
	DealID        *int       `json:"deal_id,omitempty" orm:"deal_id"`
	OwnerID       *int       `json:"owner_id,omitempty" orm:"owner_id"`
	DeletedAt     *time.Time `json:"deleted_at,omitempty" orm:"deleted_at"`
	CreatedAt     time.Time  `json:"created_at" orm:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Quote (totals, status, public_token, owner_id are server-owned).
func (Quote) Accessible() map[string]bool {
	return map[string]bool{
		"title": true, "currency": true, "notes": true,
		"valid_until": true, "customer_id": true, "deal_id": true,
	}
}

// QuoteLine represents one priced line item on a Quote.
type QuoteLine struct {
	orm.Entity
	ID             int    `json:"id"`
	QuoteID        int    `json:"quote_id" orm:"quote_id"`
	ProductID      *int   `json:"product_id,omitempty" orm:"product_id"`
	Name           string `json:"name"`
	QuantityMilli  int64  `json:"quantity_milli" orm:"quantity_milli"`
	UnitPriceMinor int64  `json:"unit_price_minor" orm:"unit_price_minor"`
	DiscountBPS    int    `json:"discount_bps" orm:"discount_bps"`
	TaxRateBPS     int    `json:"tax_rate_bps" orm:"tax_rate_bps"`
	NetMinor       int64  `json:"net_minor" orm:"net_minor"`
	TaxMinor       int64  `json:"tax_minor" orm:"tax_minor"`
	GrossMinor     int64  `json:"gross_minor" orm:"gross_minor"`
}

// QuoteLineInput is the JSON payload for replacing quote lines.
type QuoteLineInput struct {
	ProductID      *int   `json:"product_id,omitempty"`
	Name           string `json:"name"`
	QuantityMilli  int64  `json:"quantity_milli"`
	UnitPriceMinor *int64 `json:"unit_price_minor,omitempty"`
	DiscountBPS    int    `json:"discount_bps"`
	TaxRateBPS     *int   `json:"tax_rate_bps,omitempty"`
}

// QuoteWithLines bundles a Quote and its ordered QuoteLines.
type QuoteWithLines struct {
	Quote *Quote      `json:"quote"`
	Lines []QuoteLine `json:"lines"`
}

// QuotesTable is the ORM gateway to quotes and quote_lines.
type QuotesTable struct {
	*orm.Table[Quote]
	Lines *orm.Table[QuoteLine]
}

// NewQuotesTable constructs QuotesTable with auto-numbering, public tokens, and draft-only edit guards.
func NewQuotesTable() *QuotesTable {
	lines := orm.NewTable[QuoteLine](orm.TableConfig{Alias: "QuoteLines", Table: "quote_lines"})
	t := &QuotesTable{
		Table: orm.NewTable[Quote](orm.TableConfig{
			Alias:        "Quotes",
			Table:        "quotes",
			DisplayField: []string{"quote_number"},
		}),
		Lines: lines,
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if cur, ok := data["currency"].(string); ok && strings.TrimSpace(cur) != "" {
			data["currency"] = strings.ToUpper(strings.TrimSpace(cur))
		}
		if opts.IsNew {
			orm.ApplyStringDefault(data, "currency", "USD")
		}
		return nil
	})
	t.OnBeforeSave(func(_ context.Context, _ *event.Event, q *Quote, isNew bool) error {
		if isNew {
			if q.Status == "" {
				q.Status = QuoteStatusDraft
			}
			if q.Currency == "" {
				q.Currency = "USD"
			}
			if q.QuoteNumber == "" {
				q.QuoteNumber = fmt.Sprintf("Q-%s-%s", time.Now().UTC().Format("20060102"), randomHex(4))
			}
			if q.PublicToken == "" {
				q.PublicToken = randomHex(16)
			}
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("title", validation.On(validation.OnCreate)).
		NotEmptyString("title", validation.Message("title is required")).
		MaxLength("title", 200).
		MaxLength("currency", 8).
		AllowEmptyString("valid_until").MaxLength("valid_until", 32).
		AllowEmptyString("notes").MaxLength("notes", 65535))

	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[Quote]) error {
		rules.AddUpdate(orm.RuleInvoker[Quote]{
			Name:       "draftOnlyEdit",
			ErrorField: "status",
			Message:    "only draft quotes can be modified",
			Rule: func(ctx context.Context, q *Quote) (bool, error) {
				if allow, _ := orm.RuleOptions(ctx)[quoteTransitionOption].(bool); allow {
					return true, nil
				}
				origRaw, _ := orm.Original(q, "status")
				orig, _ := origRaw.(string)
				return orig == QuoteStatusDraft || orig == "", nil
			},
		})
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{Field: "deleted_at"})
	return t
}

// ReplaceQuoteLines atomically replaces a draft quote's lines, hydrating product
// prices/names when product_id is set and computing exact minor-unit totals.
func (t *Tables) ReplaceQuoteLines(ctx context.Context, quoteID int, ownerScopeID *int, inputs []QuoteLineInput) (*QuoteWithLines, error) {
	var out *QuoteWithLines
	err := t.Quotes.Transactional(ctx, func(txCtx context.Context) error {
		q, err := t.Quotes.GetForUpdate(txCtx, quoteID)
		if err != nil {
			return err
		}
		if ownerScopeID != nil && (q.OwnerID == nil || *q.OwnerID != *ownerScopeID) {
			return ErrForbidden
		}
		if q.Status != QuoteStatusDraft {
			return ErrQuoteNotDraft
		}
		conn, err := t.Quotes.Connection()
		if err != nil {
			return err
		}
		if _, err := conn.Execute(txCtx, "DELETE FROM quote_lines WHERE quote_id = ?", q.ID); err != nil {
			return err
		}

		var subtotal, taxTotal int64
		savedLines := make([]QuoteLine, 0, len(inputs))
		for _, in := range inputs {
			name := strings.TrimSpace(in.Name)
			var unitPrice int64
			var taxBPS int
			if in.ProductID != nil {
				prod, err := t.Products.Get(txCtx, *in.ProductID)
				if err != nil {
					return err
				}
				if name == "" {
					name = prod.Name
				}
				unitPrice = prod.UnitPriceMinor
				taxBPS = prod.TaxRateBPS
			}
			if in.UnitPriceMinor != nil {
				unitPrice = *in.UnitPriceMinor
			}
			if in.TaxRateBPS != nil {
				taxBPS = *in.TaxRateBPS
			}
			if name == "" || in.QuantityMilli <= 0 || unitPrice < 0 || in.DiscountBPS < 0 || in.DiscountBPS > 10000 || taxBPS < 0 || taxBPS > 10000 {
				return ErrInvalidQuoteLine
			}
			// Exact integer arithmetic: base = round(unitPrice * qtyMilli / 1000)
			base := (unitPrice*in.QuantityMilli + 500) / 1000
			discount := (base*int64(in.DiscountBPS) + 5000) / 10000
			net := base - discount
			tax := (net*int64(taxBPS) + 5000) / 10000
			gross := net + tax

			line := &QuoteLine{
				QuoteID:        q.ID,
				ProductID:      in.ProductID,
				Name:           name,
				QuantityMilli:  in.QuantityMilli,
				UnitPriceMinor: unitPrice,
				DiscountBPS:    in.DiscountBPS,
				TaxRateBPS:     taxBPS,
				NetMinor:       net,
				TaxMinor:       tax,
				GrossMinor:     gross,
			}
			if err := t.Quotes.Lines.SaveOrFail(txCtx, line); err != nil {
				return err
			}
			subtotal += net
			taxTotal += tax
			savedLines = append(savedLines, *line)
		}

		q.SubtotalMinor = subtotal
		q.TaxMinor = taxTotal
		q.TotalMinor = subtotal + taxTotal
		if err := t.Quotes.SaveOrFail(txCtx, q, orm.WithOption(quoteTransitionOption, true)); err != nil {
			return err
		}
		out = &QuoteWithLines{Quote: q, Lines: savedLines}
		return nil
	})
	return out, err
}

// TransitionQuote enforces valid quote status transitions (draft -> sent -> accepted|rejected|expired).
func (t *Tables) TransitionQuote(ctx context.Context, quoteID int, ownerScopeID *int, nextStatus string) (*Quote, error) {
	var updated *Quote
	err := t.Quotes.Transactional(ctx, func(txCtx context.Context) error {
		q, err := t.Quotes.GetForUpdate(txCtx, quoteID)
		if err != nil {
			return err
		}
		if ownerScopeID != nil && (q.OwnerID == nil || *q.OwnerID != *ownerScopeID) {
			return ErrForbidden
		}
		if !validQuoteTransition(q.Status, nextStatus) {
			return ErrInvalidQuoteTransition
		}
		if err := orm.SetColumnValue(q, "status", nextStatus); err != nil {
			return err
		}
		if err := t.Quotes.SaveOrFail(txCtx, q, orm.WithOption(quoteTransitionOption, true)); err != nil {
			return err
		}
		updated = q
		return nil
	})
	return updated, err
}

// RespondPublicQuote lets an unauthenticated customer accept or reject a sent quote by public_token.
func (t *Tables) RespondPublicQuote(ctx context.Context, token, decision string) (*Quote, error) {
	if decision != QuoteStatusAccepted && decision != QuoteStatusRejected {
		return nil, ErrInvalidQuoteTransition
	}
	q, err := t.Quotes.Find().Where(map[string]any{"Quotes.public_token": strings.TrimSpace(token)}).FirstOrFail(ctx)
	if err != nil {
		return nil, err
	}
	return t.TransitionQuote(ctx, q.ID, nil, decision)
}

func validQuoteTransition(from, to string) bool {
	switch from {
	case QuoteStatusDraft:
		return to == QuoteStatusSent
	case QuoteStatusSent:
		return to == QuoteStatusAccepted || to == QuoteStatusRejected || to == QuoteStatusExpired
	default:
		return false
	}
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
