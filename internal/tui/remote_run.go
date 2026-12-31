package tui

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/rnocx/irkki/internal/relayapi"
)

// remoteRun handles /remote run NAME .... It uses the open session, so it needs
// no saved password.
func (a *app) remoteRun(args []string) {
	usage := "/remote run NAME " + strings.Join(relayapi.HostReports, "|") + "|networks, connect|disconnect|reconnect NETWORK, or join NETWORK #channel"
	if len(args) < 2 || !remoteAlias.MatchString(args[0]) {
		a.report(usage)
		return
	}
	servers := strings.EqualFold(args[1], "server")
	verb, target, ok := hostRequest(args[1:])
	if !ok && !servers {
		a.report(usage)
		return
	}
	name := strings.ToLower(args[0])
	var n *network
	for _, other := range a.networks {
		if other.profile.Backend == "irkki" && other.profile.ID == "remote:"+name {
			n = other
		}
	}
	if n == nil {
		a.report(name + " is not connected · /remote connect " + name)
		return
	}
	if servers {
		a.serverOnHost(n, args[2:], func(lines ...string) { a.showBlock(false, lines[0], lines[1:], strings.Join(lines, " · ")) })
		return
	}
	a.askHost(n, verb, target, func(title string, rows []string, err string) {
		if err != "" {
			a.report(err)
			return
		}
		a.showBlock(false, title, rows, strings.Join(append([]string{title}, rows...), " · "))
	})
}

// askHost sends one request and hands the answer to show on the UI loop, or the
// reason there is none.
func (a *app) askHost(n *network, verb, target string, show func(title string, rows []string, err string)) {
	name := n.profile.Name
	client, ok := n.relay.(hostClient)
	if !ok || n.status != "connected" {
		show("", nil, name+" is not connected · /remote connect "+name)
		return
	}
	if n.hostBusy {
		show("", nil, "Still waiting for "+name)
		return
	}
	n.hostBusy = true
	generation := n.generation
	go func() {
		title, rows, err := hostAnswer(client, verb, target)
		change := slices.Contains(relayapi.HostVerbs, verb) && verb != "join"
		a.post(func() {
			n.hostBusy = false
			switch {
			// Repeating a change that did happen would do it twice.
			case change && (n.generation != generation || errors.Is(err, relayapi.ErrUncertain)):
				show("", nil, name+": the "+verb+" may have happened · check networks")
			case n.generation != generation:
				show("", nil, name+" reconnected before it answered · ask again")
			case err != nil:
				show("", nil, name+": "+clean(err.Error()))
			default:
				show(name+" · "+title, rows, "")
			}
		})
	}()
}

// joinThroughHost asks the host to join a channel from a network's server
// buffer. It reports whether it took the command, and says refused if the host
// turns out to have no network of its own behind that buffer.
func (a *app) joinThroughHost(n *network, server string, fields []string, refused string) bool {
	if len(fields) != 2 || !strings.EqualFold(fields[0], "/join") || !isChannelName(fields[1]) {
		return false
	}
	// A group other than 0 is a server inside a WeeChat or Injected connection.
	row, group, _ := strings.Cut(n.metadata[server].Local["server_id"], ".")
	id, err := strconv.ParseUint(row, 10, 64)
	client, ok := n.relay.(hostClient)
	supported, can := n.relay.(interface{ Supports(string) bool })
	if err != nil || id == 0 || group != "0" || !ok || !can || !supported.Supports("nets-v1") || n.status != "connected" {
		return false
	}
	if n.hostBusy {
		a.message("Still waiting for " + n.profile.Name)
		return true
	}
	n.hostBusy = true
	generation, channel := n.generation, fields[1]
	go func() {
		answer := refused
		networks, err := client.HostNetworks()
		if i := slices.IndexFunc(networks, func(h relayapi.HostNet) bool { return h.Network == id }); err == nil && i >= 0 {
			var code string
			code, err = client.ChangeNetwork("join", networks[i].ID, channel)
			answer = "Joining " + clean(channel) + " on " + clean(networks[i].Name)
			if code != "" {
				answer = hostOutcome("join", clean(networks[i].Name), code)
			}
		}
		a.post(func() {
			n.hostBusy = false
			if err != nil {
				answer = n.profile.Name + ": " + clean(err.Error())
			}
			if n.generation == generation {
				a.message(answer)
			}
		})
	}()
	return true
}

// isHostWindow reports whether a buffer is the relay host's Irkki window. It
// stays one while the connection is down, so that /relay typed there never
// falls through to this computer.
func (n *network) isHostWindow(name string) bool {
	if n == nil || n.profile.Backend != "irkki" {
		return false
	}
	b, ok := n.described(name)
	return ok && b.Local["host"] == "1"
}

// hostInput takes a line typed in the host's window. It runs before the local
// /relay and /web commands, so none of them can act on this computer from
// there. It reports whether the line was dealt with.
func (a *app) hostInput(text string) bool {
	n, name := a.selected.n, a.selected.name
	return n.isHostWindow(name) && a.hostLine(n, name, text, false)
}
