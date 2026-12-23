// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package splice copies bytes between a local TCP connection and its target.
package splice

import (
	"io"
	"net"
)

// TCP propagates EOF as a half-close. Input reads from local, possibly
// through a reader holding bytes buffered while accepting a proxy request.
// The caller owns the connections and closes them on return.
func TCP(local net.Conn, input io.Reader, remote net.Conn) {
	var aborted <-chan struct{}
	if s, ok := remote.(interface{ Aborted() <-chan struct{} }); ok {
		aborted = s.Aborted()
	}
	closeBoth := func() { _ = local.Close(); _ = remote.Close() }
	done := make(chan struct{}, 2)
	copyTo := func(dst net.Conn, src io.Reader) {
		if _, err := io.Copy(dst, src); err != nil {
			closeBoth()
		} else if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = dst.Close()
		}
		done <- struct{}{}
	}
	go copyTo(remote, input)
	go copyTo(local, remote)
	// Even after remote EOF, a stream reset must interrupt a local
	// application blocked in Read or Write.
	for left := 2; left > 0; {
		select {
		case <-done:
			left--
		case <-aborted:
			aborted = nil
			closeBoth()
		}
	}
}
