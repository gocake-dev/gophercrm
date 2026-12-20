package model

import "testing"

// A pipeline stage lists at most PipelineStageDealLimit deals, while its
// count and totals cover every deal.
func TestPipelineStageListsAreCapped(t *testing.T) {
	const total = PipelineStageDealLimit + 50
	deals := make([]Deal, 0, total+1)
	for i := range total {
		deals = append(deals, Deal{ID: i + 1, Stage: DealStageOrder[0], Currency: "EUR", AmountMinor: 100})
	}
	deals = append(deals, Deal{ID: total + 1, Stage: DealStageWon, AmountMinor: 700})

	stages := BuildPipelineSummary(deals)
	first := stages[0]
	if first.Count != total || first.Totals["EUR"] != int64(total*100) {
		t.Fatalf("first stage: count %d, totals %v; want %d and %d EUR", first.Count, first.Totals, total, total*100)
	}
	if len(first.Deals) != PipelineStageDealLimit || first.Deals[0].ID != 1 || first.Deals[PipelineStageDealLimit-1].ID != PipelineStageDealLimit {
		t.Fatalf("first stage lists %d deals, want the first %d", len(first.Deals), PipelineStageDealLimit)
	}
	for _, st := range stages {
		if st.Stage == DealStageWon && (st.Count != 1 || st.Totals["USD"] != 700 || len(st.Deals) != 1) {
			t.Fatalf("won stage = %+v", st)
		}
	}
}
