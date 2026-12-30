//go:build !noweb

package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

type webBinding struct {
	generation                  int
	remote                      relay.ID
	name, channel, server, nick string
	// otr changes with the session, which expires a guest's send target.
	otr string
}

type webTarget struct {
	binding webBinding
	id      uint64
}

// A cached transcript by itself is not evidence that we are joined.
func (v *webView) webBinding(n *network, b *core.Buffer, members []webbridge.Member) (webBinding, bool) {
	var zero webBinding
	if n.status != "connected" || n.recovery.Active || n.closed.Has(n.state.Roster, b.Name) {
		return zero, false
	}
	nick := n.ownNick(b.Name)
	private := v.private(n, b)
	if private && !n.grouped() {
		dest := webBinding{generation: n.generation, name: b.Name, channel: b.Name, nick: nick}
		if v.otr && webDirect(n) {
			session, _ := n.irc.OTRSession(b.Name)
			dest.otr = fmt.Sprintf("%s/%d", session, n.irc.OTRPlaintextRevision())
		}
		return dest, true
	}
	if nick == "" || !private && !slices.ContainsFunc(members, func(m webbridge.Member) bool { return n.state.Roster.Same(nick, m.Nick) }) {
		return zero, false
	}
	dest := webBinding{generation: n.generation, name: b.Name, channel: b.Name, nick: nick}
	if n.grouped() {
		meta := n.metadata[b.Name]
		if n.relay == nil || meta.ID <= 0 || n.remote[b.Name] != meta.ID || n.ids[meta.ID] != b.Name {
			return zero, false
		}
		dest.remote, dest.channel, dest.server = meta.ID, meta.Local["channel"], serverOf(meta)
		if dest.server == "" {
			return zero, false
		}
		if core.IsInjectedBackend(n.profile.Backend) {
			gate, ok := v.app.injectedRoot(n).relay.(interface{ APIScopeAllowed(string) bool })
			if !ok || !gate.APIScopeAllowed("send") {
				return zero, false
			}
		}
	} else if n.irc == nil || n.profile.Backend != "" && n.profile.Backend != "irc" {
		return zero, false
	}
	if private {
		return dest, true
	}
	ch := dest.channel
	if len(ch) < 2 || !strings.ContainsAny(ch[:1], "#&!+") || strings.ContainsAny(ch, " ,:") || strings.ContainsFunc(ch, unicode.IsControl) {
		return zero, false
	}
	return dest, true
}

// Send is called from HTTP. Resolve and authorize on the UI loop, then wait
// off that loop for the upstream write. Never dispatch browser text as input.
func (v *webView) Send(ctx context.Context, m webbridge.Send) error {
	if !m.Valid() {
		return webbridge.ErrText
	}
	result := make(chan error, 1)
	a := v.app
	a.post(func() {
		if ctx.Err() != nil || !v.active() {
			result <- webbridge.ErrTarget
			return
		}
		for _, n := range a.networks {
			if v.networks[n] != m.Network || n.state == nil {
				continue
			}
			for _, b := range n.state.Buffers {
				if v.buffers[b] != m.Buffer || (!webChannel(n, b) && !v.private(n, b)) {
					continue
				}
				target := v.targets[b]
				members := webMembers(n, b)
				dest, ok := v.webBinding(n, b, members)
				if !ok || target.id != m.Target || target.binding != dest || ctx.Err() != nil {
					break
				}
				if m.Peer != "" {
					if !webChannel(n, b) {
						break
					}
					if dest.remote != 0 {
						if len(m.Text) > 400 {
							result <- webbridge.ErrText
							return
						}
						v.relayQuery(ctx, n, b, dest, m.Peer, m.Text, result)
						return
					}
					dest.channel = m.Peer
					// The channel's target says nothing about this peer's session,
					// so OTR contacts are written to from their own buffer only.
					if _, known := n.irc.OTRSession(m.Peer); known || n.irc.RequiresEncryption(m.Peer) {
						break
					}
				}
				if dest.remote > 0 {
					if len(m.Text) > 400 {
						result <- webbridge.ErrText
						return
					}
					text := m.Text
					if m.Action {
						text = "/me " + text
					}
					client := n.relay
					go func() { result <- client.Input(dest.remote, text) }()
					return
				}
				if _, query := v.queries[b]; query && !v.otr && n.irc.RequiresEncryption(dest.channel) {
					delete(v.queries, b)
					a.render()
					break
				}
				parts, err := n.irc.ChatParts(dest.channel, m.Text, m.Action)
				if err != nil {
					result <- webbridge.ErrText
					return
				}
				if len(parts) > irc.ConfirmChatParts && !m.Confirmed {
					result <- webbridge.ErrConfirm
					return
				}
				if m.Peer != "" && v.openQuery(n, m.Peer, members) != nil {
					break
				}
				a.deliverIRC(n, dest.channel, parts, m.Action, result)
				return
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

func webMembers(n *network, b *core.Buffer) []webbridge.Member {
	members := n.state.Roster.Members(b.Name)
	out := make([]webbridge.Member, 0, len(members))
	for _, m := range members {
		out = append(out, webbridge.Member{Nick: m.Nick, Away: m.Away, Prefix: core.HighestPrefix(m.Prefix)})
	}
	return out
}
