package migrations

import (
	"context"

	"github.com/gocake-dev/gocake/migrations"
)

// CreateUsers creates the users table with role, activation flag, and token_version
// for immediate JWT invalidation on logout or credential changes.
type CreateUsers struct{ migrations.BaseMigration }

// Change creates users; rolling back drops it.
func (m *CreateUsers) Change(ctx context.Context) error {
	return m.Table("users", nil).
		AddColumn("email", migrations.TypeString, migrations.Options{"limit": 255, "null": false}).
		AddColumn("name", migrations.TypeString, migrations.Options{"limit": 160, "null": false}).
		AddColumn("password_hash", migrations.TypeString, migrations.Options{"limit": 255, "null": false}).
		AddColumn("role", migrations.TypeString, migrations.Options{"limit": 32, "null": false, "default": "sales"}).
		AddColumn("is_active", migrations.TypeBoolean, migrations.Options{"null": false, "default": true}).
		AddColumn("token_version", migrations.TypeInteger, migrations.Options{"null": false, "default": 1}).
		AddColumn("email_verified", migrations.TypeBoolean, migrations.Options{"null": false, "default": false}).
		AddColumn("deleted_at", migrations.TypeTimestamp, migrations.Options{"null": true}).
		AddTimestamps("created_at", "updated_at").
		AddIndex([]string{"email"}, migrations.Options{"unique": true, "name": "idx_users_email"}).
		AddIndex([]string{"deleted_at"}, migrations.Options{"name": "idx_users_deleted_at"}).
		Create(ctx)
}
