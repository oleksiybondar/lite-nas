// Package automationhost transports fixed automation requests over systemd sockets.
package automationhost

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"time"
)

// Call exchanges one bounded request and result with a host effect helper.
func Call(ctx context.Context, socket string, timeout time.Duration, request any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socket)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return err
	}
	var result string
	if err := json.NewDecoder(io.LimitReader(conn, 8192)).Decode(&result); err != nil {
		return err
	}
	if result != "" {
		return errors.New(result)
	}
	return nil
}

// Serve handles one connection provided by a socket-activated systemd unit.
func Serve[T any](lockPath string, apply func(T) error) error {
	if os.Geteuid() != 0 {
		return errors.New("automation host helper requires root")
	}
	var request T
	decoder := json.NewDecoder(io.LimitReader(os.Stdin, 1024))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&request)
	if err == nil {
		err = applyLocked(lockPath, request, apply)
	}
	var result string
	if err != nil {
		result = err.Error()
		if len(result) > 1024 {
			result = result[:1024]
		}
	}
	return errors.Join(err, json.NewEncoder(os.Stdout).Encode(result))
}

// applyLocked serializes effects across activations, including preflight and rollback.
func applyLocked[T any](path string, request T, apply func(T) error) error {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	return apply(request)
}
