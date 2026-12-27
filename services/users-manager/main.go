package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// main runs host Users Manager management until the attached container stops. It writes
// failures to stderr and exits nonzero so systemd observes the failure; the
// host namespace and device privileges are granted by the container unit.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(os.Stderr, "users-manager: %v\n", err)
		os.Exit(1)
	}
}
