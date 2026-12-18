package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// AddWebhookDeliveryAttempts adds the attempt counter and the last error of
// a webhook delivery, now that deliveries are really sent and retried.
type AddWebhookDeliveryAttempts struct{ migrations.BaseMigration }

// Change adds webhook_deliveries.attempts and webhook_deliveries.last_error.
func (m *AddWebhookDeliveryAttempts) Change(ctx context.Context) error {
	return m.Table("webhook_deliveries", nil).
		AddColumn("attempts", migrations.TypeInteger, migrations.Options{"null": false, "default": 0}).
		AddColumn("last_error", migrations.TypeString, migrations.Options{"limit": 255, "null": false, "default": ""}).
		Update(ctx)
}
