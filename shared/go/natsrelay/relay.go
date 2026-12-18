// Package natsrelay forwards NATS traffic across network namespaces.
package natsrelay

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"time"
)

// Serve forwards TLS streams from a private Unix socket to a NATS broker.
func Serve(ctx context.Context, socketPath, brokerAddress string, mode os.FileMode) error {
	info, err := os.Lstat(socketPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	case info.Mode()&os.ModeSocket == 0:
		return errors.New("NATS relay path is not a Unix socket")
	default:
		if err := os.Remove(socketPath); err != nil {
			return err
		}
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := os.Chmod(socketPath, mode); err != nil {
		return err
	}
	stopListener := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stopListener()

	for {
		client, err := listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go relayNATSConnection(ctx, client, brokerAddress)
	}
}

// relayNATSConnection copies both halves of a connection without terminating TLS.
func relayNATSConnection(ctx context.Context, client *net.UnixConn, brokerAddress string) {
	defer client.Close()
	dialer := net.Dialer{Timeout: 5 * time.Second}
	broker, err := dialer.DialContext(ctx, "tcp", brokerAddress)
	if err != nil {
		return
	}
	defer broker.Close()
	stopConnections := context.AfterFunc(ctx, func() {
		_ = client.Close()
		_ = broker.Close()
	})
	defer stopConnections()

	reply := make(chan struct{})
	go func() {
		defer close(reply)
		_, _ = io.Copy(client, broker)
		_ = client.CloseWrite()
	}()
	_, _ = io.Copy(broker, client)
	_ = broker.(*net.TCPConn).CloseWrite()
	<-reply
}
