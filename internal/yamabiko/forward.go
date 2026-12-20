// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"

	"github.com/AFK-in-RL/tsubasa/conf"
)

type tcpForward struct{ listen, target string }

// A forward-only run carries streams, so it needs no packet stack.
type forwardApp struct{ done <-chan struct{} }

func (a forwardApp) ReadPacket() ([]byte, error) { <-a.done; return nil, io.EOF }
func (forwardApp) WritePacket([]byte) error      { return nil }
func (forwardApp) Close() error                  { return nil }

// tcpForwards reads local-listen=remote-target entries. The listener has no
// authentication of its own, so it stays on this machine's loopback.
func tcpForwards(doc *conf.Doc) ([]tcpForward, error) {
	var out []tcpForward
	seen := make(map[string]bool)
	for _, raw := range doc.Strs("tcp-forward") {
		listen, target, ok := strings.Cut(raw, "=")
		listen, target = strings.TrimSpace(listen), strings.TrimSpace(target)
		if !ok {
			return nil, fmt.Errorf("tcp-forward %q must be local-listen=remote-target", raw)
		}
		if err := validateListenAddress(listen, true); err != nil {
			return nil, fmt.Errorf("tcp-forward listen %q: %w", listen, err)
		}
		if err := validateHostPort(target); err != nil {
			return nil, fmt.Errorf("tcp-forward target %q: %w", target, err)
		}
		if seen[listen] {
			return nil, fmt.Errorf("duplicate tcp-forward listener %q", listen)
		}
		seen[listen] = true
		out = append(out, tcpForward{listen, target})
	}
	return out, nil
}

// proxyMode uses no adapter: a SOCKS listener, or forwards without tun-addr.
func proxyMode(doc *conf.Doc) bool {
	return strings.TrimSpace(doc.Str("socks-listen", "")) != "" ||
		strings.TrimSpace(doc.Str("tun-addr", "")) == "" && len(doc.Strs("tcp-forward")) > 0
}

// startTCPForwards opens every listener before serving any. Every connection
// uses the session's reliable streams: the target is opened at the exit, even
// when it is 127.0.0.1. There is no fallback to a local or inner TCP dial.
func startTCPForwards(parent context.Context, doc *conf.Doc, streams streamOpener, ready func(net.Addr)) (func(), <-chan error, error) {
	rules, err := tcpForwards(doc)
	if err != nil {
		return nil, nil, err
	}
	if len(rules) == 0 {
		return func() {}, nil, nil
	}
	if streams == nil || !streams.StreamsAvailable() {
		return nil, nil, fmt.Errorf("tcp-forward needs an exit with -streams and a UDP or fake-TCP transport")
	}
	var listeners []net.Listener
	closeListeners := func() {
		for _, ln := range listeners {
			_ = ln.Close()
		}
	}
	for _, rule := range rules {
		ln, err := net.Listen("tcp", rule.listen)
		if err != nil {
			closeListeners()
			return nil, nil, fmt.Errorf("tcp-forward listen %s: %w", rule.listen, err)
		}
		listeners = append(listeners, ln)
	}
	ctx, cancel := context.WithCancel(parent)
	stopClose := context.AfterFunc(ctx, closeListeners)
	done := make(chan error, len(listeners))
	var wg sync.WaitGroup
	for i, ln := range listeners {
		target := rules[i].target
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				conn, err := ln.Accept()
				if err != nil {
					if ctx.Err() == nil {
						done <- fmt.Errorf("tcp-forward %s: %w", ln.Addr(), err)
					}
					return
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer conn.Close()
					remote, err := streams.OpenStream(target)
					if err != nil {
						log.Printf("yamabiko: tcp-forward to %s: %v", target, err)
						return
					}
					spliceForward(ctx, conn, remote)
				}()
			}
		}()
		log.Printf("yamabiko: TCP forward %s -> exit's %s", ln.Addr(), target)
	}
	if ready != nil {
		ready(listeners[0].Addr())
	}
	return func() {
		cancel()
		closeListeners()
		wg.Wait()
		stopClose()
	}, done, nil
}

// spliceForward preserves TCP half-closes: a request may end before its
// response begins. An error or cancellation closes both halves at once.
func spliceForward(ctx context.Context, local, remote net.Conn) {
	closeBoth := func() { _ = local.Close(); _ = remote.Close() }
	defer closeBoth()
	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()
	copyTo := func(dst, src net.Conn) {
		if _, err := io.Copy(dst, src); err != nil {
			closeBoth()
		} else if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = dst.Close()
		}
	}
	done := make(chan struct{})
	go func() { copyTo(remote, local); close(done) }()
	copyTo(local, remote)
	<-done
}
