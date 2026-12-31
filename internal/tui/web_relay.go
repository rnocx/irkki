//go:build !noweb

package tui

import (
	"strings"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/webbridge"
)

// relayExtended runs a relay guest's command on the UI loop's behalf. It builds
// each backend line from checked parts and never passes guest text to the
// terminal's own command dispatcher.
func (v *webView) relayExtended(n *network, dest webBinding, m webbridge.Action, members []webbridge.Member, result chan<- error) {
	a := v.app
	relayed := dest.remote > 0
	// WeeChat expands variables and may split a line on separators.
	if relayed && (strings.ContainsAny(m.Name+m.Args, ";$\\") || m.Kind != "mode" && strings.HasPrefix(m.Args, "-")) {
		result <- webbridge.ErrText
		return
	}
	channel := dest.channel
	inChannel := webbridge.ValidChannel(channel)
	client := n.irc
	var line string
	var direct func() error
	switch m.Kind {
	case "service":
		if relayed {
			line = "/msg " + m.Name + " " + m.Args
			break
		}
		// No local echo: the argument is often a password.
		direct = func() error { return client.Privmsg(m.Name, m.Args) }
	case "otr":
		// Requiring OTR from a service would block plain messages to it.
		if relayed || inChannel || !v.otr || isService(channel) {
			result <- webbridge.ErrTarget
			return
		}
		a.relayOTR(n, channel, m.Name, m.Args)
		result <- nil
		return
	case "join":
		line = "/join " + m.Name + " " + m.Args
		if relayed {
			for name, meta := range n.metadata {
				if meta.Local["type"] == "channel" && serverOf(meta) == dest.server && n.state.Roster.Same(meta.Local["channel"], m.Name) {
					a.reopenClosedBuffer(n, name)
				}
			}
		} else {
			a.reopenClosedBuffer(n, m.Name)
		}
		direct = func() error {
			err := client.JoinKey(m.Name, m.Args)
			if err == nil {
				a.post(func() { a.rememberJoinKeys(n, m.Name, m.Args) })
			}
			return err
		}
	case "part":
		target := m.Name
		if target == "" {
			target = channel
		}
		line = strings.TrimSpace("/part " + target + " " + m.Args)
		direct = func() error { return client.Part(target, m.Args) }
	case "away":
		line = strings.TrimSpace("/away " + m.Args)
		direct = func() error { return client.Away(m.Args) }
	case "invite", "mode", "notice":
		rest := strings.TrimSpace(m.Name + " " + m.Args)
		if m.Kind == "invite" && m.Args == "" || m.Kind == "mode" && m.Name == "" {
			if !inChannel {
				result <- webbridge.ErrText
				return
			}
			if m.Kind == "invite" {
				rest = m.Name + " " + channel
			} else {
				rest = strings.TrimSpace(channel + " " + m.Args)
			}
		}
		name := "/" + m.Kind
		line = name + " " + rest
		direct = func() error { return client.ServerCommand(channel, name, rest) }
	case "kick", "ban", "unban", "ctcp":
		if m.Kind == "kick" && !canModerate(n, dest.nick, m.Name, members) {
			result <- webbridge.ErrTarget
			return
		}
		tool, ok, err := irc.ParseTool(channel, strings.TrimSpace("/"+m.Kind+" "+m.Name+" "+m.Args))
		if !ok || err != nil {
			result <- webbridge.ErrText
			return
		}
		line = tool.RelayCommand()
		direct = func() error { return client.Tool(tool) }
	default:
		result <- webbridge.ErrText
		return
	}
	if relayed {
		backend := n.relay
		go func() { result <- backend.Input(dest.remote, strings.TrimSpace(line)) }()
		return
	}
	go func() { result <- direct() }()
}

// relayOTR queues one OTR operation and writes what it reports to the
// conversation, where the guest reads it.
func (a *app) relayOTR(n *network, peer, operation, argument string) {
	client, generation := n.irc, n.generation
	report := func(lines ...string) {
		if n.generation != generation {
			return
		}
		for _, line := range lines {
			n.state.Buffer(peer).Append("[OTR] " + clean(line))
		}
		a.render()
	}
	// Block plaintext before the worker gets to the start.
	if operation == "start" {
		client.OTRRequire(peer)
	}
	job := func() {
		notices, err := client.OTRControl(peer, operation, argument)
		if err != nil {
			notices = append(notices, err.Error())
		}
		a.post(func() { report(notices...) })
	}
	if a.scriptOut == nil { // no config folder, so no script workers
		go job()
		return
	}
	select {
	case a.scriptOut <- job:
	default:
		report("too many queued operations; try again")
	}
}
