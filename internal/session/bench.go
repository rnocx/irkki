package session

import (
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

// IngestLine files one parsed server line the way a live connection's reader
// does: the script filter first (without the lock), then handleIRC under the
// manager lock, then a request for a new frame. exec, when set, is told how long handleIRC took. The benchmark uses it to feed
// scripted traffic through the real receive path without a socket.
func (n *Network) IngestLine(m irc.Message, exec func(time.Duration)) {
	if h := n.m.Hooks; h != nil && (m.Command == "PRIVMSG" || m.Command == "NOTICE") {
		var drop bool
		if m, drop = h.FilterIRC(n.Profile.ID, n.Profile.Name, m); drop {
			return
		}
	}
	n.m.Update(func() {
		t := time.Now()
		n.handleIRC(n.Gen, irc.Event{Message: m})
		if exec != nil {
			exec(time.Since(t))
		}
	})
}
