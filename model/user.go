package model

import (
	"context"
	"fmt"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// GopherCRM system roles.
const (
	RoleAdmin    = "admin"
	RoleSales    = "sales"
	RoleSupport  = "support"
	RoleCustomer = "customer"
)

// ValidRoles enumerates supported system user roles.
var ValidRoles = []any{RoleAdmin, RoleSales, RoleSupport, RoleCustomer}

// User represents an authenticated GopherCRM staff account.
type User struct {
	orm.Entity
	ID           int    `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-" orm:"password_hash"`
	Role         string `json:"role"`
	IsActive     bool   `json:"is_active" orm:"is_active"`
	TokenVersion int    `json:"-" orm:"token_version"`
	// EmailVerified says the account's email is known to belong to its
	// holder: true for accounts an administrator created, false for
	// self-registered ones. Only a verified email links a customer-role
	// user to the CRM customer with that email.
	EmailVerified bool       `json:"email_verified" orm:"email_verified"`
	DeletedAt     *time.Time `json:"deleted_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Accessible restricts mass-assignable fields on User (role, is_active,
// email_verified, password_hash, and token_version are never mass-assignable
// from raw input).
func (User) Accessible() map[string]bool {
	return map[string]bool{
		"email": true,
		"name":  true,
	}
}

// UsersTable is the ORM gateway to the users table.
type UsersTable struct {
	*orm.Table[User]
}

// NewUsersTable constructs UsersTable with active-user finder, email uniqueness,
// timestamps, and GDPR soft-delete scrubbing.
func NewUsersTable() *UsersTable {
	t := &UsersTable{
		Table: orm.NewTable[User](orm.TableConfig{
			Alias:        "Users",
			Table:        "users",
			DisplayField: []string{"name"},
		}),
	}
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, _ *orm.MarshalEventOptions) error {
		orm.NormalizeEmail(data, "email")
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("email", validation.On(validation.OnCreate)).
		NotEmptyString("email", validation.Message("email is required")).
		Email("email", validation.Message("invalid email format")).
		MaxLength("email", 255).
		RequirePresence("name", validation.On(validation.OnCreate)).
		NotEmptyString("name", validation.Message("name is required")).
		MaxLength("name", 160).
		MaxLength("role", 64))

	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[User]) error {
		rules.Add(rules.IsUnique([]string{"email"}, "An account with this email already exists"))
		return nil
	})
	t.AddFinder("active", func(q *orm.Query[User], _ ...any) (*orm.Query[User], error) {
		return q.Where(map[string]any{"Users.is_active": true}), nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	t.AddBehavior("SoftDelete", &orm.SoftDeleteBehavior{
		Field: "deleted_at",
		Scrub: func(_ context.Context, entity any) error {
			u, ok := entity.(*User)
			if !ok {
				return nil
			}
			u.Name = "Erased"
			u.Email = fmt.Sprintf("erased-user-%d@redacted.invalid", u.ID)
			u.IsActive = false
			u.TokenVersion++
			return nil
		},
	})
	return t
}
