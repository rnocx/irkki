//go:build !noweb

package tui

import (
	"context"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

func queryMember(n *network, self, nick string, members []webbridge.Member) bool {
	return otr.Peer(nick) && !n.state.Roster.Same(nick, self) && !strings.HasSuffix(strings.ToLower(nick), "serv") &&
		slices.ContainsFunc(members, func(m webbridge.Member) bool { return m.Nick == nick })
}

func (q webQuery) matches(n *network, meta relay.Buffer) bool {
	return q.network == n && q.generation == n.generation && meta.Local["type"] == "private" &&
		serverOf(meta) == q.server && n.state.Roster.Same(meta.Local["channel"], q.peer) &&
		(!core.IsWeeChatBackend(n.profile.Backend) || meta.Local["plugin"] == "irc")
}

func (q webQuery) relayAvailable(n *network) bool {
	meta := n.metadata[q.name]
	if n.relay == nil || !q.matches(n, meta) || meta.Hidden || meta.ID != q.remote || n.remote[q.name] != q.remote ||
		n.ids[q.remote] != q.name || meta.Local["otr_encrypted"] == "true" {
		return false
	}
	if session, ok := n.relay.(interface {
		OTRSession(relay.ID) (otr.Lock, bool)
	}); ok {
		if _, known := session.OTRSession(q.remote); known {
			return false
		}
	}
	return true
}

// Relay snapshots can arrive after /query. Publish only live lines that
// arrived after approval, including when a parked Injected buffer is reused.
func (q webQuery) visible(entries []core.Entry) []core.Entry {
	entries = entries[max(0, len(entries)-webbridge.MaxLines):]
	if q.history {
		return entries
	}
	var out []core.Entry
	start := 0
	for i, e := range entries {
		if (q.remote != 0 && (!e.Live || q.prior[e.ID])) || e.Playback {
			out = append(out, entries[start:i]...)
			start = i + 1
		}
	}
	if out == nil {
		return entries[start:]
	}
	return append(out, entries[start:]...)
}

func protectedLine(e core.Entry) bool {
	return e.Lock != otr.LockNone || strings.HasPrefix(e.Text, "[OTR]") || (strings.Contains(e.Text, "otr") && strings.HasPrefix(strings.TrimSpace(appearance.Plain(e.Text)), "=otr="))
}

// A relay opens a buffer asynchronously. A matching event only wakes the
// request. Approval still requires the original binding and a live session.
func (v *webView) queryArrived(n *network, meta relay.Buffer) {
	for ready, q := range v.queryWaiters {
		if q.matches(n, meta) {
			delete(v.queryWaiters, ready)
			close(ready)
		}
	}
}

func (v *webView) relayQuery(ctx context.Context, n *network, source *core.Buffer, dest webBinding, peer string, send func(relay.ID) error, result chan<- error) {
	if v.app.usedNicks.has(n, dest.server, peer) || !queryMember(n, dest.nick, peer, webMembers(n, source)) {
		result <- webbridge.ErrTarget
		return
	}
	original := v.targets[source]
	q := webQuery{network: n, generation: n.generation, server: dest.server, peer: peer}
	find := func() bool {
		for name, meta := range n.metadata {
			if q.matches(n, meta) {
				q.name, q.remote = name, meta.ID
				return true
			}
		}
		return false
	}
	finish := func() {
		if !v.active() || ctx.Err() != nil || n.state == nil || v.targets[source] != original || n.generation != dest.generation || !webChannel(n, source) {
			result <- webbridge.ErrTarget
			return
		}
		members := webMembers(n, source)
		binding, ok := v.webBinding(n, source, members)
		if !ok || binding != dest || !queryMember(n, binding.nick, peer, members) || !find() || q.remote <= 0 || !q.relayAvailable(n) {
			result <- webbridge.ErrTarget
			return
		}
		v.app.restoreQuery(n, q.remote)
		v.app.reopenClosedBuffer(n, q.name)
		b := n.state.Buffer(q.name)
		if b.Name != q.name || slices.ContainsFunc(b.Entries, protectedLine) {
			result <- webbridge.ErrTarget
			return
		}
		if !v.private(n, b) {
			q.prior = make(map[string]bool)
			for _, e := range b.Entries {
				if e.Live {
					q.prior[e.ID] = true
				}
			}
			v.queries[b] = q
			v.app.render()
		}
		target, ok := v.webBinding(n, b, nil)
		if !ok || target.remote != q.remote || target.server != dest.server || ctx.Err() != nil {
			result <- webbridge.ErrTarget
			return
		}
		if send == nil {
			result <- nil
			return
		}
		go func() { result <- send(target.remote) }()
	}
	client := n.relay
	opener, local := client.(interface{ OpenPlainQuery(relay.ID, string) error })
	existing := find()
	if existing && !local {
		finish()
		return
	}
	ready := make(chan struct{})
	if existing {
		close(ready)
	} else {
		if v.queryWaiters == nil {
			v.queryWaiters = make(map[chan struct{}]webQuery)
		}
		v.queryWaiters[ready] = q
	}
	go func() {
		var err error
		if local {
			err = opener.OpenPlainQuery(dest.remote, peer)
		} else {
			err = client.Input(dest.remote, "/query "+peer)
		}
		if err == nil {
			select {
			case <-ready:
			case <-ctx.Done():
				err = ctx.Err()
			case <-v.app.ctx.Done():
				return
			}
		}
		v.app.post(func() {
			delete(v.queryWaiters, ready)
			if err != nil {
				result <- webbridge.ErrTarget
				return
			}
			finish()
		})
	}()
}

// shareChat approves an open private chat for relay guests, history included,
// so they don't have to open it first. In a chat with a service, publish sends
// guests only what the service said.
func (v *webView) shareChat(n *network, b *core.Buffer) {
	if !v.chats || n.profile.Backend == "irkki" || len(b.Entries) == 0 {
		return
	}
	q := webQuery{network: n, generation: n.generation, name: b.Name, history: true}
	peer := b.Name
	if !webDirect(n) {
		meta := n.metadata[b.Name]
		if meta.Local["type"] != "private" || meta.ID <= 0 {
			return
		}
		peer = meta.Local["channel"]
		q.remote, q.server, q.peer = meta.ID, serverOf(meta), peer
	} else if (selection{n, b.Name}).isChannel() {
		return
	}
	// A chat under one of your own nicks holds lines you typed.
	if !otr.Peer(peer) || v.app.usedNicks.has(n, q.server, peer) || q.remote != 0 && !q.relayAvailable(n) {
		return
	}
	v.queries[b] = q
}

// fromService drops everything but the service's own lines, because the host's
// passwords are typed into these chats.
func fromService(entries []core.Entry, peer string) []core.Entry {
	var out []core.Entry
	for _, e := range entries {
		if strings.EqualFold(e.Author, peer) {
			out = append(out, e)
		}
	}
	return out
}

// peerName is who the chat is with. A direct chat is named after them.
func (q webQuery) peerName() string {
	if q.remote != 0 {
		return q.peer
	}
	return q.name
}

// fromPeer reports whether a transcript line was written by peer.
func fromPeer(text, peer string) bool {
	for _, prefix := range []string{"<" + peer + "> ", "* " + peer + " "} {
		if len(text) >= len(prefix) && strings.EqualFold(text[:len(prefix)], prefix) {
			return true
		}
	}
	return false
}
