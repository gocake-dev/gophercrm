package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateAEO creates the GEO / Answer-Engine Optimization tables:
// aeo_profiles, aeo_providers, aeo_prompts, aeo_runs, and aeo_answers.
type CreateAEO struct{ migrations.BaseMigration }

// Change creates the GEO/AEO tables.
func (m *CreateAEO) Change(ctx context.Context) error {
	if err := m.Table("aeo_profiles", nil).
		AddColumn("brand_name", migrations.TypeString, migrations.Options{"limit": 160, "null": false}).
		AddColumn("description", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("aliases_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("domains_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("competitors_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("generation_engine", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "anthropic"}).
		AddTimestamps("created_at", "updated_at").
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("aeo_providers", nil).
		AddColumn("engine", migrations.TypeString, migrations.Options{"limit": 32, "null": false}).
		AddColumn("encrypted_api_key", migrations.TypeText, migrations.Options{"null": false, "default": ""}).
		AddColumn("model_override", migrations.TypeString, migrations.Options{"limit": 120, "null": false, "default": ""}).
		AddColumn("base_url_override", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		AddColumn("is_configured", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"engine"}, migrations.Options{"name": "idx_aeo_providers_engine", "unique": true}).
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("aeo_prompts", nil).
		AddColumn("prompt_text", migrations.TypeText, migrations.Options{"null": false}).
		AddColumn("category", migrations.TypeString, migrations.Options{"limit": 64, "null": false, "default": "buying"}).
		AddColumn("is_active", migrations.TypeBoolean, migrations.Options{"null": false, "default": true}).
		AddTimestamps("created_at", "updated_at").
		Create(ctx); err != nil {
		return err
	}
	if err := m.Table("aeo_runs", nil).
		AddColumn("status", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "completed"}).
		AddColumn("triggered_by_id", migrations.TypeInteger, migrations.Options{"null": true}).
		AddColumn("total_queries", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("completed_queries", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddTimestamps("created_at", "updated_at").
		Create(ctx); err != nil {
		return err
	}
	return m.Table("aeo_answers", nil).
		AddColumn("run_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("prompt_id", migrations.TypeInteger, migrations.Options{"null": false}).
		AddColumn("engine", migrations.TypeString, migrations.Options{"limit": 32, "null": false}).
		AddColumn("answer_text", migrations.TypeText, migrations.Options{"null": false}).
		AddColumn("brand_mentioned", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddColumn("mention_position", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("competitors_mentioned_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("citations_json", migrations.TypeText, migrations.Options{"null": false, "default": "[]"}).
		AddColumn("created_at", migrations.TypeTimestamp, migrations.Options{"null": false}).
		AddIndex([]string{"run_id"}, migrations.Options{"name": "idx_aeo_answers_run_id"}).
		AddIndex([]string{"prompt_id"}, migrations.Options{"name": "idx_aeo_answers_prompt_id"}).
		Create(ctx)
}
