package model

import (
	"context"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// Deal pipeline stages.
const (
	DealStageQualification = "qualification"
	DealStageProposal      = "proposal"
	DealStageNegotiation   = "negotiation"
	DealStageWon           = "won"
	DealStageLost          = "lost"
)

// DealStageOrder defines the canonical pipeline column order.
var DealStageOrder = []string{
	DealStageQualification,
	DealStageProposal,
	DealStageNegotiation,
	DealStageWon,
	DealStageLost,
}

// ValidDealStages enumerates allowed deal stages for validation.
var ValidDealStages = []any{
	DealStageQualification, DealStageProposal, DealStageNegotiation, DealStageWon, DealStageLost,
}

// DefaultStageProbability maps each pipeline stage to its default win probability.
var DefaultStageProbability = map[string]int{
	DealStageQualification: 20,
	DealStageProposal:      50,
	DealStageNegotiation:   75,
	DealStageWon:           100,
	DealStageLost:          0,
}

// Deal represents a sales opportunity tracked in minor currency units.
type Deal struct {
	orm.Entity
	ID                int        `json:"id"`
	Title             string     `json:"title"`
	Stage             string     `json:"stage"`
	AmountMinor       int64      `json:"amount_minor" orm:"amount_minor"`
	Currency          string     `json:"currency"`
	Probability       int        `json:"probability"`
	LostReason        string     `json:"lost_reason" orm:"lost_reason"`
	ExpectedCloseDate string     `json:"expected_close_date" orm:"expected_close_date"`
	Notes             string     `json:"notes"`
	CompanyID         *int       `json:"company_id,omitempty" orm:"company_id"`
	CustomerID        *int       `json:"customer_id,omitempty" orm:"customer_id"`
	LeadID            *int       `json:"lead_id,omitempty" orm:"lead_id"`
	OwnerID           *int       `json:"owner_id,omitempty" orm:"owner_id"`
	DeletedAt         *time.Time `json:"deleted_at,omitempty" orm:"deleted_at"`
	CreatedAt         time.Time  `json:"created_at" orm:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Deal (owner_id is server-owned).
func (Deal) Accessible() map[string]bool {
	return map[string]bool{
		"title": true, "stage": true, "amount_minor": true, "currency": true,
		"probability": true, "lost_reason": true, "expected_close_date": true,
		"notes": true, "company_id": true, "customer_id": true, "lead_id": true,
	}
}

// DealStageHistory records every pipeline stage transition of a Deal.
type DealStageHistory struct {
	orm.Entity
	ID          int       `json:"id"`
	DealID      int       `json:"deal_id" orm:"deal_id"`
	FromStage   string    `json:"from_stage" orm:"from_stage"`
	ToStage     string    `json:"to_stage" orm:"to_stage"`
	ChangedByID *int      `json:"changed_by_id,omitempty" orm:"changed_by_id"`
	ChangedAt   time.Time `json:"changed_at" orm:"changed_at"`
}

// DealStageHistoryTable is the ORM gateway to deal_stage_history.
type DealStageHistoryTable struct {
	*orm.Table[DealStageHistory]
}

// DealsTable is the ORM gateway to deals, automatically recording stage transitions.
type DealsTable struct {
	*orm.Table[Deal]
	History *DealStageHistoryTable
}

// NewDealsTable constructs DealsTable and its DealStageHistoryTable.
func NewDealsTable() *DealsTable {
	hist := &DealStageHistoryTable{
		Table: orm.NewTable[DealStageHistory](orm.TableConfig{
			Alias: "DealStageHistory",
			Table: "deal_stage_history",
		}),
	}
	t := &DealsTable{
		Table: orm.NewTable[Deal](orm.TableConfig{
			Alias:        "Deals",
			Table:        "deals",
			DisplayField: []string{"title"},
		}),
		History: hist,
	}

	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if cur, ok := data["currency"].(string); ok && strings.TrimSpace(cur) != "" {
			data["currency"] = strings.ToUpper(strings.TrimSpace(cur))
		}
		if opts.IsNew {
			orm.ApplyStringDefault(data, "stage", DealStageQualification)
			orm.ApplyStringDefault(data, "currency", "USD")
			if _, hasProb := data["probability"]; !hasProb {
				if stage, ok := data["stage"].(string); ok {
					if prob, exists := DefaultStageProbability[stage]; exists {
						data["probability"] = prob
					}
				}
			}
		} else if stage, ok := data["stage"].(string); ok {
			if _, hasProb := data["probability"]; !hasProb {
				if prob, exists := DefaultStageProbability[stage]; exists {
					data["probability"] = prob
				}
			}
		}
		return nil
	})

	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("title", validation.On(validation.OnCreate)).
		NotEmptyString("title", validation.Message("title is required")).
		MaxLength("title", 200).
		InList("stage", ValidDealStages, validation.Message("invalid deal stage")).
		GreaterThanOrEqual("amount_minor", 0, validation.Message("amount_minor must be >= 0")).
		Range("probability", 0, 100, validation.Message("probability must be between 0 and 100")).
		MaxLength("currency", 8).
		AllowEmptyString("lost_reason").MaxLength("lost_reason", 255).
		AllowEmptyString("expected_close_date").MaxLength("expected_close_date", 32).
		AllowEmptyString("notes").MaxLength("notes", 65535))

	// Record stage transitions automatically on create and whenever stage changes.
	t.OnAfterSave(func(ctx context.Context, _ *event.Event, entity *Deal, isNew bool) error {
		origRaw, _ := orm.Original(entity, "stage")
		origStage, _ := origRaw.(string)
		if !isNew && origStage == entity.Stage {
			return nil
		}
		from := ""
		if !isNew {
			from = origStage
		}
		return hist.SaveOrFail(ctx, &DealStageHistory{
			DealID:      entity.ID,
			FromStage:   from,
			ToStage:     entity.Stage,
			ChangedByID: entity.OwnerID,
			ChangedAt:   time.Now().UTC().Truncate(time.Second),
		})
	})

	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{Field: "deleted_at"})
	return t
}

// PipelineStageBucket aggregates deals and currency totals for one pipeline column.
type PipelineStageBucket struct {
	Stage  string           `json:"stage"`
	Count  int              `json:"count"`
	Totals map[string]int64 `json:"totals"`
	Deals  []Deal           `json:"deals"`
}

// BuildPipelineSummary groups deals by the 5 canonical stages with totals per currency.
func BuildPipelineSummary(deals []Deal) []PipelineStageBucket {
	buckets := make([]PipelineStageBucket, len(DealStageOrder))
	idx := make(map[string]int, len(DealStageOrder))
	for i, st := range DealStageOrder {
		idx[st] = i
		buckets[i] = PipelineStageBucket{Stage: st, Totals: map[string]int64{}, Deals: []Deal{}}
	}
	for _, d := range deals {
		i, ok := idx[d.Stage]
		if !ok {
			continue
		}
		buckets[i].Count++
		cur := d.Currency
		if cur == "" {
			cur = "USD"
		}
		buckets[i].Totals[cur] += d.AmountMinor
		buckets[i].Deals = append(buckets[i].Deals, d)
	}
	return buckets
}
