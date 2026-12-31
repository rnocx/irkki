package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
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

func isService(nick string) bool { return strings.HasSuffix(strings.ToLower(nick), "serv") }

// secretChat reports a chat the user may type a password into. Q and X are
// QuakeNet's and Undernet's services. This is kept apart from
// core.serviceName, which also decides whose notices count as personal.
func secretChat(nick string) bool {
	return isService(nick) || strings.EqualFold(nick, "Q") || strings.EqualFold(nick, "X")
}

// isServiceChat reports whether name is a guest's private chat with a service.
// The host sends only the service's lines, so the guest keeps its own notes.
func (n *network) isServiceChat(name string) bool {
	return n.profile.Backend == "irkki" && n.metadata[name].Local["type"] == "private" && secretChat(n.bufferLabel(name))
}

// statusRoute picks the buffer that carries a command from a status buffer.
func (n *network) statusRoute(status, text string) (relay.ID, error) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(text, "/") {
		return 0, errors.New("select a channel to chat, or type a /command")
	}
	command := strings.ToLower(fields[0])
	switch command {
	case "/join", "/nick", "/away", "/msg", "/notice", "/ctcp", "/query", "/whois":
	case "/part":
		if len(fields) < 2 || !strings.ContainsAny(fields[1][:1], "#&!+") {
			return 0, errors.New("name a channel, as in /part #channel, or select it")
		}
	case "/mode":
		// Modes without a target would change whichever channel carries them.
		if len(fields) < 2 || strings.ContainsAny(fields[1][:1], "+-") {
			return 0, errors.New("name a target, as in /mode #channel +m, or select the channel")
		}
	case "/invite":
		if len(fields) < 3 || !strings.ContainsAny(fields[2][:1], "#&!+") {
			return 0, errors.New("use /invite nick #channel here, or select the channel")
		}
	default:
		return 0, fmt.Errorf("%s needs a channel · select one first", command)
	}
	server := n.metadata[status].Local["server_id"]
	var servers []string
	var names []string
	for _, b := range n.state.Buffers {
		meta := n.metadata[b.Name]
		if n.remote[b.Name] <= 0 || !n.remoteWindows[n.remote[b.Name]].writable {
			continue
		}
		id := meta.Local["server_id"]
		if !slices.Contains(servers, id) {
			servers = append(servers, id)
		}
		if server == "" || id == server {
			names = append(names, b.Name)
		}
	}
	if server == "" && len(servers) > 1 {
		return 0, errors.New("the host shares several networks · click one of them first")
	}
	// Channels carry every command. A private chat carries only some.
	slices.SortStableFunc(names, func(x, y string) int {
		rank := func(name string) int {
			if n.metadata[name].Local["type"] == "channel" {
				return 0
			}
			return 1
		}
		return rank(x) - rank(y)
	})
	if len(names) == 0 {
		return 0, errors.New("the host shares no writable buffer on this network")
	}
	// These reach only someone the host can see in the channel.
	if len(fields) > 1 && (command == "/msg" || command == "/query" || command == "/whois") && !strings.HasSuffix(strings.ToLower(fields[1]), "serv") {
		for _, name := range names {
			if n.metadata[name].Local["type"] == "channel" && n.state.Roster.Has(name) &&
				slices.ContainsFunc(n.state.Roster.Members(name), func(m irc.Member) bool { return n.state.Roster.Same(m.Nick, fields[1]) }) {
				return n.remote[name], nil
			}
		}
		return 0, fmt.Errorf("%s isn't in a channel the host shares", fields[1])
	}
	return n.remote[names[0]], nil
}
