package tui

import (
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/remote"
)

// A relay guest gets a status buffer for each network on the host, opened from
// the network's row. It has no counterpart on the host, so a command typed there
// travels through one of the network's channels.

func (n *network) isRelayStatus(name string) bool {
	return n.profile.Backend == "irkki" && (name == "Server" || n.metadata[name].Local["type"] == "server")
}

// unwritable says why a guest can't send to a buffer. The host puts its own
// connection state in the topic of a disconnected network's server buffer.
func (n *network) unwritable(name string) string {
	id := n.metadata[name].Local["server_id"]
	for other, meta := range n.metadata {
		if meta.Local["type"] != "server" || meta.Local["server_id"] != id {
			continue
		}
		for _, b := range n.state.Buffers {
			if b.Name != other || b.Topic == "" {
				continue
			}
			// The seconds in a retry notice are not counted down here.
			state := b.Topic
			if strings.HasPrefix(state, "retry in ") {
				state = "reconnecting"
			}
			return clean(meta.Local["server"]) + " is offline on the host (" + state + ") · draft kept"
		}
	}
	if client, ok := n.relay.(interface{ Supports(string) bool }); ok && client.Supports("read-only") {
		return n.displayName() + " only allows reading · draft kept"
	}
	return "Can't send here right now · draft kept"
}

var (
	isService  = remote.IsService
	secretChat = remote.SecretChat
)

// isServiceChat reports whether name is a guest's private chat with a service.
// The host sends only the service's lines, so the guest keeps its own notes.
func (n *network) isServiceChat(name string) bool {
	return n.profile.Backend == "irkki" && n.metadata[name].Local["type"] == "private" && secretChat(n.bufferLabel(name))
}

// statusRoute picks the buffer that carries a command from a status buffer.
func (n *network) statusRoute(status, text string) (relay.ID, error) {
	var chats []remote.Chat
	for _, b := range n.state.Buffers {
		meta, id := n.metadata[b.Name], n.remote[b.Name]
		if id <= 0 {
			continue
		}
		chats = append(chats, remote.Chat{ID: id, Server: meta.Local["server_id"], Writable: n.remoteWindows[id].writable,
			Channel: meta.Local["type"] == "channel", Has: func(nick string) bool {
				return n.state.Roster.Has(b.Name) &&
					slices.ContainsFunc(n.state.Roster.Members(b.Name), func(m irc.Member) bool { return n.state.Roster.Same(m.Nick, nick) })
			}})
	}
	return remote.Route(n.metadata[status].Local["server_id"], text, chats)
}
