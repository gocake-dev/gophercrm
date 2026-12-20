// Command cake runs GopherCRM 2.0's CLI: `cake migrations migrate`,
// `cake admin create`, `cake routes`, `cake inspect --json`, `cake deploy
// check`, `cake server`.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/gocake-dev/gocake/console"

	app "github.com/gocake-dev/gophercrm/v2"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code, err := console.NewCommandRunner(app.New(), "cake").Run(ctx, withPortFromEnv(os.Args, os.Getenv("PORT")), nil)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
	}
	os.Exit(code)
}

// withPortFromEnv makes `cake server` listen on PORT (the variable
// container platforms set) when the command line names no port; without
// either the server keeps its default, 8765.
func withPortFromEnv(args []string, port string) []string {
	port = strings.TrimSpace(port)
	if port == "" || len(args) < 2 || args[1] != "server" {
		return args
	}
	for _, arg := range args[2:] {
		if arg == "-p" || arg == "--port" || strings.HasPrefix(arg, "--port=") || (strings.HasPrefix(arg, "-p") && !strings.HasPrefix(arg, "--")) {
			return args
		}
	}
	return append(args[:len(args):len(args)], "--port", port)
}
