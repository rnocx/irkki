//go:build !noweb

package tui

import (
	"context"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

type webRoute struct {
	id         uint64
	generation int
}
type webQuery struct {
	network      *network
	generation   int
	name         string
	remote       relay.ID
	server, peer string
	prior        map[string]bool
	// history shares the lines already in the chat, not only later ones.
	history bool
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

// closeBinding identifies a buffer for closing. Membership is left out, so a
// channel we parted or were kicked from can still be closed.
func closeBinding(n *network, b *core.Buffer) webBinding {
	return webBinding{generation: n.generation, name: b.Name, remote: n.remote[b.Name]}
}

// Approval belongs to one connection generation and private buffer.
func (v *webView) private(n *network, b *core.Buffer) bool {
	q, ok := v.queries[b]
	if !ok || q.network != n || q.generation != n.generation || q.name != b.Name ||
		n.status != "connected" || n.recovery.Active || n.closed.Has(n.state.Roster, b.Name) {
		return false
	}
	if v.app.usedNicks.has(n, q.server, q.peerName()) {
		return false
	}
	if q.remote != 0 {
		if !q.relayAvailable(n) {
			return false
		}
	} else if !webDirect(n) {
		return false
	} else if v.otr {
		return true
	} else if n.irc.RequiresEncryption(b.Name) {
		return false
	} else if _, known := n.irc.OTRSession(b.Name); known {
		return false
	}
	for _, e := range b.Entries {
		if protectedLine(e) {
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
	last.RelayCursor = 0 // Publishing history cursors does not change the read boundary.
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
	if (!m.Valid() && !m.ValidRelayTopic() && !m.ValidRelayCommand()) || m.Extended() && v != v.app.nativeView || (m.Kind == "whois") != (lookup != nil) {
		return webbridge.ErrText
	}
	result := make(chan error, 1)
	a := v.app
	a.post(func() {
		if !v.active() || ctx.Err() != nil {
			result <- webbridge.ErrTarget
			return
		}
		for _, n := range a.networks {
			if n.state == nil || v.networks[n] != m.Network || n.status != "connected" || n.recovery.Active {
				continue
			}
			if m.Kind == "join" && m.Buffer == 0 && !m.Extended() {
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
				if !webChannel(n, b) && m.Kind != "whois" && m.Kind != "nick" && (v != a.nativeView || !slices.Contains([]string{"join", "away", "invite", "mode", "notice", "ctcp", "otr", "service", "close"}, m.Kind)) {
					break
				}
				if closer := v.closers[b]; m.Kind == "close" && closer.id == m.Target && closer.binding == closeBinding(n, b) && ctx.Err() == nil {
					a.closeConversation(n, b.Name, true, func(err error) { result <- err })
					return
				}
				members := webMembers(n, b)
				dest, ok := v.webBinding(n, b, members)
				if !ok || v.targets[b] != (webTarget{dest, m.Target}) || ctx.Err() != nil {
					break
				}
				if dest.remote > 0 && !webbridge.CommandSafe(m.Name+m.Args) {
					result <- webbridge.ErrText
					return
				}
				if m.Kind == "close" {
					a.closeConversation(n, b.Name, true, func(err error) { result <- err })
					return
				}
				if m.Extended() {
					v.relayExtended(n, dest, m, members, result)
					return
				}
				switch m.Kind {
				case "topic":
					if v != a.nativeView {
						break
					}
					topic := m.Name
					if dest.remote > 0 {
						if topic == "-" {
							topic = "-delete"
						}
						client := n.relay
						go func() { result <- client.Input(dest.remote, "/topic "+topic) }()
					} else {
						if topic == "-" {
							topic = ""
						}
						client := n.irc
						go func() { result <- client.SetTopic(dest.channel, topic) }()
					}
					return
				case "nick", "whois":
					if m.Kind == "whois" && v == a.nativeView && !slices.ContainsFunc(members, func(member webbridge.Member) bool { return member.Nick == m.Name }) {
						break
					}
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
					if dest.remote > 0 {
						v.relayQuery(ctx, n, b, dest, m.Name, nil, result)
						return
					}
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
						if v != a.nativeView || !webDirect(n) {
							break
						}
						a.reopenClosedBuffer(n, m.Name)
						client := n.irc
						go func() { result <- client.Join(m.Name) }()
						return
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
	// A relay guest can reopen a chat that was closed, as /query does here.
	if !webDirect(n) || !queryMember(n, n.state.Nick, nick, members) || v != v.app.nativeView && n.closed.Has(roster, nick) {
		return webbridge.ErrTarget
	}
	v.app.reopenClosedBuffer(n, nick)
	for _, b := range n.state.Buffers {
		if roster.Same(b.Name, nick) {
			if v.private(n, b) {
				return nil
			}
			return webbridge.ErrTarget
		}
	}
	if _, known := n.irc.OTRSession(nick); !v.otr && (known || n.irc.RequiresEncryption(nick)) {
		return webbridge.ErrTarget
	}
	b := n.state.Buffer(nick)
	v.queries[b] = webQuery{network: n, generation: n.generation, name: nick}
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
