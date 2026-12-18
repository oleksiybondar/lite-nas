// Command share-container runs the server or manager lifecycle within one sharing container.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"strconv"
	"syscall"
	"time"
)

// main dispatches the server, independent manager, or a lifecycle check.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if len(os.Args) < 2 || len(os.Args) > 3 || (os.Args[1] != "samba" && os.Args[1] != "nfs") {
		fmt.Fprintln(os.Stderr, "expected samba or nfs, optionally followed by manager, stop-manager, or ready")
		os.Exit(2)
	}
	protocol := os.Args[1]
	var err error
	switch {
	case len(os.Args) == 2:
		err = runServer(ctx, protocol)
	case os.Args[2] == "manager":
		err = runManager(ctx, protocol)
	case os.Args[2] == "stop-manager":
		err = stopManager(ctx)
	case os.Args[2] == "ready":
		_, err = os.Stat(serverReadyPath)
	default:
		err = errors.New("unknown sharing lifecycle action")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// runServer owns the share daemon and the NFS daemon's private management bus.
func runServer(ctx context.Context, protocol string) (result error) {
	var daemon *exec.Cmd
	switch protocol {
	case "samba":
		daemon = exec.Command("/usr/sbin/smbd", "--foreground", "--no-process-group", "--debug-stdout", "--configfile=/etc/samba/smb.conf",
			"--option=interfaces=share0", "--option=bind interfaces only=yes", "--option=smb ports=445")
	case "nfs":
		daemon = exec.Command("/usr/bin/ganesha.nfsd", "-F", "-L", "STDERR", "-f", "/etc/ganesha/ganesha.conf")
		daemon.Env = append(os.Environ(), "DBUS_SYSTEM_BUS_ADDRESS=unix:path=/run/ganesha/management.sock")
	default:
		return errors.New("unknown sharing protocol")
	}
	credentials, err := managerCredentials(protocol)
	if err != nil {
		return err
	}
	if err := os.Mkdir(managerRuntimePath, 0o700); err != nil {
		return fmt.Errorf("create manager runtime directory: %w", err)
	}
	if err := os.Chown(managerRuntimePath, int(credentials.Credential.Uid), int(credentials.Credential.Gid)); err != nil {
		return fmt.Errorf("set manager runtime ownership: %w", err)
	}
	managerPath := "/usr/local/bin/" + protocol + "-manager"
	if protocol == "samba" {
		prepare := exec.CommandContext(ctx, managerPath, "--prepare")
		prepare.SysProcAttr = credentials
		prepare.Stderr = os.Stderr
		if err := prepare.Run(); err != nil {
			return fmt.Errorf("Samba manager database preparation failed: %w", err)
		}
	}
	exits := make(chan error, 2)
	var running []*exec.Cmd
	start := func(command *exec.Cmd) error {
		command.Stdout, command.Stderr = os.Stdout, os.Stderr
		if err := command.Start(); err != nil {
			return err
		}
		running = append(running, command)
		go func() { exits <- command.Wait() }()
		return nil
	}
	waited := 0
	defer func() {
		for _, process := range running {
			_ = process.Process.Signal(syscall.SIGTERM)
		}
		timer := time.NewTimer(10 * time.Second)
		defer timer.Stop()
		for waited < len(running) {
			select {
			case <-exits:
				waited++
			case <-timer.C:
				for _, process := range running {
					_ = process.Process.Kill()
				}
				result = errors.Join(result, errors.New("sharing processes exceeded shutdown timeout"))
			}
		}
	}()
	if protocol == "nfs" {
		if err := start(exec.Command("/usr/bin/dbus-daemon", "--nofork", "--nopidfile", "--config-file=/usr/local/share/lite-nas/nfs-management-bus.conf")); err != nil {
			return err
		}
		if err := waitForBus(ctx); err != nil {
			return err
		}
	}
	if err := start(daemon); err != nil {
		return err
	}
	if err := os.WriteFile(serverReadyPath, nil, 0o644); err != nil {
		return fmt.Errorf("mark share server ready: %w", err)
	}
	defer os.Remove(serverReadyPath)
	select {
	case <-ctx.Done():
		return nil
	case err := <-exits:
		waited++
		return errors.Join(errors.New("sharing process exited"), err)
	}
}

// managerCredentials validates the dedicated account against the installed identity.
func managerCredentials(protocol string) (*syscall.SysProcAttr, error) {
	account, err := user.Lookup("lite-nas-" + protocol + "-manager")
	if err != nil {
		return nil, errors.New("dedicated share manager account is absent")
	}
	uid, uidErr := strconv.ParseUint(account.Uid, 10, 32)
	gid, gidErr := strconv.ParseUint(account.Gid, 10, 32)
	if uidErr != nil || gidErr != nil || uid == 0 || gid == 0 {
		return nil, errors.New("share manager must use a non-root identity")
	}
	if expected := os.Getenv("SHARE_MANAGER_UID"); expected != "" && expected != account.Uid {
		return nil, errors.New("share manager UID does not match the deployed identity")
	}
	if expected := os.Getenv("SHARE_MANAGER_GID"); expected != "" && expected != account.Gid {
		return nil, errors.New("share manager GID does not match the deployed identity")
	}
	return &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}}}, nil
}

// waitForBus waits for the private socket before Ganesha tries to register.
func waitForBus(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		if info, err := os.Stat("/run/ganesha/management.sock"); err == nil && info.Mode()&os.ModeSocket != 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("Ganesha management bus did not start")
		case <-tick.C:
		}
	}
}
