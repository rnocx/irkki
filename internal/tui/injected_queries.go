package tui

import (
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

// Desktop stores the closure on the child network, the terminal uses the
// fully qualified buffer name. Prefer the stable server ID over its old label.
func (n *network) queryClosed(b relay.Buffer) bool {
	if n.closed.Has(n.state.Roster, b.Name) {
		return true
	}
	settings, ok := n.profile.NetworkSettings["relay:id:"+b.Local["server_id"]]
	if !ok {
		settings = n.profile.NetworkSettings["relay:irc:"+b.Local["server"]]
	}
	return core.ClosedBuffers(settings.Closed).Has(n.state.Roster, b.Local["channel"])
}

// Restore a parked snapshot without selecting the conversation on incoming mail.
func (a *app) restoreQuery(n *network, id relay.ID) {
	b, ok := n.parkedQueries[id]
	if !ok {
		return
	}
	delete(n.parkedQueries, id)
	a.reopenClosedBuffer(n, b.Name)
	n.state.Buffer(b.Name)
	a.relayBuffer(n, b)
}
