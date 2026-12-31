package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/relayapi"
)

type hostClient interface {
	Host(string) (relayapi.HostReply, error)
	HostNetworks() ([]relayapi.HostNet, error)
	ChangeNetwork(verb, id, channel string) (string, error)
}

// hostRequest reads "status", "networks" or "disconnect NAME" and the like.
func hostRequest(words []string) (verb, target string, ok bool) {
	if len(words) == 0 {
		return "", "", false
	}
	verb, target = strings.ToLower(words[0]), strings.Join(words[1:], " ")
	switch {
	case verb == "networks" || slices.Contains(relayapi.HostReports, verb):
		return verb, "", target == ""
	case verb == "join":
		// The network's name, then the channel.
		return verb, target, len(words) > 2 && isChannelName(words[len(words)-1])
	case slices.Contains(relayapi.HostVerbs, verb):
		return verb, target, target != ""
	}
	return "", "", false
}

func isChannelName(name string) bool { return len(name) > 1 && strings.ContainsAny(name[:1], "#&!+") }

// remoteRun handles /remote run NAME .... It uses the open session, so it needs
// no saved password.
func (a *app) remoteRun(args []string) {
	usage := "/remote run NAME " + strings.Join(relayapi.HostReports, "|") + "|networks, connect|disconnect|reconnect NETWORK, or join NETWORK #channel"
	if len(args) < 2 || !remoteAlias.MatchString(args[0]) {
		a.report(usage)
		return
	}
	verb, target, ok := hostRequest(args[1:])
	if !ok {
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

func hostAnswer(client hostClient, verb, target string) (string, []string, error) {
	if slices.Contains(relayapi.HostReports, verb) {
		reply, err := client.Host(verb)
		return clean(reply.Title), hostRows(reply), err
	}
	networks, err := client.HostNetworks()
	if err != nil {
		if errors.Is(err, relayapi.ErrUncertain) {
			err = errors.New("the host didn't answer · try again")
		}
		return "", nil, err
	}
	if verb == "networks" {
		var rows []string
		for _, n := range networks {
			rows = append(rows, fmt.Sprintf("%-20s %s", clean(n.Name), clean(n.State)))
		}
		if len(rows) == 0 {
			rows = []string{"No saved networks you can change"}
		}
		return "Host networks", rows, nil
	}
	channel := ""
	if verb == "join" {
		i := strings.LastIndex(target, " ")
		target, channel = target[:i], target[i+1:]
	}
	var found []relayapi.HostNet
	for _, n := range networks {
		if strings.EqualFold(oneSpaced(n.Name), target) {
			found = append(found, n)
		}
	}
	switch len(found) {
	case 0:
		return clean(target) + " isn't one of the host's networks · ask for networks", nil, nil
	case 1:
	default:
		return "Several host networks are called " + clean(target) + " · rename one on the host", nil, nil
	}
	code, err := client.ChangeNetwork(verb, found[0].ID, channel)
	if err != nil {
		return "", nil, err
	}
	if verb == "join" && code == "" {
		return "Joining " + clean(channel) + " on " + clean(found[0].Name), nil, nil
	}
	return hostOutcome(verb, clean(found[0].Name), code), nil, nil
}

// oneSpaced is a network name as typed back, word by word.
func oneSpaced(name string) string { return strings.Join(strings.Fields(clean(name)), " ") }

// hostOutcome says what became of a request to change a network.
func hostOutcome(verb, name, code string) string {
	switch code {
	case "":
		return map[string]string{"connect": "Connecting to " + name, "disconnect": "Disconnected " + name, "reconnect": "Reconnecting " + name}[verb]
	case hostAlready:
		if verb == "disconnect" {
			return name + " is already disconnected"
		}
		return name + " is already connected or connecting"
	case hostBusyCode:
		return "The host is busy · try again"
	case hostChanged:
		return name + " changed on the host meanwhile · try again"
	case hostLocked:
		return "The host's saved passwords are locked · unlock them on the host"
	case hostNoPassword:
		return "Do " + name + " on the host · it has no saved password that would sign in"
	case hostStoreError:
		return "The host can't read its saved passwords"
	case hostNeedsCode:
		return name + " needs a one-time code · do it on the host"
	case hostOffline:
		return name + " isn't connected on the host"
	case hostNoJoin:
		return "Join a channel on " + name + " from the host"
	case hostHasChild:
		return name + " is a bouncer with networks open · do it on the host"
	}
	return "The host refused to " + verb + " " + name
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
	if !n.isHostWindow(name) {
		return false
	}
	keep := func(message string) bool {
		a.message(message)
		a.input.SetText(text)
		return true
	}
	usage := "Here: /relay " + strings.Join(relayapi.HostReports, "|") + ", /networks, /connect, /disconnect and /reconnect NETWORK, /join NETWORK #channel"
	if strings.TrimSpace(text) == "" {
		return true
	}
	if !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") || strings.ContainsAny(text, "\r\n\x00") {
		return keep(usage)
	}
	words := strings.Fields(text)
	if len(words) > 1 && strings.EqualFold(words[0], "/irkki") {
		words = words[1:]
	}
	command := "/" + strings.ToLower(strings.TrimPrefix(words[0], "/"))
	var verb, target string
	var ok bool
	switch command {
	case "/remote", "/web":
		if command == "/remote" {
			return false
		}
		return keep("Run that on the host · " + usage)
	case "/relay":
		report := "status"
		if len(words) > 1 {
			report = strings.ToLower(words[1])
		}
		verb, ok = report, len(words) <= 2 && slices.Contains(relayapi.HostReports, report)
	case "/networks", "/connect", "/disconnect", "/reconnect", "/server", "/join":
		// These mean the host's networks here, never this computer's.
		verb, target, ok = hostRequest(append([]string{command[1:]}, words[1:]...))
	default:
		return false
	}
	if !ok {
		return keep("Run that on the host · " + usage)
	}
	// These lines stay on this computer, below the host's own.
	add := func(lines ...string) {
		if !n.isHostWindow(name) {
			return
		}
		b := n.state.Buffer(name)
		// Never above the host's lines, even when its clock runs ahead.
		for _, line := range lines {
			appendReply(b, line)
		}
		a.chatCache = nil
		a.render()
	}
	add("> " + clean(strings.Join(words, " ")))
	a.askHost(n, verb, target, func(title string, rows []string, err string) {
		if err != "" {
			add(err)
			a.message(err)
			return
		}
		add(append([]string{title}, rows...)...)
	})
	return true
}

// hostRows lays a report out in this computer's time zone. A row starts with
// its time when it has one.
func hostRows(reply relayapi.HostReply) []string {
	rows := make([]string, 0, len(reply.Rows))
	for _, row := range reply.Rows {
		text := clean(row.Text)
		if at := row.At.Local(); !row.At.IsZero() {
			layout := "15:04:05"
			if at.Format(time.DateOnly) != time.Now().Format(time.DateOnly) {
				layout = "Jan 2 15:04:05"
			}
			text = at.Format(layout) + "  " + text
		}
		rows = append(rows, text)
	}
	return rows
}
