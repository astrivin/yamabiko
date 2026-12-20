// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/tsubasa/relay"
)

func TestTCPForwardConfig(t *testing.T) {
	t.Setenv("TSUBASA_PASSWORD", "")
	base := "password = pw\nserver = 127.0.0.1:15300\n"
	doc := mustDoc(t, base+`tcp-forward = ["127.0.0.1:18080=127.0.0.1:8080", "[::1]:12222=localhost:22"]`)
	if _, err := prepare(doc, false); err != nil {
		t.Fatalf("forward-only config: %v", err)
	}
	if !proxyMode(doc) {
		t.Fatal("forward-only config asked for an adapter")
	}
	round := mustDoc(t, composeTOML(fieldsFromDoc(doc), "pw"))
	if got := strings.Join(round.Strs("tcp-forward"), ","); got != strings.Join(doc.Strs("tcp-forward"), ",") {
		t.Fatalf("control panel changed the forwards: %s", got)
	}
	for _, rule := range []string{"127.0.0.1:80", "0.0.0.0:8080=127.0.0.1:80", "127.0.0.1:0=127.0.0.1:80", "127.0.0.1:8080=bad", "127.0.0.1:8080=127.0.0.1:0"} {
		if err := validateYamabikoDoc(mustDoc(t, base+fmt.Sprintf("tcp-forward = [%q]", rule))); err == nil {
			t.Errorf("accepted %q", rule)
		}
	}
	duplicate := base + `tcp-forward = ["127.0.0.1:18080=127.0.0.1:80", "127.0.0.1:18080=127.0.0.1:81"]`
	if err := validateYamabikoDoc(mustDoc(t, duplicate)); err == nil {
		t.Fatal("accepted duplicate listener")
	}
}

// The actual relay, with no custom server dialer: only the explicitly allowed
// loopback service can be reached. It waits for the request's FIN before
// replying, so closing the stream instead of half-closing it loses the reply.
func TestTCPForwardThroughExitAndHalfClose(t *testing.T) {
	backend, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	request := bytes.Repeat([]byte("request through a forward\n"), 4000)
	response := bytes.Repeat([]byte("response after half-close\n"), 5000)
	served := make(chan error, 1)
	go func() {
		c, err := backend.Accept()
		if err != nil {
			served <- err
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(15 * time.Second))
		got, err := io.ReadAll(c)
		if err == nil && !bytes.Equal(got, request) {
			err = fmt.Errorf("received %d request bytes, want %d", len(got), len(request))
		}
		if err == nil {
			_, err = c.Write(response)
		}
		served <- err
	}()
	c, stop := testForwardThroughExit(t, backend.Addr().String())
	defer stop()
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := c.Write(request); err != nil {
		t.Fatal(err)
	}
	if err := c.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(c)
	if err != nil || !bytes.Equal(got, response) {
		t.Fatalf("forwarded response: %d bytes, %v; want %d bytes", len(got), err, len(response))
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}

func TestTCPForwardCancellationClosesAnIdleConnection(t *testing.T) {
	backend, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	c, stop := testForwardThroughExit(t, backend.Addr().String())
	defer c.Close()
	if _, err := c.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	accepted := make(chan net.Conn, 1)
	go func() {
		peer, _ := backend.Accept()
		accepted <- peer
	}()
	select {
	case peer := <-accepted:
		if peer == nil {
			t.Fatal("backend did not accept")
		}
		defer peer.Close()
	case <-time.After(10 * time.Second):
		t.Fatal("forward did not reach the backend")
	}
	stop()
	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("cancelled forward still reads")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("cancelled forward left the connection open")
	}
}

// A local RST must stop the target, not leave its download acknowledged and
// discarded by a stream whose read side was merely closed.
func TestTCPForwardResetStopsTheRemoteSender(t *testing.T) {
	backend, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	c, stop := testForwardThroughExit(t, backend.Addr().String())
	defer stop()
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	_ = backend.(*net.TCPListener).SetDeadline(time.Now().Add(10 * time.Second))
	peer, err := backend.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.ReadFull(peer, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() {
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		payload := make([]byte, 4096)
		for range tick.C {
			if _, err := peer.Write(payload); err != nil {
				ended <- err
				return
			}
		}
	}()
	if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLinger(0); err != nil {
		t.Fatal(err)
	}
	c.Close()
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("the target keeps sending after the local connection was reset")
	}
}

func testForwardThroughExit(t *testing.T, target string) (*net.TCPConn, func()) {
	t.Helper()
	t.Setenv("TSUBASA_PASSWORD", "")
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	wire, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wire.Close() })
	const password = "forward integration test password"
	srv := relay.NewServer(wire, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9}, relay.Config{
		PSK: pskFor(password), MaxWire: 1452, Streams: true,
		StreamAllow: []netip.AddrPort{netip.MustParseAddrPort(target)},
	})
	go srv.Run(ctx)
	listen := freeTCPAddr(t)
	text := fmt.Sprintf("password = %q\nserver = %q\ncalibrate = false\nwindow = none\ntcp-forward = [%q]\n", password, wire.LocalAddr(), listen+"="+target)
	done := make(chan error, 1)
	ready := make(chan net.Addr, 1)
	go func() { done <- RunProxy(ctx, []byte(text), func(a net.Addr) { ready <- a }) }()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("forward stopped at startup: %v", err)
	case <-time.After(15 * time.Second):
		t.Fatal("forward did not listen")
	}
	conn, err := net.DialTimeout("tcp", listen, time.Second)
	if err != nil {
		t.Fatalf("forward did not accept: %v", err)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("forward stop: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("forward did not stop after cancellation")
		}
		if c, err := net.DialTimeout("tcp", listen, time.Second); err == nil {
			c.Close()
			t.Error("forward listener remains after cancellation")
		}
	}
	t.Cleanup(stop)
	return conn.(*net.TCPConn), stop
}

type readyForwardStreams struct{}

func (readyForwardStreams) StreamsAvailable() bool { return true }
func (readyForwardStreams) OpenStream(string) (net.Conn, error) {
	return nil, relay.ErrNoStreams
}

func TestTCPForwardStartupRollsBackListeners(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	first := freeTCPAddr(t)
	doc, err := conf.Parse([]byte(fmt.Sprintf("tcp-forward = [%q, %q]", first+"=127.0.0.1:80", busy.Addr().String()+"=127.0.0.1:81")))
	if err != nil {
		t.Fatal(err)
	}
	if stop, _, err := startTCPForwards(context.Background(), doc, readyForwardStreams{}, nil); err == nil {
		stop()
		t.Fatal("occupied port accepted")
	}
	ln, err := net.Listen("tcp", first)
	if err != nil {
		t.Fatalf("first listener was not rolled back: %v", err)
	}
	ln.Close()
	if _, _, err := startTCPForwards(context.Background(), doc, nil, nil); err == nil {
		t.Fatal("forward started without streams")
	}
}
