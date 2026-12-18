package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// WebhookEventsAsJSON rewrites webhook event lists stored as
// "a,b" into the JSON arrays (["a","b"]) the application reads; a list in
// the old form subscribed a webhook to nothing.
type WebhookEventsAsJSON struct{ migrations.BaseMigration }

// Up converts every comma-separated webhooks.events_json to a JSON array.
func (m *WebhookEventsAsJSON) Up(ctx context.Context) error {
	sql := `UPDATE webhooks SET events_json = '["' || REPLACE(events_json, ',', '","') || '"]' WHERE events_json NOT LIKE '[%' AND events_json <> ''`
	if m.Adapter().AdapterType() == "mysql" {
		sql = `UPDATE webhooks SET events_json = CONCAT('["', REPLACE(events_json, ',', '","'), '"]') WHERE events_json NOT LIKE '[%' AND events_json <> ''`
	}
	_, err := m.Execute(ctx, sql)
	return err
}

// Down keeps the JSON arrays: the old form carried no more information.
func (m *WebhookEventsAsJSON) Down(context.Context) error { return nil }
