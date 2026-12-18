package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	backuprestore "lite-nas/services/backup-restore"
	"lite-nas/shared/natsrelay"
)

// main runs the on-demand backup service until a termination signal arrives.
func main() {
	configPath := flag.String("config", "/etc/lite-nas/backup-restore.conf", "service configuration file")
	relay := flag.Bool("nats-relay", false, "forward NATS through the private backup relay socket")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	var err error
	if *relay {
		err = natsrelay.Serve(ctx, "/run/lite-nas-backup-nats/broker.sock", "lite-nas-nats-security:4222", 0o600)
	} else {
		err = backuprestore.Serve(ctx, *configPath)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
