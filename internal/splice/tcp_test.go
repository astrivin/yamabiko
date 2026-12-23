// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package splice

import (
	"net"
	"testing"
	"time"
)

type halfConn struct {
	net.Conn
	eof chan struct{}
}

func (c halfConn) CloseWrite() error { close(c.eof); return nil }

type target struct {
	net.Conn
	abort chan struct{}
}

func (c target) Aborted() <-chan struct{} { return c.abort }

func TestAbortAfterResponseEOF(t *testing.T) {
	a, app := net.Pipe()
	defer app.Close()
	defer a.Close()
	b, peer := net.Pipe()
	defer b.Close()
	local := halfConn{a, make(chan struct{})}
	remote := target{b, make(chan struct{})}
	done := make(chan struct{})
	go func() { TCP(local, local, remote); close(done) }()
	peer.Close()
	select {
	case <-local.eof:
	case <-time.After(time.Second):
		t.Fatal("local application did not see EOF")
	}
	// The upload still waits for local input. The stream's read side
	// already signalled EOF, so only the abort can end that wait.
	close(remote.abort)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("abort left upload waiting for the local application")
	}
}
