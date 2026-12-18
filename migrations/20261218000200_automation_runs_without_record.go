package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// AutomationRunsWithoutRecord lets an automation run have no record: the
// run of a schedule rule, which no lead, deal or ticket triggered.
type AutomationRunsWithoutRecord struct{ migrations.BaseMigration }

// Up makes automation_runs.entity_id nullable.
func (m *AutomationRunsWithoutRecord) Up(ctx context.Context) error {
	return m.Table("automation_runs", nil).
		ChangeColumn("entity_id", migrations.TypeInteger, migrations.Options{"null": true}).
		Update(ctx)
}

// Down makes automation_runs.entity_id required again; runs without a
// record get 0.
func (m *AutomationRunsWithoutRecord) Down(ctx context.Context) error {
	if _, err := m.Execute(ctx, "UPDATE automation_runs SET entity_id = 0 WHERE entity_id IS NULL"); err != nil {
		return err
	}
	return m.Table("automation_runs", nil).
		ChangeColumn("entity_id", migrations.TypeInteger, migrations.Options{"null": false}).
		Update(ctx)
}
