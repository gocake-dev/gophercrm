package model

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// ErrLastActiveAdmin is returned when attempting to demote, deactivate, or erase the last active admin.
var ErrLastActiveAdmin = errors.New("cannot deactivate or demote the last active administrator")

// CustomRole stores administrator-defined roles with a JSON permission->scope map.
type CustomRole struct {
	orm.Entity
	ID              int       `json:"id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	PermissionsJSON string    `json:"permissions_json" orm:"permissions_json"`
	CreatedAt       time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on CustomRole.
func (CustomRole) Accessible() map[string]bool {
	return map[string]bool{"name": true, "description": true, "permissions_json": true}
}

// PermissionMap decodes PermissionsJSON into permKey -> scope ("all"|"own").
func (r *CustomRole) PermissionMap() map[string]string {
	out := map[string]string{}
	_ = json.Unmarshal([]byte(r.PermissionsJSON), &out)
	return out
}

// AuditLog records role/account changes and sign-in audit events.
type AuditLog struct {
	orm.Entity
	ID           int       `json:"id"`
	Category     string    `json:"category"`
	ActorID      *int      `json:"actor_id,omitempty" orm:"actor_id"`
	TargetUserID *int      `json:"target_user_id,omitempty" orm:"target_user_id"`
	Action       string    `json:"action"`
	DetailsJSON  string    `json:"details_json" orm:"details_json"`
	CreatedAt    time.Time `json:"created_at" orm:"created_at"`
}

// Setting stores a category-grouped system setting with a resettable default.
type Setting struct {
	orm.Entity
	ID           int       `json:"id"`
	Category     string    `json:"category"`
	SettingKey   string    `json:"setting_key" orm:"setting_key"`
	Value        string    `json:"value"`
	DefaultValue string    `json:"default_value" orm:"default_value"`
	CreatedAt    time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt    time.Time `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Setting.
func (Setting) Accessible() map[string]bool {
	return map[string]bool{"category": true, "setting_key": true, "value": true, "default_value": true}
}

// Notification represents an in-app notification for a staff user.
type Notification struct {
	orm.Entity
	ID        int       `json:"id"`
	UserID    int       `json:"user_id" orm:"user_id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	IsRead    bool      `json:"is_read" orm:"is_read"`
	CreatedAt time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt time.Time `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on Notification.
func (Notification) Accessible() map[string]bool {
	return map[string]bool{"title": true, "body": true, "link": true, "is_read": true}
}

// NewCustomRolesTable constructs CustomRolesTable with unique role names and JSON map validation.
func NewCustomRolesTable() *orm.Table[CustomRole] {
	t := orm.NewTable[CustomRole](orm.TableConfig{Alias: "CustomRoles", Table: "custom_roles", DisplayField: []string{"name"}})
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if s, ok := data["name"].(string); ok {
			data["name"] = strings.ToLower(strings.TrimSpace(s))
		}
		if opts.IsNew {
			orm.ApplyStringDefault(data, "permissions_json", "{}")
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("name", validation.On(validation.OnCreate)).
		NotEmptyString("name", validation.Message("role name is required")).
		MaxLength("name", 64).
		Add("permissions_json", "validJSONMap", validation.Rule{
			Func: func(v any, _ *validation.Context) (bool, string) {
				s, ok := v.(string)
				if !ok {
					return false, ""
				}
				var m map[string]string
				return json.Unmarshal([]byte(s), &m) == nil, ""
			},
			Message: "permissions_json must be a JSON object mapping permission keys to scopes",
		}))
	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[CustomRole]) error {
		rules.Add(rules.IsUnique([]string{"name"}, "A role with this name already exists"))
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// NewAuditLogsTable constructs AuditLogsTable.
func NewAuditLogsTable() *orm.Table[AuditLog] {
	return orm.NewTable[AuditLog](orm.TableConfig{Alias: "AuditLogs", Table: "audit_logs"})
}

// NewSettingsTable constructs SettingsTable with unique setting_key.
func NewSettingsTable() *orm.Table[Setting] {
	t := orm.NewTable[Setting](orm.TableConfig{Alias: "Settings", Table: "settings", DisplayField: []string{"setting_key"}})
	t.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if opts.IsNew {
			orm.ApplyStringDefault(data, "category", "general")
		}
		return nil
	})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("setting_key", validation.On(validation.OnCreate)).
		NotEmptyString("setting_key", validation.Message("setting_key is required")).
		MaxLength("setting_key", 128).
		MaxLength("category", 64))
	t.OnBuildRules(func(_ context.Context, _ *event.Event, rules *orm.RulesChecker[Setting]) error {
		rules.Add(rules.IsUnique([]string{"setting_key"}, "Setting key already exists"))
		return nil
	})
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// NewNotificationsTable constructs NotificationsTable.
func NewNotificationsTable() *orm.Table[Notification] {
	t := orm.NewTable[Notification](orm.TableConfig{Alias: "Notifications", Table: "notifications", DisplayField: []string{"title"}})
	t.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("title", validation.On(validation.OnCreate)).
		NotEmptyString("title", validation.Message("title is required")).
		MaxLength("title", 200))
	t.AddBehavior("Timestamp", orm.TimestampsAt())
	return t
}

// WriteAudit appends an immutable audit log record.
func (t *Tables) WriteAudit(ctx context.Context, category, action string, actorID, targetUserID *int, details map[string]any) error {
	raw, _ := json.Marshal(details)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	return t.AuditLogs.SaveOrFail(ctx, &AuditLog{
		Category:     category,
		ActorID:      actorID,
		TargetUserID: targetUserID,
		Action:       action,
		DetailsJSON:  string(raw),
		CreatedAt:    time.Now().UTC().Truncate(time.Second),
	})
}
