package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/gocake-dev/gocake/console"
	"github.com/gocake-dev/gocake/validation"

	"github.com/gocake-dev/gophercrm/v2/model"
)

// AdminCreateCommand is `cake admin create`: it creates an active
// administrator, the way a fresh installation gets its first account now
// that nobody becomes admin by registering first. Name, email and password
// come from --name, --email and --password, else from ADMIN_NAME,
// ADMIN_EMAIL and ADMIN_PASSWORD (prefer the variable for the password: an
// option shows in the process list and the shell history).
type AdminCreateCommand struct {
	console.BaseCommand
	auth *model.AuthService
}

// NewAdminCreateCommand returns the command creating administrators with auth.
func NewAdminCreateCommand(auth *model.AuthService) *AdminCreateCommand {
	return &AdminCreateCommand{auth: auth}
}

// Description describes the command in the help listing.
func (c *AdminCreateCommand) Description() string {
	return "Create an active administrator account."
}

// BuildOptionParser defines --name, --email and --password.
func (c *AdminCreateCommand) BuildOptionParser(p *console.OptionParser) *console.OptionParser {
	return p.SetDescription(c.Description()).AddOptions(
		console.OptionConfig{Name: "name", Help: "Display name (default: ADMIN_NAME)"},
		console.OptionConfig{Name: "email", Help: "Email address, the login (default: ADMIN_EMAIL)"},
		console.OptionConfig{Name: "password", Help: "Password of at least 12 characters (default: ADMIN_PASSWORD)"},
	)
}

// Execute creates the administrator. It fails without creating anything
// when the email is taken, the password is weak or a value is missing.
func (c *AdminCreateCommand) Execute(ctx context.Context, args *console.Arguments, io *console.ConsoleIo) (int, error) {
	values := map[string]string{}
	for option, env := range map[string]string{"name": "ADMIN_NAME", "email": "ADMIN_EMAIL", "password": "ADMIN_PASSWORD"} {
		value := ""
		if args.HasOption(option) {
			value, _ = args.Option(option)
		}
		if value == "" {
			value = os.Getenv(env)
		}
		if option != "password" {
			value = strings.TrimSpace(value)
		}
		if value == "" {
			io.Error(fmt.Sprintf("Missing --%s (or %s).", option, env))
			return console.CodeError, nil
		}
		values[option] = value
	}

	user, err := c.auth.CreateAdmin(ctx, values["name"], values["email"], values["password"])
	var invalid *validation.FailedError
	switch {
	case err == nil:
		io.Success(fmt.Sprintf("Created administrator %s (id %d).", user.Email, user.ID))
		return console.CodeSuccess, nil
	case errors.Is(err, model.ErrEmailAlreadyRegistered):
		io.Error(fmt.Sprintf("Conflict: %s.", err))
	case errors.Is(err, model.ErrWeakAdminPassword):
		io.Error(fmt.Sprintf("Weak password: %s.", err))
	case errors.As(err, &invalid):
		io.Error(fmt.Sprintf("Invalid input: %v.", invalid.Errors))
	default:
		return console.CodeError, err
	}
	return console.CodeError, nil
}
