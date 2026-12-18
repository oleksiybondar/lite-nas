package main

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	sharedlogger "lite-nas/shared/logger"
)

func TestBridgeReceiverFramesAndRestrictsRsyslogConnections(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	address := listener.Addr().String()
	output := make(chan logRecord, 2)
	receiver := &rsyslogReceiver{
		sources: testSources, validate: testValidator(), output: output,
		done: make(chan struct{}), log: sharedlogger.NopLogger{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go receiver.runBridge(ctx, listener, netip.MustParseAddr("127.0.0.1"))

	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)}}
	other, err := dialer.DialContext(ctx, "tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = other.Write([]byte(kernelDatagram))
	_ = other.Close()

	rsyslog, err := net.Dial("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rsyslog.Close() })
	if _, err := rsyslog.Write([]byte(authDatagram + authDatagram)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case record := <-output:
			if record.SourceID != "auth" {
				t.Fatalf("record source = %q", record.SourceID)
			}
		case <-time.After(time.Second):
			t.Fatal("receiver did not deliver a framed record")
		}
	}
	cancel()
	select {
	case <-receiver.Done():
	case <-time.After(time.Second):
		t.Fatal("cancellation did not stop the receiver")
	}
}
