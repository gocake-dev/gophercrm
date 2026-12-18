package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// AEORealRuns extends the GEO/AEO schema for runs that query real answer
// engines: run progress and failure accounting, per-answer model, error and
// latency, and the normalized aeo_citations / aeo_mentions tables the
// dashboard aggregates in SQL.
type AEORealRuns struct{ migrations.BaseMigration }

// Change adds the run/answer columns and creates aeo_citations and aeo_mentions.
func (m *AEORealRuns) Change(ctx context.Context) error {
	if err := m.Table("aeo_runs", nil).
		AddColumn("failed_queries", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("error", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("started_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddColumn("completed_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddIndex([]string{"status"}, migrations.Options{"name": "idx_aeo_runs_status"}).
		Update(ctx); err != nil {
		return err
	}
	// A failed call is stored without answer text, so the column needs a default.
	if err := m.Table("aeo_answers", nil).
		ChangeColumn("answer_text", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("model", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("error", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("latency_ms", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddIndex([]string{"engine"}, migrations.Options{"name": "idx_aeo_answers_engine"}).
		Update(ctx); err != nil {
		return err
	}
	if err := m.Table("aeo_citations", nil).
		AddColumn("answer_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("run_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("url", migrations.TypeText, migrations.Options{"null": false}).
		AddColumn("domain", migrations.TypeString, migrations.Options{"limit": 255, "null": false}).
		AddColumn("brand_mentioned", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddIndex([]string{"answer_id"}, migrations.Options{"name": "idx_aeo_citations_answer_id"}).
		AddIndex([]string{"domain"}, migrations.Options{"name": "idx_aeo_citations_domain"}).
		Create(ctx); err != nil {
		return err
	}
	return m.Table("aeo_mentions", nil).
		AddColumn("answer_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("run_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("competitor", migrations.TypeString, migrations.Options{"limit": 160, "null": false}).
		AddColumn("occurrences", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddIndex([]string{"answer_id"}, migrations.Options{"name": "idx_aeo_mentions_answer_id"}).
		AddIndex([]string{"competitor"}, migrations.Options{"name": "idx_aeo_mentions_competitor"}).
		Create(ctx)
}
