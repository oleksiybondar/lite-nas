package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/go-playground/validator/v10"

	sharedlogger "lite-nas/shared/logger"
	"lite-nas/shared/workers"
)

// listenFDsStart is the first file descriptor passed by systemd socket
// activation (SD_LISTEN_FDS_START).
const listenFDsStart = 3

// readRetryDelay bounds the loop rate when the socket reports a transient
// read error, so a persistent fault cannot spin the receiver.
const readRetryDelay = 100 * time.Millisecond

// activatedDatagramSocket adopts the systemd-provided socket when available;
// container deployments bind the configured path directly and set its host
// group and mode for rsyslog access.
func activatedDatagramSocket() (*net.UnixConn, error) {
	if os.Getenv("LISTEN_PID") == strconv.Itoa(os.Getpid()) && os.Getenv("LISTEN_FDS") == "1" {
		file := os.NewFile(listenFDsStart, "lite-nas-log-analysis.socket")
		defer file.Close()
		conn, err := net.FilePacketConn(file)
		if err != nil {
			return nil, err
		}
		unixConn, ok := conn.(*net.UnixConn)
		if !ok {
			_ = conn.Close()
			return nil, errors.New("activated log analysis socket is not a Unix datagram socket")
		}
		return unixConn, nil
	}

	socketPath := os.Getenv("LITE_NAS_LOG_ANALYSIS_SOCKET_PATH")
	socketGroup := os.Getenv("LITE_NAS_LOG_ANALYSIS_SOCKET_GID")
	if !filepath.IsAbs(socketPath) || filepath.Clean(socketPath) != socketPath {
		return nil, errors.New("log analysis requires a clean absolute socket path or systemd socket activation")
	}
	groupID, err := strconv.Atoi(socketGroup)
	if err != nil || groupID < 0 {
		return nil, errors.New("log analysis requires a numeric socket group ID")
	}
	if info, err := os.Lstat(socketPath); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("log analysis socket path exists and is not a socket")
		}
		if err := os.Remove(socketPath); err != nil {
			return nil, fmt.Errorf("remove stale log analysis socket: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: socketPath, Net: "unixgram"})
	if err != nil {
		return nil, err
	}
	if err := conn.SetReadBuffer(1 << 20); err != nil {
		_ = conn.Close()
		_ = os.Remove(socketPath)
		return nil, fmt.Errorf("set log analysis socket receive buffer: %w", err)
	}
	if err := os.Chown(socketPath, -1, groupID); err != nil {
		_ = conn.Close()
		_ = os.Remove(socketPath)
		return nil, fmt.Errorf("set log analysis socket group: %w", err)
	}
	if err := os.Chmod(socketPath, 0o620); err != nil {
		_ = conn.Close()
		_ = os.Remove(socketPath)
		return nil, fmt.Errorf("set log analysis socket mode: %w", err)
	}
	return conn, nil
}

// resolveSenderUIDs maps configured rsyslog account names to numeric
// identities. Missing accounts are skipped because rsyslog runs as syslog on
// Ubuntu and as root on Debian; at least one configured account must exist.
func resolveSenderUIDs(names []string) (map[uint32]bool, error) {
	senders := make(map[uint32]bool)
	for _, name := range names {
		account, err := user.Lookup(name)
		if err != nil {
			continue
		}
		uid, err := strconv.ParseUint(account.Uid, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("sender account %s has invalid uid: %w", name, err)
		}
		senders[uint32(uid)] = true
	}
	if len(senders) == 0 {
		return nil, errors.New("no configured rsyslog sender account exists")
	}
	return senders, nil
}

// rsyslogReceiver is the single producer of normalized log records. It owns
// the inherited datagram connection, accepts datagrams only from allowed
// rsyslog identities, validates the JSON contract and sends one record copy
// per selecting source into the dispatcher channel. It closes no shared
// channel; the runtime closes the output after Done.
type rsyslogReceiver struct {
	conn       *net.UnixConn
	socketPath string
	sources    []sourceSpec
	senders    map[uint32]bool
	validate   *validator.Validate
	output     chan<- logRecord
	worker     workers.BaseWorker
	done       chan struct{}
	log        sharedlogger.Logger
}

// newRsyslogReceiver enables kernel sender credentials on the socket. The
// socket unit also sets PassCredentials so datagrams queued before startup
// carry credentials; enabling it here keeps the receiver correct on its own.
func newRsyslogReceiver(conn *net.UnixConn, sources []sourceSpec, senders map[uint32]bool, output chan<- logRecord, log sharedlogger.Logger) (*rsyslogReceiver, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, err
	}
	var optErr error
	if err := raw.Control(func(fd uintptr) {
		optErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1)
	}); err != nil {
		return nil, err
	}
	if optErr != nil {
		return nil, optErr
	}
	ownedSocketPath := ""
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		ownedSocketPath = os.Getenv("LITE_NAS_LOG_ANALYSIS_SOCKET_PATH")
	}
	receiver := &rsyslogReceiver{
		conn: conn, socketPath: ownedSocketPath, sources: sources, senders: senders,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		output:   output, done: make(chan struct{}), log: log,
	}
	receiver.worker = workers.NewBaseWorker(receiver.run)
	return receiver, nil
}

// Start launches the datagram reader under the service context.
func (r *rsyslogReceiver) Start(ctx context.Context) { r.worker.Start(ctx) }

// Done closes after the last record send; the runtime then closes dispatch input.
func (r *rsyslogReceiver) Done() <-chan struct{} { return r.done }

func (r *rsyslogReceiver) run(ctx context.Context) {
	defer close(r.done)
	defer func() {
		_ = r.conn.Close()
		if r.socketPath != "" {
			_ = os.Remove(r.socketPath)
		}
	}()
	// Closing this process's descriptor unblocks the read on shutdown;
	// systemd keeps its own copy of the socket open.
	stop := context.AfterFunc(ctx, func() { _ = r.conn.Close() })
	defer stop()
	data := make([]byte, maxDatagramBytes)
	oob := make([]byte, syscall.CmsgSpace(syscall.SizeofUcred))
	for {
		count, oobCount, flags, _, err := r.conn.ReadMsgUnix(data, oob)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			r.log.Error("rsyslog datagram read failed", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(readRetryDelay):
			}
			continue
		}
		records, err := r.accept(data[:count], oob[:oobCount], flags)
		if err != nil {
			r.log.Warn("rejected rsyslog datagram", "error", err)
			continue
		}
		if !r.sendRecords(ctx, records) {
			return
		}
	}
}

// sendRecords hands off normalized records until the receiver is stopped.
func (r *rsyslogReceiver) sendRecords(ctx context.Context, records []logRecord) bool {
	for _, record := range records {
		select {
		case r.output <- record:
		case <-ctx.Done():
			return false
		}
	}
	return true
}

// accept verifies the sender identity before decoding, then returns one
// normalized record per selecting source. Unselected records yield none.
func (r *rsyslogReceiver) accept(data, oob []byte, flags int) ([]logRecord, error) {
	if flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		return nil, errors.New("truncated datagram")
	}
	uid, err := senderUID(oob)
	if err != nil {
		return nil, err
	}
	if !r.senders[uid] {
		return nil, fmt.Errorf("sender uid %d is not an allowed rsyslog account", uid)
	}
	return r.normalize(data)
}

// normalize decodes a record that passed the ingress transport's sender check.
func (r *rsyslogReceiver) normalize(data []byte) ([]logRecord, error) {
	record, at, err := decodeRsyslogRecord(data, r.validate)
	if err != nil {
		return nil, err
	}
	var records []logRecord
	for _, source := range r.sources {
		if !source.selects(record) {
			continue
		}
		normalized, err := newLogRecord(source, record, at)
		if err != nil {
			return nil, err
		}
		records = append(records, normalized)
	}
	return records, nil
}

// senderUID reads the kernel-attached SCM_CREDENTIALS of one datagram. The
// kernel fills these for SO_PASSCRED receivers, so a sender cannot forge them.
func senderUID(oob []byte) (uint32, error) {
	messages, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return 0, err
	}
	for i := range messages {
		if messages[i].Header.Level != syscall.SOL_SOCKET || messages[i].Header.Type != syscall.SCM_CREDENTIALS {
			continue
		}
		credentials, err := syscall.ParseUnixCredentials(&messages[i])
		if err != nil {
			return 0, err
		}
		return credentials.Uid, nil
	}
	return 0, errors.New("datagram has no sender credentials")
}
