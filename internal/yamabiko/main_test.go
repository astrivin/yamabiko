// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"slices"
	"testing"

	"github.com/AFK-in-RL/tsubasa/conf"
)

func TestTUNCleanup(t *testing.T) {
	for _, tc := range []struct {
		name      string
		installed []string
		want      []string
	}{
		{"before client", []string{"engine"}, []string{"stop", "engine"}},
		{"IPv6 failure", []string{"engine", "routes"}, []string{"stop", "desk", "wires", "routes", "engine"}},
		{"gateway failure", []string{"engine", "routes", "IPv6", "DNS"}, []string{"stop", "desk", "wires", "DNS", "IPv6", "routes", "engine"}},
		{"cancel", []string{"engine", "routes", "IPv6", "DNS", "gateway"}, []string{"stop", "desk", "wires", "gateway", "DNS", "IPv6", "routes", "engine"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var got []string
			record := func(name string) func() {
				return func() {
					if ctx.Err() == nil {
						t.Fatalf("%s ran before cancellation", name)
					}
					got = append(got, name)
				}
			}
			c := tunCleanup{stop: func() { cancel(); got = append(got, "stop") }}
			if tc.name != "before client" {
				c.waitDesk, c.waitWires = record("desk"), record("wires")
			}
			for _, name := range tc.installed {
				c.add(record(name))
			}
			if tc.name == "cancel" {
				cancel()
			}
			c.close()
			if !slices.Equal(got, tc.want) {
				t.Fatalf("cleanup order %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseExits(t *testing.T) {
	// exits + active: active must be moved first (numeric addrs avoid DNS).
	d, err := conf.Parse([]byte("exits = [\"tokyo=127.0.0.1:15300\", \"osaka=127.0.0.2:15300\"]\nactive = \"osaka\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	names, addrs, err := parseExits(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || len(addrs) != 2 {
		t.Fatalf("got names=%v addrs=%d", names, len(addrs))
	}
	if names[0] != "osaka" {
		t.Fatalf("active 'osaka' should be first, got %v", names)
	}

	// server fallback: name = address.
	d2, _ := conf.Parse([]byte("server = \"127.0.0.1:9999\"\n"))
	n2, a2, err := parseExits(d2)
	if err != nil || len(n2) != 1 || n2[0] != "127.0.0.1:9999" || len(a2) != 1 {
		t.Fatalf("server fallback: names=%v err=%v", n2, err)
	}

	// malformed exit and no-exit cases must error.
	if _, _, err := parseExits(mustDoc(t, "exits = [\"noequals\"]\n")); err == nil {
		t.Fatal("expected error for exit without '='")
	}
	if _, _, err := parseExits(mustDoc(t, "mtu = 1400\n")); err == nil {
		t.Fatal("expected error when no exits/server configured")
	}
}

func TestParseYamabikoTransport(t *testing.T) {
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"", "udp", true},
		{" UDP ", "udp", true},
		{"tcp", "tcp", true},
		{"auto", "auto", true},
		{"faketcp", "faketcp", true},
		{"faketcp-auto", "faketcp-auto", true},
		{"bogus", "", false},
	}
	for _, c := range cases {
		got, err := parseYamabikoTransport(c.raw)
		if c.ok && (err != nil || got != c.want) {
			t.Fatalf("parseYamabikoTransport(%q) = %q, %v; want %q", c.raw, got, err, c.want)
		}
		if !c.ok && err == nil {
			t.Fatalf("parseYamabikoTransport(%q) should fail", c.raw)
		}
	}
}

func TestRelayTransportForYamabiko(t *testing.T) {
	for _, c := range []struct {
		yamabiko string
		relay    string
	}{
		{"udp", "udp"},
		{"tcp", "udp"},
		{"auto", "udp"},
		{"faketcp", "faketcp"},
		{"faketcp-auto", "auto"},
	} {
		if got := relayTransportForYamabiko(c.yamabiko); got != c.relay {
			t.Fatalf("relayTransportForYamabiko(%q) = %q, want %q", c.yamabiko, got, c.relay)
		}
	}
}

func mustDoc(t *testing.T, s string) *conf.Doc {
	t.Helper()
	d, err := conf.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}
