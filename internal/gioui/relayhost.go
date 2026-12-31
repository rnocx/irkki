//go:build cgo && !ci

package gioui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/session"
)

// The host's Irkki window. What is typed there runs on the host. Apart from a
// few commands that only move around this window, nothing typed there does
// anything on this computer, connected or not.

// hostViewCommands only look at what this app already holds.
var hostViewCommands = []string{"/help", "/go", "/mentions", "/find", "/saved", "/version", "/close"}

// hostCommandNames are what completion offers there.
var hostCommandNames = []string{"/close", "/connect", "/disconnect", "/find", "/go", "/help", "/join", "/mentions", "/networks", "/reconnect", "/relay", "/saved", "/server", "/version"}

var hostWindowUsage = "Here: /relay " + strings.Join(relayapi.HostReports, "|") + ", /networks, /connect, /disconnect and /reconnect NETWORK, /join NETWORK #channel, /server"

func (a *App) inHostWindow() bool { return a.sel.net != nil && a.sel.net.IsHostWindow(a.sel.name) }

// hostInput takes a line typed in the host's window. It reports whether the line
// is dealt with; false lets a view command run as usual.
func (a *App) hostInput(text string) bool {
	n := a.sel.net
	inv := command.Parse(text)
	if slices.Contains(hostViewCommands, inv.Name) && (inv.Name != "/version" || inv.Rest == "") {
		return false
	}
	// Refused text stays in the input and out of history, as it may hold a
	// password.
	refuse := func(why string) bool {
		a.input.SetText(text)
		a.localNotice(why)
		return true
	}
	words := strings.Fields(text)
	if inv.Name == "" || strings.ContainsAny(text, "\r\n\x00") {
		return refuse(hostWindowUsage)
	}
	if len(words) > 1 && strings.EqualFold(words[0], "/irkki") {
		words = words[1:]
	}
	verb := "/" + strings.ToLower(strings.TrimPrefix(words[0], "/"))
	remember := func() {
		v := n.view(a.sel.name)
		if len(v.history) == 0 || v.history[len(v.history)-1] != text {
			v.history = append(v.history, text)
		}
		v.histIdx, v.histScratch, v.draft = -1, "", ""
	}
	var ask, target string
	ok := false
	switch verb {
	case "/relay":
		ask = "status"
		if len(words) > 1 {
			ask = strings.ToLower(words[1])
		}
		ok = len(words) <= 2 && slices.Contains(relayapi.HostReports, ask)
	case "/networks", "/connect", "/disconnect", "/reconnect", "/join":
		ask, target, ok = remote.HostRequest(append([]string{verb[1:]}, words[1:]...))
	case "/server":
		request, problem := remote.ParseServer(words[1:])
		if problem != "" {
			return refuse(problem)
		}
		// A password typed into an add or edit by mistake would stay in history.
		if request.Verb == "add" || request.Verb == "edit" {
			v := n.view(a.sel.name)
			v.histIdx, v.histScratch, v.draft = -1, "", ""
		} else {
			remember()
		}
		a.hostServer(n, request)
		return true
	}
	if !ok {
		return refuse(hostWindowUsage)
	}
	remember()
	a.askHost(n, ask, target, "> "+scripthost.Clean(strings.Join(words, " ")))
	return true
}

// hostBegin claims the one request a relay may have out at a time.
func (a *App) hostBegin(n *network) (*relayapi.Client, func() bool, bool) {
	client, current, ok := n.HostLink()
	switch {
	case !ok:
		a.hostSay(n, "Not connected to "+n.Label()+" · nothing was sent")
		return nil, nil, false
	case a.hostBusy[n.Network]:
		a.hostSay(n, "Still waiting for "+n.Label())
		return nil, nil, false
	}
	if a.hostBusy == nil {
		a.hostBusy = map[*session.Network]bool{}
	}
	a.hostBusy[n.Network] = true
	return client, current, true
}

func (a *App) hostSay(n *network, lines ...string) { n.HostSay(session.HostWindow, lines...) }

// askHost sends a report or network request and writes the answer under it.
func (a *App) askHost(n *network, verb, target, echo string) {
	a.hostSay(n, echo)
	client, current, ok := a.hostBegin(n)
	if !ok {
		return
	}
	go func() {
		title, rows, err := remote.HostAnswer(client, verb, target)
		change := slices.Contains(relayapi.HostVerbs, verb) && verb != "join"
		a.update(func() {
			delete(a.hostBusy, n.Network)
			switch {
			// Repeating a change that did happen would do it twice.
			case change && (!current() || errors.Is(err, relayapi.ErrUncertain)):
				a.hostSay(n, "The "+verb+" may have happened · check /networks")
			case !current():
				a.hostSay(n, n.Label()+" reconnected before it answered · ask again")
			case err != nil:
				a.hostSay(n, scripthost.Clean(err.Error()))
			default:
				a.hostSay(n, append([]string{title}, rows...)...)
			}
		})
	}()
}

// hostServer is /server for the host's saved servers: find the one named, ask
// for a password or a confirmation, and make the change.
func (a *App) hostServer(n *network, r remote.ServerRequest) {
	host := n.Label()
	say := func(lines ...string) { a.hostSay(n, lines...) }
	if r.Plain {
		say("A host's servers always use TLS · leave out -notls")
		return
	}
	// The link may drop while a question is open, and another host may answer
	// after it. Nothing is sent then.
	_, asked, ok := n.HostLink()
	if !ok {
		say("Not connected to " + host + " · nothing was sent")
		return
	}
	apply := func(name string) {
		if !asked() {
			say("The link to " + host + " changed · nothing was done")
			return
		}
		client, current, ok := a.hostBegin(n)
		if !ok {
			return
		}
		change := relayapi.HostServer{ID: r.Change.ProfileID, Type: r.Change.Type, Name: r.Change.Name, Address: r.Change.Address,
			Nick: r.Change.Nick, Account: r.Change.Account, Password: r.Change.Password, Join: r.Change.Join}
		go func() {
			code, err := client.ChangeServer(r.Verb, change)
			a.update(func() {
				delete(a.hostBusy, n.Network)
				switch {
				case errors.Is(err, relayapi.ErrUncertain) || !current():
					say("The change may have happened · check /server list")
				case err != nil:
					say(scripthost.Clean(err.Error()))
				case code != "":
					say(remote.ServerRefusal(code, host))
				default:
					say(savedServer(r, name, host))
				}
			})
		}()
	}
	ask := func(name string) {
		// The answer may come after the user has gone back to a chat.
		if !a.inHostWindow() || a.sel.net != n || a.overlayOpen() {
			say("The question about " + scripthost.Clean(name) + " was not shown, as you had moved on · ask again")
			return
		}
		label := "Password"
		if r.Change.Type == "injected" {
			label = "API token"
		}
		switch {
		case r.Verb == "remove":
			d := &dialogState{title: "Remove " + scripthost.Clean(name) + " · " + host, width: 520,
				paras: []string{"Disconnect " + scripthost.Clean(name) + " and delete it, any networks inside it and its saved passwords from " + host + "?"}}
			d.actions = []*dlgAction{
				{label: "Cancel", primary: true, run: a.closeDialog},
				{label: "Remove", run: func() { a.closeDialog(); apply(name) }},
			}
			a.openDialog(d)
		case r.Password || r.Change.Account != nil && *r.Change.Account != "" || r.Verb == "add" && r.Change.Type != "":
			a.openPrompt(&promptState{title: label + " for " + scripthost.Clean(name) + " · saved on " + host, action: "Save",
				fields: []*promptField{newField(label, "", true)},
				submit: func(values []string) string {
					if values[0] == "" {
						return "Enter the " + strings.ToLower(label)
					}
					password := values[0]
					r.Change.Password = &password
					apply(name)
					return ""
				}})
		default:
			apply(name)
		}
	}
	if r.Verb == "add" {
		ask(*r.Change.Name)
		return
	}
	client, current, ok := a.hostBegin(n)
	if !ok {
		return
	}
	go func() {
		networks, err := client.HostNetworks()
		a.update(func() {
			delete(a.hostBusy, n.Network)
			switch {
			case !current():
				say(host + " reconnected before it answered · ask again")
			case err != nil:
				say(scripthost.Clean(err.Error()))
			case r.Verb == "list":
				rows := []string{"Servers on " + host}
				for _, h := range networks {
					rows = append(rows, fmt.Sprintf("%-20s %s", scripthost.Clean(h.Name), scripthost.Clean(h.State)))
				}
				if len(networks) == 0 {
					rows = append(rows, "None saved")
				}
				say(rows...)
			default:
				var found []relayapi.HostNet
				for _, h := range networks {
					if strings.EqualFold(remote.OneSpaced(h.Name), r.Target) {
						found = append(found, h)
					}
				}
				switch len(found) {
				case 0:
					say("No server by that name on " + host + " · /server list")
				case 1:
					r.Change.ProfileID = found[0].ID
					ask(found[0].Name)
				default:
					say("Several servers on " + host + " have that name · rename one first")
				}
			}
		})
	}()
}

// savedServer says what a change to a host's server did and when it applies.
func savedServer(r remote.ServerRequest, name, host string) string {
	name = scripthost.Clean(name)
	switch r.Verb {
	case "add":
		return "Saved " + name + " on " + host + " · /connect " + name + " connects it"
	case "remove":
		return "Removed " + name + " from " + host
	}
	current := name
	if r.Change.Name != nil {
		current = scripthost.Clean(*r.Change.Name)
	}
	text := "Saved " + name + " on " + host + " · a new address, nickname or account applies with /reconnect " + current + ", or on " + host + " for a bouncer with networks open"
	if (r.Change.Address != nil || r.Change.Account != nil) && (r.Change.Password == nil || *r.Change.Password == "") {
		if r.Change.Address != nil {
			return text + " · its account and saved password were removed · add -account=NAME to set them"
		}
		return text + " · a password saved for the old one was not kept"
	}
	return text
}

// joinThroughHost asks the host to join a channel on a network of its own that
// shares nothing to type the /join in.
func (a *App) joinThroughHost(n *network, row uint64, channel string) {
	client, current, ok := n.HostLink()
	if !ok || !client.Supports("nets-v1") {
		a.localNotice("The host shares no chat on this network to join from.")
		return
	}
	go func() {
		var answer string
		networks, err := client.HostNetworks()
		if i := slices.IndexFunc(networks, func(h relayapi.HostNet) bool { return h.Network == row }); err == nil {
			answer = "The host shares no chat on this network to join from."
			if i >= 0 {
				var code string
				code, err = client.ChangeNetwork("join", networks[i].ID, channel)
				name := scripthost.Clean(networks[i].Name)
				answer = "Joining " + scripthost.Clean(channel) + " on " + name
				if code != "" {
					answer = remote.HostOutcome("join", name, code)
				}
			}
		}
		a.update(func() {
			if !current() {
				return
			}
			if err != nil {
				answer = scripthost.Clean(err.Error())
			}
			n.HostSay("Server", answer)
		})
	}()
}

// refuseInHostWindow stops something that would act on this computer from the
// host's window.
func (a *App) refuseInHostWindow(n *network, buffer string) bool {
	if n == nil || !n.IsHostWindow(buffer) {
		return false
	}
	a.localNotice("The host's window takes commands only, so nothing is pasted or uploaded from it.")
	return true
}
