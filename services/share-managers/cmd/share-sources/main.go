// Command share-sources mounts individual NAS directories in the host mount namespace.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"gopkg.in/ini.v1"

	"lite-nas/services/share-managers/internal/sharesource"
)

// broker owns one protocol's mounts and accepts only its enrolled service identity.
type broker struct {
	uid, gid             int
	stage, state, socket string
	protected            []string
}

// main starts the host-side broker for one protocol.
func main() {
	if len(os.Args) != 2 || (os.Args[1] != "samba" && os.Args[1] != "nfs") {
		log.Fatal("expected samba or nfs")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	b, err := loadBroker(os.Args[1])
	if err == nil {
		err = b.serve(ctx)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// loadBroker reads the service identity and root-owned protection policy.
func loadBroker(protocol string) (broker, error) {
	account, err := user.Lookup("lite-nas-" + protocol + "-manager")
	if err != nil {
		return broker{}, err
	}
	uid, errUID := strconv.Atoi(account.Uid)
	gid, errGID := strconv.Atoi(account.Gid)
	if errUID != nil || errGID != nil || uid <= 0 || gid <= 0 {
		return broker{}, errors.New("invalid sharing service identity")
	}
	config, err := ini.Load("/etc/lite-nas/" + protocol + "-manager.conf")
	if err != nil {
		return broker{}, err
	}
	// The broker's own state and critical kernel/device trees must never be attached.
	protected := []string{"/proc", "/sys", "/dev", "/run", "/var/lib/lite-nas"}
	for _, entry := range config.Section("sharing").Key("protected_paths").Strings(",") {
		path := strings.TrimSpace(entry)
		if path == "" {
			continue
		}
		if !sharesource.ValidPath(path) && path != "/" {
			return broker{}, errors.New("invalid protected share path")
		}
		protected = append(protected, path)
	}
	runtime := "/run/lite-nas-share-sources-" + protocol
	return broker{
		uid: uid, gid: gid, stage: filepath.Join(runtime, "mounts"),
		state:  "/var/lib/lite-nas/share-sources-" + protocol,
		socket: filepath.Join(runtime, "control", "broker.sock"), protected: protected,
	}, nil
}

// serve prepares a shared mount subtree, restores attachments and handles one bounded request at a time.
func (b broker) serve(ctx context.Context) error {
	if err := b.prepare(); err != nil {
		return err
	}
	if err := os.Remove(b.socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: b.socket, Net: "unix"})
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := os.Chown(b.socket, 0, b.gid); err != nil {
		return err
	}
	if err := os.Chmod(b.socket, 0o660); err != nil {
		return err
	}
	if err := notifyReady(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	for ctx.Err() == nil {
		conn, err := listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			return err
		}
		b.handle(conn)
	}
	return nil
}

// notifyReady completes systemd ordering only after mounts and the control socket are ready.
func notifyReady() error {
	address := os.Getenv("NOTIFY_SOCKET")
	if address == "" {
		return nil
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: address, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write([]byte("READY=1"))
	return err
}

// prepare establishes the shared parent and restores permanent attachments.
func (b broker) prepare() error {
	for _, path := range []string{b.stage, filepath.Join(b.stage, ".paths"), filepath.Dir(b.socket)} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(b.state, 0o700); err != nil {
		return err
	}
	mounted, err := isMount(b.stage)
	if err != nil {
		return err
	}
	if !mounted {
		if err := unix.Mount(b.stage, b.stage, "", unix.MS_BIND, ""); err != nil {
			return fmt.Errorf("make share staging a mount: %w", err)
		}
	}
	if err := unix.Mount("", b.stage, "", unix.MS_SHARED, ""); err != nil {
		return fmt.Errorf("share mount staging with containers: %w", err)
	}
	records, err := os.ReadDir(b.state)
	if err != nil {
		return err
	}
	for _, record := range records {
		if record.IsDir() || len(record.Name()) != 64 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(b.state, record.Name()))
		if err != nil {
			return err
		}
		path := string(data)
		if record.Name() != sharesource.ID(path) || b.check(path) != "" {
			log.Printf("skipped disallowed share source %s", record.Name())
			continue
		}
		if _, err := b.mount(path); err != nil {
			log.Printf("could not restore share source %s: %v", record.Name(), err)
		}
	}
	return nil
}

// handle authenticates the peer before processing a single limited JSON message.
func (b broker) handle(conn *net.UnixConn) {
	defer conn.Close()
	if !allowedPeer(conn, b.uid) {
		return
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	decoder := json.NewDecoder(io.LimitReader(conn, 32*1024))
	decoder.DisallowUnknownFields()
	var request sharesource.Request
	if err := decoder.Decode(&request); err != nil {
		return
	}
	response := sharesource.Response{Error: b.check(request.Path)}
	if response.Error == "" {
		var err error
		if request.Release {
			err = b.release(request.Path)
		} else {
			response.Created, err = b.mount(request.Path)
		}
		if err != nil {
			response.Error = sharesource.Failed
			if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
				response.Error = sharesource.Invalid
			}
			log.Printf("share attachment %s: %v", sharesource.ID(request.Path), err)
		}
	}
	_ = json.NewEncoder(conn).Encode(response)
}

// allowedPeer verifies the kernel-reported UID independently of socket group permissions.
func allowedPeer(conn *net.UnixConn, uid int) bool {
	raw, err := conn.SyscallConn()
	if err != nil {
		return false
	}
	var cred *unix.Ucred
	if err := raw.Control(func(fd uintptr) {
		cred, _ = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return false
	}
	return cred != nil && cred.Uid == uint32(uid)
}

// check prevents protected paths from being mounted directly or through an ancestor.
func (b broker) check(path string) string {
	if !sharesource.ValidPath(path) {
		return sharesource.Invalid
	}
	for _, protected := range b.protected {
		if sharesource.Overlaps(path, protected) {
			return sharesource.Protected
		}
	}
	return ""
}

// mount attaches a pinned directory as a nonrecursive, hardened bind and persists its source.
func (b broker) mount(path string) (bool, error) {
	id := sharesource.ID(path)
	target := filepath.Join(b.stage, id)
	record := filepath.Join(b.state, id)
	display := filepath.Join(b.stage, ".paths", id)
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{
		Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return false, err
	}
	defer unix.Close(fd)
	if err := os.MkdirAll(target, 0o700); err != nil {
		return false, err
	}
	mounted, err := isMount(target)
	if err != nil {
		return false, err
	}
	if mounted {
		data, err := os.ReadFile(record)
		if err != nil || string(data) != path {
			return false, errors.New("existing attachment does not match its saved source")
		}
		return false, os.WriteFile(display, data, 0o644)
	}
	tree, err := unix.OpenTree(fd, "", unix.OPEN_TREE_CLONE|unix.OPEN_TREE_CLOEXEC|unix.AT_EMPTY_PATH)
	if err != nil {
		return false, err
	}
	defer unix.Close(tree)
	attrs := unix.MountAttr{
		Attr_set:    unix.MOUNT_ATTR_NOSUID | unix.MOUNT_ATTR_NODEV | unix.MOUNT_ATTR_NOEXEC | unix.MOUNT_ATTR_NOSYMFOLLOW,
		Propagation: unix.MS_PRIVATE,
	}
	if err := unix.MountSetattr(tree, "", unix.AT_EMPTY_PATH, &attrs); err != nil {
		return false, err
	}
	if err := unix.MoveMount(tree, "", unix.AT_FDCWD, target, unix.MOVE_MOUNT_F_EMPTY_PATH); err != nil {
		return false, err
	}
	if err := saveRecord(record, path); err != nil {
		_ = unix.Unmount(target, 0)
		return false, err
	}
	if err := os.WriteFile(display, []byte(path), 0o644); err != nil {
		_ = b.release(path)
		return false, err
	}
	return true, nil
}

// saveRecord replaces the record atomically so a crash cannot leave a partial path.
func saveRecord(record, path string) error {
	file, err := os.CreateTemp(filepath.Dir(record), ".source-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(path)
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), record)
}

// release removes an attachment created for a failed share operation.
func (b broker) release(path string) error {
	id := sharesource.ID(path)
	record := filepath.Join(b.state, id)
	if data, err := os.ReadFile(record); err != nil || string(data) != path {
		return errors.New("no matching attachment to release")
	}
	target := filepath.Join(b.stage, id)
	if err := unix.Unmount(target, unix.MNT_DETACH); err != nil {
		return err
	}
	return errors.Join(os.Remove(record), os.Remove(filepath.Join(b.stage, ".paths", id)), os.Remove(target))
}

// isMount detects a mount even when its source is on the parent's filesystem.
func isMount(path string) (bool, error) {
	var target, parent unix.Statx_t
	for name, info := range map[string]*unix.Statx_t{path: &target, filepath.Dir(path): &parent} {
		if err := unix.Statx(unix.AT_FDCWD, name, 0, unix.STATX_MNT_ID, info); err != nil {
			return false, err
		}
		if info.Mask&unix.STATX_MNT_ID == 0 {
			return false, errors.New("kernel did not report mount IDs")
		}
	}
	return target.Mnt_id != parent.Mnt_id, nil
}
