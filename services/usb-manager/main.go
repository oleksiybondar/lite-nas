package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// main runs the authenticated USBGuard command worker until shutdown.
func main() {
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "host-command" {
			fmt.Fprintln(os.Stderr, "usb-manager: invalid host command invocation")
			os.Exit(2)
		}
		if err := serveUSBGuardCommand(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "usb-manager host command: %v\n", err)
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(os.Stderr, "usb-manager: %v\n", err)
		os.Exit(1)
	}
}
