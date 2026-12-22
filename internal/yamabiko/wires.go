// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import "github.com/AFK-in-RL/tsubasa/relay"

// Wait only for the owned wires. The caller has cancelled the clients,
// but their final firewall operations can still be waiting on xtables.
func waitWires(ts ...relay.Transport) {
	for _, t := range ts {
		if w, ok := t.(interface{ WireClosed() <-chan struct{} }); ok {
			if ch := w.WireClosed(); ch != nil {
				<-ch
			}
		}
	}
}

// Called after cancellation. Under mu no further starts can be added.
// A client being started or retired may own rules outside both lists.
func (l *liveClient) waitWires() {
	l.mu.Lock()
	var out []relay.Transport
	for _, r := range l.at {
		if r != nil {
			out = append(out, r.t)
		}
	}
	for _, r := range l.old {
		out = append(out, r.t)
	}
	l.mu.Unlock()
	l.transitions.Wait()
	waitWires(out...)
}
