// Command hcutop displays Hygon accelerator and process telemetry.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/xujipm/hcutop/internal/cli"
	"golang.org/x/term"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	interactive := term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd())) && os.Getenv("TERM") != "dumb"
	code := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, interactive)
	stop()
	os.Exit(code)
}
