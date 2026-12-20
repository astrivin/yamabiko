// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"net"
	"sync"
	"syscall"
	"testing"

	"github.com/AFK-in-RL/tsubasa/relay"
)

// A CLI reports a setup error and exits at once. Its wire must already be
// closed when that happens: cancelling it without waiting can leave a
// fake-TCP firewall rule behind. UDP exercises the same client lifetime
// without changing the host firewall.
func TestSocksStartupFailureClosesWire(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wire, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer wire.Close()
	cfg := relay.Config{PSK: pskFor("cleanup test password"), MaxWire: 1452}
	srv := relay.NewServer(wire, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9}, cfg)
	go srv.Run(ctx)
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	var mu sync.Mutex
	var sockets []syscall.RawConn
	cfg.Control = func(_, _ string, c syscall.RawConn) error {
		mu.Lock()
		sockets = append(sockets, c)
		mu.Unlock()
		return nil
	}
	doc := mustDoc(t, "calibrate = false\n")
	if err := runSocksMode(ctx, doc, cfg, []*net.UDPAddr{wire.LocalAddr().(*net.UDPAddr)}, []string{"test"}, busy.Addr().String(), "", nil); err == nil {
		t.Fatal("occupied SOCKS listener accepted")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sockets) == 0 {
		t.Fatal("the client opened no observed socket")
	}
	for _, c := range sockets {
		if err := c.Control(func(uintptr) {}); err == nil {
			t.Fatal("setup failure returned before the client's wire closed")
		}
	}
}
