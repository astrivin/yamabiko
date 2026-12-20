// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/AFK-in-RL/tsubasa/conf"
)

// RunProxy runs the proxy mode of a configuration given as text: what the
// command does for a file that sets socks-listen or tcp-forward. A tunnel to
// the exit carries what those local listeners receive. No adapter is opened,
// no route or setting of the system changed. UDP needs only ordinary sockets;
// fake-TCP needs raw-socket and firewall privileges. This is
// the part of the client a program on a phone can run inside itself.
//
// It returns when ctx is done (nil) or when the proxy cannot start or go on
// (the reason). ready, when not nil, is called once the proxy is listening,
// with the SOCKS address, or the first forward's when there is no SOCKS
// listener. Messages go to the standard logger, as the command's do.
//
// The configuration is the command's, with these limits: it must set
// socks-listen or tcp-forward and name its exit under exits/server (nodes are
// not taken yet). The keys of the proxy for other devices are read once
// (there is no file to watch), and the password comes from the text or from
// TSUBASA_PASSWORD.
func RunProxy(ctx context.Context, config []byte, ready func(listening net.Addr)) error {
	doc, err := conf.Parse(config)
	if err != nil {
		return err
	}
	listen := strings.TrimSpace(doc.Str("socks-listen", ""))
	if listen == "" && len(doc.Strs("tcp-forward")) == 0 {
		return errors.New("the configuration sets no socks-listen or tcp-forward: only the proxy mode runs this way")
	}
	pre, err := prepare(doc, false)
	if err != nil {
		return err
	}
	return runSocksMode(ctx, doc, pre.cfg, pre.addrs, pre.exitNames, listen, "", ready)
}
