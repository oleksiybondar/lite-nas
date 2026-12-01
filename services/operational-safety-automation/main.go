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

// main runs the operational safety service until a termination signal arrives.
func main() {
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "host-effect-helper" {
			_, _ = fmt.Fprintln(os.Stderr, "operational-safety-automation: invalid helper invocation")
			os.Exit(2)
		}
		if err := automationhost.Serve(filepath.Join(filepath.Dir(cpuCapSocket), "effect.lock"), func(request cpuCapRequest) error {
			return runCPUCapAtMode(context.Background(), cpuPolicyRoot, request.Cap, request.Expected, request.Manual)
		}); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "operational-safety-automation host effect: %v\n", err)
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(os.Stderr, "operational-safety-automation: %v\n", err)
		os.Exit(1)
	}
}
