// Command web-ingress forwards host web connections to Nginx over the host bridge.
package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"path/filepath"
	"strings"
	"time"
)

const nginxAddress = "172.30.82.2"

var tailnet = netip.MustParsePrefix("100.64.0.0/10")

// main opens the existing host web ports and bounds concurrent proxy connections.
func main() {
	listeners := make([]*net.TCPListener, 0, 3)
	for _, binding := range []struct {
		network string
		address string
	}{
		{"tcp4", "127.0.0.1:80"},
		{"tcp6", "[::1]:80"},
		{"tcp4", "0.0.0.0:443"},
	} {
		address, err := net.ResolveTCPAddr(binding.network, binding.address)
		if err != nil {
			log.Fatal(err)
		}
		listener, err := net.ListenTCP(binding.network, address)
		if err != nil {
			log.Fatal(err)
		}
		listeners = append(listeners, listener)
	}

	slots := make(chan struct{}, 512)
	failures := make(chan error, len(listeners))
	for _, listener := range listeners {
		go func() {
			failures <- serve(listener, slots)
		}()
	}
	log.Fatal(<-failures)
}

// serve applies one aggregate connection limit across HTTP and HTTPS.
func serve(listener *net.TCPListener, slots chan struct{}) error {
	for {
		client, err := listener.AcceptTCP()
		if err != nil {
			return err
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				forward(client)
			}()
		default:
			_ = client.Close()
		}
	}
}

// forward preserves peer and local addresses and relays the stream without terminating TLS.
func forward(client *net.TCPConn) {
	defer client.Close()
	peer := client.RemoteAddr().(*net.TCPAddr).AddrPort()
	local := client.LocalAddr().(*net.TCPAddr).AddrPort()
	address := peer.Addr().Unmap()
	destination := local.Addr().Unmap()
	port := local.Port()
	if port == 443 && !tailnet.Contains(address) && physicalDestination(destination) {
		port = 8443
	}
	connection, err := net.DialTimeout("tcp4", fmt.Sprintf("%s:%d", nginxAddress, port), 3*time.Second)
	if err != nil {
		return
	}
	upstream := connection.(*net.TCPConn)
	defer upstream.Close()

	family := "TCP4"
	if address.Is6() {
		family = "TCP6"
	}
	if err := upstream.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return
	}
	if _, err := fmt.Fprintf(upstream, "PROXY %s %s %s %d %d\r\n", family, address, destination, peer.Port(), local.Port()); err != nil {
		return
	}
	if err := upstream.SetWriteDeadline(time.Time{}); err != nil {
		return
	}

	done := make(chan struct{})
	go func() {
		copyStream(upstream, client)
		close(done)
	}()
	copyStream(client, upstream)
	<-done
}

// copyStream propagates EOF without cutting off the opposite direction.
func copyStream(destination, source *net.TCPConn) {
	if _, err := io.Copy(destination, source); err != nil {
		_ = destination.Close()
		_ = source.Close()
		return
	}
	_ = destination.CloseWrite()
}

// physicalDestination verifies that the accepted local address belongs to a physical host interface.
func physicalDestination(local netip.Addr) bool {
	if !local.IsGlobalUnicast() {
		return false
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range interfaces {
		device, err := filepath.EvalSymlinks(filepath.Join("/sys/class/net", iface.Name, "device"))
		if err != nil || !strings.HasPrefix(device, "/sys/devices/") || strings.HasPrefix(device, "/sys/devices/virtual/") {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			prefix, err := netip.ParsePrefix(address.String())
			if err == nil && prefix.Addr().Unmap() == local {
				return true
			}
		}
	}
	return false
}
