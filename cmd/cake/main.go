// Command cake runs GopherCRM 2.0's headless API CLI (`cake migrations migrate`,
// `cake routes`, `cake inspect --json`, `cake server`).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/gocake-dev/gocake/console"

	app "gophercrm-v2"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code, err := console.NewCommandRunner(app.New(), "cake").Run(ctx, os.Args, nil)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
	}
	os.Exit(code)
}
