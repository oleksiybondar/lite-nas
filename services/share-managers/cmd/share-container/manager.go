package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"
)

const (
	runtimePath        = "/run/lite-nas-sharing"
	serverReadyPath    = runtimePath + "/ready"
	managerRuntimePath = runtimePath + "/manager"
	managerSocketPath  = managerRuntimePath + "/control.sock"
	managerLockPath    = managerRuntimePath + "/lifecycle.lock"
	managerStopTimeout = 12 * time.Second
)

// runManager supervises one manager as its dedicated UID and GID.
func runManager(ctx context.Context, protocol string) error {
	credentials, err := managerCredentials(protocol)
	if err != nil {
		return err
	}
	uid, gid := int(credentials.Credential.Uid), int(credentials.Credential.Gid)
	if os.Geteuid() != uid || os.Getegid() != gid {
		return errors.New("manager process requires its dedicated UID and GID")
	}
	groups, err := os.Getgroups()
	if err != nil {
		return err
	}
	for _, group := range groups {
		if group != gid {
			return errors.New("manager process has an unexpected supplementary group")
		}
	}
	var stopConnection *net.UnixConn
	defer func() {
		if stopConnection != nil {
			_ = stopConnection.Close()
		}
	}()
	lock, err := os.OpenFile(managerLockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock sharing manager lifecycle: %w", err)
	}
	if err := os.Remove(managerSocketPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: managerSocketPath, Net: "unix"})
	if err != nil {
		return err
	}
	defer listener.Close()
	// The root-owned runtime parent and its manager-private child directory
	// grant access to this socket only to the manager account.
	command := exec.Command("/usr/local/bin/" + protocol + "-manager")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	stopRequests := make(chan *net.UnixConn, 1)
	go func() {
		if connection, err := listener.AcceptUnix(); err == nil {
			stopRequests <- connection
		}
	}()

	select {
	case err := <-done:
		return errors.Join(errors.New("sharing manager exited"), err)
	case stopConnection = <-stopRequests:
		_ = listener.Close()
	case <-ctx.Done():
	}
	return terminateManager(command, done)
}

// terminateManager gives the Go manager time to drain its NATS subscription.
func terminateManager(command *exec.Cmd, done <-chan error) error {
	_ = command.Process.Signal(syscall.SIGTERM)
	timer := time.NewTimer(managerStopTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		_ = command.Process.Kill()
		<-done
		return errors.New("sharing manager exceeded shutdown timeout")
	}
}

// stopManager asks the supervisor to stop and waits until its child has exited.
// An absent socket covers a manager that never started or already stopped.
func stopManager(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, managerStopTimeout+2*time.Second)
	defer cancel()
	connection, err := (&net.Dialer{}).DialContext(ctx, "unix", managerSocketPath)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return nil
	}
	if err != nil {
		return err
	}
	defer connection.Close()
	deadline, _ := ctx.Deadline()
	if err := connection.SetReadDeadline(deadline); err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, connection)
	return err
}
