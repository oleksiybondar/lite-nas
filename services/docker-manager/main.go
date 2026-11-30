package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// main serves Docker management RPCs until the attached container stops. It
// writes failures to stderr and exits nonzero so systemd observes the failure;
// the Docker socket privilege is confined at the runtime and client boundaries.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(os.Stderr, "docker-manager: %v\n", err)
		os.Exit(1)
	}
}
