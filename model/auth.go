package model

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/gocake-dev/gocake/authentication"
	"github.com/gocake-dev/gocake/authorization"
	"github.com/gocake-dev/gocake/database"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/validation"
)

// GopherCRM auth domain errors (HTTP-agnostic; translated centrally in Application.Handle).
var (
	ErrWeakPassword            = errors.New("password must be at least 8 characters")
	ErrWeakAdminPassword       = errors.New("administrator password must be at least 12 characters and contain a letter and a digit or symbol")
	ErrEmailAlreadyRegistered  = errors.New("an account with this email already exists")
	ErrForbidden               = errors.New("insufficient permissions")
	ErrRegistrationDisabled    = errors.New("public registration is disabled; ask an administrator for an account")
	ErrInvalidRegistrationRole = errors.New("public registration role must be customer")
)

// Password length floors: any account, and administrators.
const (
	MinPasswordLength      = 8
	MinAdminPasswordLength = 12
)

// AuthService composes GoCake's authentication.JWTFlow[User] with GopherCRM's
// RBAC RolePermissionPolicy, opt-in public registration and CLI administrator
// bootstrap.
type AuthService struct {
	*authentication.JWTFlow[User]
	tables *Tables
	policy *authorization.RolePermissionPolicy

	// allowRegistration opens POST /auth/register; registrationRole is the
	// non-admin role self-registered accounts get.
	allowRegistration bool
	registrationRole  string
}

// NewAuthService constructs GopherCRM 2.0's AuthService with JWT + API Key
// authentication and DB-backed custom-role RBAC resolution.
func NewAuthService(tables *Tables, jwtSecret string) *AuthService {
	flow := authentication.NewJWTFlow(tables.Users.Table, authentication.JWTFlowConfig{
		Secret:        []byte(strings.TrimSpace(jwtSecret)),
		Finder:        "active",
		EnableAPIKeys: true,
	})
	return &AuthService{
		JWTFlow:          flow,
		tables:           tables,
		policy:           NewRBACPolicy(tables),
		registrationRole: RoleCustomer,
	}
}

// ConfigurePublicRegistration opens or closes public self-registration
// (closed by default). Public self-registration only ever creates unverified
// RoleCustomer accounts; staff and administrator roles are always refused with
// ErrInvalidRegistrationRole.
func (s *AuthService) ConfigurePublicRegistration(allow bool, role string) error {
	role = strings.ToLower(strings.TrimSpace(role))
	switch role {
	case "", RoleCustomer:
		role = RoleCustomer
	default:
		return ErrInvalidRegistrationRole
	}
	s.allowRegistration = allow
	s.registrationRole = role
	return nil
}

// PublicRegistrationAllowed reports whether POST /auth/register is open.
func (s *AuthService) PublicRegistrationAllowed() bool {
	return s.allowRegistration
}

// Policy returns GopherCRM's declarative RBAC policy.
func (s *AuthService) Policy() *authorization.RolePermissionPolicy {
	return s.policy
}

// EffectivePermissions returns the resolved permission->scope map for user so
// headless UI clients can render role- and custom-role-aware navigation and actions.
func (s *AuthService) EffectivePermissions(ctx context.Context, user *User) map[string]string {
	if user == nil || user.Role == "" {
		return map[string]string{}
	}
	if cr, err := s.tables.CustomRoles.Find().Where(map[string]any{"CustomRoles.name": user.Role}).First(ctx); err == nil && cr != nil {
		return cr.PermissionMap()
	}
	if grants, ok := systemRoleGrants()[user.Role]; ok {
		out := make(map[string]string, len(grants))
		for k, v := range grants {
			out[k] = v
		}
		return out
	}
	return map[string]string{}
}

func systemRoleGrants() map[string]map[string]string {
	all := authorization.PermissionScopeAll
	own := authorization.PermissionScopeOwn
	return map[string]map[string]string{
		RoleAdmin: {"*": all},
		RoleSales: {
			"leads.index": own, "leads.view": own, "leads.add": all, "leads.edit": own, "leads.delete": own, "leads.convert": own,
			"customers.index": own, "customers.view": own, "customers.add": all, "customers.edit": own,
			"companies.index": all, "companies.view": all, "companies.add": all, "companies.edit": own,
			"deals.index": own, "deals.view": own, "deals.add": all, "deals.edit": own, "deals.delete": own,
			"products.index": all, "products.view": all,
			"quotes.index": own, "quotes.view": own, "quotes.add": all, "quotes.edit": own, "quotes.delete": own,
			"tickets.index": all, "tickets.view": all,
			"tasks.index": own, "tasks.view": own, "tasks.add": all, "tasks.edit": own, "tasks.delete": own,
			"labels.index": all, "labels.view": all, "labels.add": all,
			"notifications.index": own, "notifications.view": own, "notifications.edit": own,
			"dashboard.view": own, "apikeys.manage": own,
			"aeo.view": all, "aeo.manage": all, "aeo_prompts.index": all, "aeo_prompts.view": all, "aeo_prompts.add": all, "aeo_prompts.edit": all,
		},
		RoleSupport: {
			"customers.index": all, "customers.view": all,
			"companies.index": all, "companies.view": all,
			"tickets.index": own, "tickets.view": own, "tickets.add": all, "tickets.edit": own,
			"tasks.index": own, "tasks.view": own, "tasks.add": all, "tasks.edit": own,
			"labels.index": all, "labels.view": all,
			"notifications.index": own, "notifications.view": own, "notifications.edit": own,
			"dashboard.view": own, "apikeys.manage": own,
			"aeo.view": all, "aeo_prompts.index": all, "aeo_prompts.view": all,
		},
		RoleCustomer: {
			"tickets.index": own, "tickets.view": own,
		},
	}
}

// NewRBACPolicy defines GopherCRM's role permission matrix using GoCake's
// native authorization.RolePermissionPolicy ("all" vs "own" scopes) plus a
// dynamic ScopeResolver backed by custom_roles.
func NewRBACPolicy(tables *Tables) *authorization.RolePermissionPolicy {
	resolver := func(ctx context.Context, ident authentication.Identity, permKey string) (string, bool, error) {
		if tables == nil || tables.CustomRoles == nil {
			return "", false, nil
		}
		u, ok := ident.OriginalData().(*User)
		if !ok || u == nil || u.Role == "" {
			return "", false, nil
		}
		cr, err := tables.CustomRoles.Find().Where(map[string]any{"CustomRoles.name": u.Role}).First(ctx)
		if err != nil || cr == nil {
			return "", false, err
		}
		sc, ok := authorization.MatchPermissionMap(cr.PermissionMap(), permKey)
		return sc, ok, nil
	}
	return authorization.NewRolePermissionPolicy(systemRoleGrants(), authorization.WithScopeResolver(resolver))
}

// checkRole refuses a role that is neither a system role nor a custom one.
func (s *AuthService) checkRole(ctx context.Context, role string) error {
	if slices.Contains(ValidRoles, any(role)) {
		return nil
	}
	custom, err := s.tables.CustomRoles.Find().Where(map[string]any{"CustomRoles.name": role}).Count(ctx)
	if err != nil {
		return err
	}
	if custom == 0 {
		return validation.NewFieldError("role", "inList", "role must be admin, sales, support, customer or a custom role")
	}
	return nil
}

// AdminUpdateUserRole changes targetUserID's role, guarding the last active admin
// and recording a role audit log entry.
func (s *AuthService) AdminUpdateUserRole(ctx context.Context, actorID, targetUserID int, newRole string) (*User, error) {
	newRole = strings.ToLower(strings.TrimSpace(newRole))
	if err := s.checkRole(ctx, newRole); err != nil {
		return nil, err
	}
	var updated *User
	err := s.tables.Users.Transactional(ctx, func(txCtx context.Context) error {
		u, err := s.tables.Users.GetForUpdate(txCtx, targetUserID)
		if err != nil {
			return err
		}
		if u.Role == RoleAdmin && newRole != RoleAdmin && u.IsActive {
			admins, err := s.tables.Users.Find().Find("active").Where(map[string]any{"Users.role": RoleAdmin}).Count(txCtx)
			if err != nil {
				return err
			}
			if admins <= 1 {
				return ErrLastActiveAdmin
			}
		}
		oldRole := u.Role
		u.Role = newRole
		if err := s.tables.Users.SaveOrFail(txCtx, u); err != nil {
			return err
		}
		if err := s.tables.WriteAudit(txCtx, "role", "role.changed", &actorID, &u.ID, map[string]any{"from": oldRole, "to": newRole}); err != nil {
			return err
		}
		updated = u
		return nil
	})
	return updated, err
}

// AdminSetUserActive activates or deactivates a user, guarding the last active admin,
// revoking sessions on deactivation, and recording an audit log entry.
func (s *AuthService) AdminSetUserActive(ctx context.Context, actorID, targetUserID int, active bool) (*User, error) {
	var updated *User
	err := s.tables.Users.Transactional(ctx, func(txCtx context.Context) error {
		u, err := s.tables.Users.GetForUpdate(txCtx, targetUserID)
		if err != nil {
			return err
		}
		if !active && u.Role == RoleAdmin && u.IsActive {
			admins, err := s.tables.Users.Find().Find("active").Where(map[string]any{"Users.role": RoleAdmin}).Count(txCtx)
			if err != nil {
				return err
			}
			if admins <= 1 {
				return ErrLastActiveAdmin
			}
		}
		u.IsActive = active
		if !active {
			u.TokenVersion++
		}
		if err := s.tables.Users.SaveOrFail(txCtx, u); err != nil {
			return err
		}
		act := "user.activated"
		if !active {
			act = "user.deactivated"
		}
		if err := s.tables.WriteAudit(txCtx, "role", act, &actorID, &u.ID, map[string]any{"is_active": active}); err != nil {
			return err
		}
		updated = u
		return nil
	})
	return updated, err
}

// Register creates a new active user through public self-registration and
// returns an initial access/refresh token pair. Nobody has checked that the
// email is the registrant's, so the account is unverified (EmailVerified
// false) and is not linked to the CRM customer with that email. It is refused with
// ErrRegistrationDisabled unless public registration was enabled, and the
// account always gets the configured non-admin registration role: the role is
// never client-controlled and never derived from how many users exist, so no
// race can make a self-registered account an administrator. Administrators
// come from CreateAdmin (`cake admin create`) or from an existing admin.
func (s *AuthService) Register(ctx context.Context, email, name, password string) (*authentication.JWTTokenPair[User], error) {
	if !s.allowRegistration {
		return nil, ErrRegistrationDisabled
	}
	if len(password) < MinPasswordLength {
		return nil, ErrWeakPassword
	}
	hash, err := s.HashPassword(password)
	if err != nil {
		return nil, err
	}

	var user *User
	err = s.tables.Users.Transactional(ctx, func(txCtx context.Context) error {
		u, err := s.insertUser(txCtx, email, name, hash, s.registrationRole, false)
		user = u
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.IssueTokenPair(ctx, user)
}

// CreateAdmin atomically creates an active administrator with a verified
// email: the bootstrap path of a fresh installation (`cake admin create`). The email must not belong to
// any account, erased ones included (ErrEmailAlreadyRegistered), and the
// password must pass CheckAdminPassword (ErrWeakAdminPassword). The lookup,
// the insert and the audit log entry share one transaction, and the unique
// index on users.email settles concurrent calls: exactly one succeeds.
func (s *AuthService) CreateAdmin(ctx context.Context, name, email, password string) (*User, error) {
	if err := CheckAdminPassword(password); err != nil {
		return nil, err
	}
	hash, err := s.HashPassword(password)
	if err != nil {
		return nil, err
	}
	var user *User
	err = s.tables.Users.Transactional(ctx, func(txCtx context.Context) error {
		u, err := s.insertUser(txCtx, email, name, hash, RoleAdmin, true)
		if err != nil {
			return err
		}
		if err := s.tables.WriteAudit(txCtx, "role", "admin.created", nil, &u.ID, map[string]any{"via": "cli"}); err != nil {
			return err
		}
		user = u
		return nil
	})
	if err != nil {
		if database.IsUniqueViolation(err) {
			return nil, ErrEmailAlreadyRegistered
		}
		return nil, err
	}
	return user, nil
}

// CreateUser creates an active account on behalf of the administrator
// actorID: role is a system or custom role (RoleSales when empty), and the
// password must be at least MinPasswordLength characters (ErrWeakPassword),
// or pass CheckAdminPassword for an administrator. The administrator vouches
// for the email, so the account is verified. The insert and the audit log
// entry share one transaction; a taken email is ErrEmailAlreadyRegistered.
func (s *AuthService) CreateUser(ctx context.Context, actorID int, name, email, password, role string) (*User, error) {
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "" {
		role = RoleSales
	}
	if err := s.checkRole(ctx, role); err != nil {
		return nil, err
	}
	if role == RoleAdmin {
		if err := CheckAdminPassword(password); err != nil {
			return nil, err
		}
	} else if len(password) < MinPasswordLength {
		return nil, ErrWeakPassword
	}
	hash, err := s.HashPassword(password)
	if err != nil {
		return nil, err
	}
	var user *User
	err = s.tables.Users.Transactional(ctx, func(txCtx context.Context) error {
		u, err := s.insertUser(txCtx, email, name, hash, role, true)
		if err != nil {
			return err
		}
		if err := s.tables.WriteAudit(txCtx, "role", "user.created", &actorID, &u.ID, map[string]any{"role": role}); err != nil {
			return err
		}
		user = u
		return nil
	})
	if err != nil {
		if database.IsUniqueViolation(err) {
			return nil, ErrEmailAlreadyRegistered
		}
		return nil, err
	}
	return user, nil
}

// CheckAdminPassword enforces the strength of an administrator password: at
// least MinAdminPasswordLength characters, with a letter and a digit or symbol.
func CheckAdminPassword(password string) error {
	if len(password) < MinAdminPasswordLength {
		return ErrWeakAdminPassword
	}
	var letter, other bool
	for _, r := range password {
		if unicode.IsLetter(r) {
			letter = true
		} else if !unicode.IsSpace(r) {
			other = true
		}
	}
	if !letter || !other {
		return ErrWeakAdminPassword
	}
	return nil
}

// insertUser validates and saves a new active user with role inside the
// caller's transaction, reporting a taken email as ErrEmailAlreadyRegistered.
// emailVerified is true only when someone trusted vouches for the address
// (an operator or administrator), never for an address its holder typed in.
func (s *AuthService) insertUser(txCtx context.Context, email, name, passwordHash, role string, emailVerified bool) (*User, error) {
	u, err := s.tables.Users.NewEntity(txCtx, map[string]any{
		"email": email,
		"name":  strings.TrimSpace(name),
	})
	if err != nil {
		return nil, err
	}
	if u.HasErrors() {
		return nil, validation.NewFailedError(u.Errors())
	}
	taken, err := s.tables.Users.Find().ApplyOptions(orm.WithTrashed()).Where(map[string]any{"Users.email": u.Email}).Count(txCtx)
	if err != nil {
		return nil, err
	}
	if taken > 0 {
		return nil, ErrEmailAlreadyRegistered
	}
	u.PasswordHash = passwordHash
	u.Role = role
	u.IsActive = true
	u.TokenVersion = 1
	u.EmailVerified = emailVerified

	if err := s.tables.Users.SaveOrFail(txCtx, u); err != nil {
		if database.IsUniqueViolation(err) {
			return nil, ErrEmailAlreadyRegistered
		}
		var failed *orm.PersistenceFailedError
		if errors.As(err, &failed) && failed.HasRule("email", "_isUnique") {
			return nil, ErrEmailAlreadyRegistered
		}
		return nil, err
	}
	return u, nil
}
