package tui

import (
	"context"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

type webRoute struct {
	id         uint64
	generation int
}
type webQuery struct {
	network    *network
	generation int
	name       string
}
type webCursor struct {
	generation, length, dropped, unread, highlights int
	name                                            string
	remote                                          relay.ID
	last                                            core.Entry
}
type webRead struct {
	id     uint64
	cursor webCursor
}

func webDirect(n *network) bool {
	return n.status == "connected" && !n.recovery.Active && n.irc != nil &&
		(n.profile.Backend == "" || n.profile.Backend == "irc") &&
		(n.profile.Bouncer == "" || n.profile.NetworkID != "")
}

// A web query starts empty. Never inherit a terminal transcript, a relay
// query or the previous connection's approval after a reconnect.
func (v *webView) private(n *network, b *core.Buffer) bool {
	q, ok := v.queries[b]
	if !ok || q.network != n || q.generation != n.generation || q.name != b.Name ||
		!webDirect(n) || n.profile.Bouncer != "" || n.closed.Has(n.state.Roster, b.Name) {
		return false
	}
	if _, known := n.irc.OTRSession(b.Name); known {
		return false
	}
	for _, e := range b.Entries {
		if e.Lock != otr.LockNone || strings.HasPrefix(e.Text, "[OTR]") {
			return false
		}
	}
	return true
}

func webTail(n *network, b *core.Buffer) (webCursor, bool) {
	if n.status != "connected" || n.recovery.Active || len(b.Entries) == 0 ||
		(b.Unread == 0 && b.Highlights == 0) || n.closed.Has(n.state.Roster, b.Name) {
		return webCursor{}, false
	}
	last := b.Entries[len(b.Entries)-1]
	// A filtered mode event after a message should not prevent a click
	// from acknowledging the buffer. Still bind the actual terminal tail.
	if !webVisibleLine(last) {
		window := b.Entries[max(0, len(b.Entries)-webbridge.MaxLines):]
		if !slices.ContainsFunc(window, webVisibleLine) {
			return webCursor{}, false
		}
	}
	if n.grouped() {
		id := n.remote[b.Name]
		if n.relay == nil || id <= 0 || n.ids[id] != b.Name || n.metadata[b.Name].ID != id {
			return webCursor{}, false
		}
	} else if n.irc == nil {
		return webCursor{}, false
	}
	return webCursor{generation: n.generation, length: len(b.Entries), dropped: b.Dropped,
		unread: b.Unread, highlights: b.Highlights, name: b.Name, remote: n.remote[b.Name], last: last}, true
}

func (v *webView) Act(ctx context.Context, m webbridge.Action) error {
	return v.act(ctx, m, nil)
}

func (v *webView) act(ctx context.Context, m webbridge.Action, lookup *webLookup) error {
	if !m.Valid() || (m.Kind == "whois") != (lookup != nil) {
		return webbridge.ErrText
	}
	result := make(chan error, 1)
	a := v.app
	a.post(func() {
		if a.web != v || ctx.Err() != nil {
			result <- webbridge.ErrTarget
			return
		}
		for _, n := range a.networks {
			if n.state == nil || v.networks[n] != m.Network || n.status != "connected" || n.recovery.Active {
				continue
			}
			if m.Kind == "join" && m.Buffer == 0 {
				route := v.routes[n]
				if !webDirect(n) || route.generation != n.generation || route.id != m.Target {
					break
				}
				a.reopenClosedBuffer(n, m.Name)
				client := n.irc
				go func() { result <- client.Join(m.Name) }()
				return
			}
			for _, b := range n.state.Buffers {
				if v.buffers[b] != m.Buffer || (!webChannel(n, b) && !v.private(n, b)) {
					continue
				}
				if m.Kind == "read" {
					cursor, ok := webTail(n, b)
					if !ok || v.reads[b] != (webRead{m.Target, cursor}) {
						break
					}
					a.markRead(n, b)
					a.render()
					result <- nil
					return
				}
				if !webChannel(n, b) && m.Kind != "whois" && m.Kind != "nick" {
					break
				}
				members := webMembers(n, b)
				dest, ok := a.webBinding(n, b, members)
				if !ok || v.targets[b] != (webTarget{dest, m.Target}) || ctx.Err() != nil {
					break
				}
				switch m.Kind {
				case "nick", "whois":
					if lookup != nil {
						lookup.n, lookup.dest, lookup.nick = n, dest, m.Name
						if v.lookups == nil {
							v.lookups = make(map[*webLookup]bool)
						}
						v.lookups[lookup] = true
					}
					if dest.remote > 0 {
						client := n.relay
						go func() { result <- client.Input(dest.remote, "/"+m.Kind+" "+m.Name) }()
					} else {
						write := n.irc.Nick
						if lookup != nil {
							write = n.irc.Whois
						}
						go func() { result <- write(m.Name) }()
					}
					return
				case "op", "deop", "voice", "devoice", "kick":
					if !webbridge.ValidChannel(dest.channel) || !canModerate(n, dest.nick, m.Name, members) {
						break
					}
					tool, valid, err := irc.ParseTool(dest.channel, "/"+m.Kind+" "+m.Name)
					if !valid || err != nil {
						break
					}
					if dest.remote > 0 {
						client := n.relay
						go func() { result <- client.Input(dest.remote, tool.RelayCommand()) }()
					} else {
						client := n.irc
						go func() { result <- client.Tool(tool) }()
					}
					return
				case "query":
					result <- v.openQuery(n, m.Name, members)
					return
				case "part":
					if dest.remote > 0 {
						client := n.relay
						go func() { result <- client.Input(dest.remote, "/part") }()
					} else {
						client := n.irc
						go func() { result <- client.Part(dest.channel, "") }()
					}
					return
				case "join":
					if dest.remote == 0 {
						break
					}
					for name, meta := range n.metadata {
						if meta.Local["type"] == "channel" && serverOf(meta) == dest.server &&
							n.state.Roster.Same(meta.Local["channel"], m.Name) {
							a.reopenClosedBuffer(n, name)
						}
					}
					client := n.relay
					go func() { result <- client.Input(dest.remote, "/join "+m.Name) }()
					return
				}
			}
		}
		result <- webbridge.ErrTarget
	})
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return webbridge.ErrDelivery
	case <-a.ctx.Done():
		return webbridge.ErrDelivery
	}
}

func (v *webView) openQuery(n *network, nick string, members []webbridge.Member) error {
	roster := n.state.Roster
	if !webDirect(n) || n.profile.Bouncer != "" || !otr.Peer(nick) || roster.Same(nick, n.state.Nick) ||
		strings.HasSuffix(strings.ToLower(nick), "serv") || n.closed.Has(roster, nick) ||
		!slices.ContainsFunc(members, func(member webbridge.Member) bool { return member.Nick == nick }) {
		return webbridge.ErrTarget
	}
	for _, b := range n.state.Buffers {
		if roster.Same(b.Name, nick) {
			if v.private(n, b) {
				return nil
			}
			return webbridge.ErrTarget
		}
	}
	if _, known := n.irc.OTRSession(nick); known || n.irc.RequiresEncryption(nick) {
		return webbridge.ErrTarget
	}
	b := n.state.Buffer(nick)
	v.queries[b] = webQuery{n, n.generation, nick}
	v.app.render()
	return nil
}

func canModerate(n *network, self, peer string, members []webbridge.Member) bool {
	if n.state.Roster.Same(self, peer) {
		return false
	}
	operator, present := false, false
	for _, m := range members {
		if n.state.Roster.Same(m.Nick, self) {
			operator = strings.ContainsAny(m.Prefix, "~&@")
		}
		if m.Nick == peer {
			present = true
		}
	}
	return operator && present
}
