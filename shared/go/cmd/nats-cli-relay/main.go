package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"lite-nas/shared/natsrelay"
)

// main forwards the host CLI socket to NATS without terminating client TLS.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := natsrelay.Serve(ctx, "/run/lite-nas-cli-nats/broker.sock", "lite-nas-nats:4222", 0o666); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
