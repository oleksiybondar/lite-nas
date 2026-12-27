package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"lite-nas/shared/automationhost"
)

// main runs the security automation NATS worker process until a termination signal.
func main() {
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "host-effect-helper" {
			_, _ = fmt.Fprintln(os.Stderr, "security-automation: invalid helper invocation")
			os.Exit(2)
		}
		if err := automationhost.Serve(filepath.Join(filepath.Dir(ufwSocket), "effect.lock"), func(request ufwRequest) error {
			return runUFWHelper(request.Operation, request.IncidentID, request.Interface, request.Source, request.ActionName)
		}); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "security-automation host effect: %v\n", err)
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(os.Stderr, "security-automation: %v\n", err)
		os.Exit(1)
	}
}
