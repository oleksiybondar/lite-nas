package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"time"

	"github.com/go-playground/validator/v10"

	sharedlogger "lite-nas/shared/logger"
	"lite-nas/shared/workers"
)

// configuredRsyslogReceiver chooses the private bridge listener for containers
// and keeps the activated Unix socket available for native installations.
func configuredRsyslogReceiver(sources []sourceSpec, senderUsers []string, output chan<- logRecord, log sharedlogger.Logger) (*rsyslogReceiver, error) {
	if address := os.Getenv("LITE_NAS_LOG_ANALYSIS_LISTEN"); address != "" {
		return newBridgeRsyslogReceiver(address, os.Getenv("LITE_NAS_LOG_ANALYSIS_PEER"), sources, output, log)
	}
	senders, err := resolveSenderUIDs(senderUsers)
	if err != nil {
		return nil, err
	}
	conn, err := activatedDatagramSocket()
	if err != nil {
		return nil, err
	}
	receiver, err := newRsyslogReceiver(conn, sources, senders, output, log)
	if err != nil {
		_ = conn.Close()
		if socketPath := os.Getenv("LITE_NAS_LOG_ANALYSIS_SOCKET_PATH"); socketPath != "" {
			_ = os.Remove(socketPath)
		}
	}
	return receiver, err
}

// newBridgeRsyslogReceiver listens on the dedicated bridge's container address.
// The host firewall restricts connections to the rsyslog accounts on that bridge.
func newBridgeRsyslogReceiver(address, allowedPeer string, sources []sourceSpec, output chan<- logRecord, log sharedlogger.Logger) (*rsyslogReceiver, error) {
	endpoint, err := netip.ParseAddrPort(address)
	if err != nil || !endpoint.Addr().Is4() || endpoint.Addr().IsUnspecified() || endpoint.Port() == 0 {
		return nil, errors.New("rsyslog bridge requires a specific IPv4 address and TCP port")
	}
	peer, err := netip.ParseAddr(allowedPeer)
	if err != nil || !peer.Is4() || peer.IsUnspecified() {
		return nil, errors.New("rsyslog bridge requires a specific IPv4 sender")
	}
	listener, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(endpoint))
	if err != nil {
		return nil, fmt.Errorf("listen for rsyslog forwarding: %w", err)
	}
	receiver := &rsyslogReceiver{
		sources: sources, validate: validator.New(validator.WithRequiredStructEnabled()),
		output: output, done: make(chan struct{}), log: log,
	}
	receiver.worker = workers.NewBaseWorker(func(ctx context.Context) {
		receiver.runBridge(ctx, listener, peer)
	})
	return receiver, nil
}

// runBridge accepts the single forwarding action and reconnects after EOF.
func (r *rsyslogReceiver) runBridge(ctx context.Context, listener *net.TCPListener, peer netip.Addr) {
	defer close(r.done)
	defer listener.Close()
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()

	for {
		conn, err := listener.AcceptTCP()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			r.log.Error("rsyslog bridge accept failed", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(readRetryDelay):
			}
			continue
		}
		if conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr() == peer {
			r.readBridgeRecords(ctx, conn)
		} else {
			r.log.Warn("rejected rsyslog bridge peer", "address", conn.RemoteAddr().String())
		}
		_ = conn.Close()
	}
}

// readBridgeRecords processes bounded newline-framed JSON from rsyslog.
func (r *rsyslogReceiver) readBridgeRecords(ctx context.Context, conn *net.TCPConn) {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, maxDatagramBytes+1), maxDatagramBytes+1)
	for scanner.Scan() {
		records, err := r.normalize(scanner.Bytes())
		if err != nil {
			r.log.Warn("rejected rsyslog bridge record", "error", err)
			continue
		}
		if !r.sendRecords(ctx, records) {
			return
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		r.log.Warn("rsyslog bridge read failed", "error", err)
	}
}
