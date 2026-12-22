// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
)

type closingWire struct {
	relay.Transport
	closed chan struct{}
}

func (w closingWire) WireClosed() <-chan struct{} { return w.closed }

// A firewall operation can outlast the old two-second exit timer.
func TestStoppingWaitsForTheWiresToClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		soon := closingWire{closed: make(chan struct{})}
		slow := closingWire{closed: make(chan struct{})}
		time.AfterFunc(150*time.Millisecond, func() { close(soon.closed) })
		time.AfterFunc(3*time.Second, func() { close(slow.closed) })
		waitWires(nil, soon, closingWire{}, slow)
		select {
		case <-slow.closed:
		default:
			t.Fatal("returned before the last wire released its firewall rule")
		}
	})
}

type startingWire struct {
	closingWire
	started chan struct{}
}

func (w startingWire) Start(ctx context.Context) error {
	close(w.started)
	<-ctx.Done()
	return ctx.Err()
}

func TestShutdownWaitsForPendingLane(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		mux := relay.NewTunMuxOn(&fakeDev{})
		live := newLiveClient(ctx, mux, []string{"a", "b"}, true, closingWire{}, mux.Port(), cancel, "a")
		next := startingWire{closingWire{closed: make(chan struct{})}, make(chan struct{})}
		live.build = func(string, *relay.TunPort) (relay.Transport, int, error) { return next, 1, nil }
		live.setLanes(map[string]string{"extra": "b"}, nil)
		<-next.started
		cancel()
		done := make(chan struct{})
		go func() { live.waitWires(); close(done) }()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("shutdown skipped a lane that was still starting")
		default:
		}
		close(next.closed)
		<-done
	})
}
