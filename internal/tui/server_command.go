package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/webbridge"
)

const serverUsage = "/server list | add NAME ADDRESS [-type=soju|znc|weechat|injected] [-nick=NICK] [-join=#a,#b] [-account=NAME] [-notls] | edit NAME [-name=NEW] [-address=ADDRESS] [-nick=NICK] [-join=#a,#b] [-account=NAME] [-password] | remove NAME"

type serverRequest struct {
	verb, target string // target is the server to edit or remove
	change       webbridge.ServerChange
	plain        bool
	password     bool // ask for a new one
}

// parseServer reads the words after /server. No error repeats what was typed,
// since a password may be in it by mistake.
func parseServer(words []string) (serverRequest, string) {
	var r serverRequest
	if len(words) == 0 {
		r.verb = "list"
		return r, ""
	}
	r.verb = strings.ToLower(words[0])
	var names []string
	flagged := false
	for _, word := range words[1:] {
		if !strings.HasPrefix(word, "-") {
			names = append(names, word)
			continue
		}
		key, value, has := strings.Cut(word, "=")
		key = strings.ToLower(key)
		switch {
		case key == "-notls" && !has:
			r.plain = true
			continue
		case key == "-password" && !has && r.verb == "edit":
			r.password, flagged = true, true
			continue
		case !has:
			return r, serverUsage
		case key == "-name" && r.verb == "edit":
			r.change.Name = &value
		case key == "-address" && r.verb == "edit":
			r.change.Address = &value
		case key == "-type" && r.verb == "add":
			switch kind := strings.ToLower(value); kind {
			case "irc":
			case "soju", "znc", "weechat", "injected":
				r.change.Type = kind
			default:
				return r, "Types are irc, soju, znc, weechat and injected"
			}
		case key == "-nick":
			r.change.Nick = &value
		case key == "-account":
			r.change.Account = &value
		case key == "-join":
			join := []string{}
			for _, channel := range strings.Split(value, ",") {
				if channel != "" {
					join = append(join, channel)
				}
			}
			r.change.Join = &join
		default:
			return r, "Unknown option · passwords are asked for, never typed here · " + serverUsage
		}
		flagged = true
	}
	switch {
	case r.verb == "list" && len(names) == 0 && !flagged && !r.plain:
	case r.verb == "add" && len(names) == 2:
		r.change.Name, r.change.Address = &names[0], &names[1]
	case r.verb == "add" && len(names) == 1 && r.change.Type == "injected":
		r.change.Name = &names[0]
	case r.verb == "edit" && len(names) > 0 && flagged && !r.plain:
		r.target = strings.Join(names, " ")
	case r.verb == "remove" && len(names) > 0 && !flagged && !r.plain:
		r.target = strings.Join(names, " ")
	default:
		return r, serverUsage
	}
	r.change.Verb = r.verb
	return r, ""
}

type serverEntry struct{ id, name, detail string }

// serverPlace is whose servers a command acts on: this computer's or a host's.
type serverPlace struct {
	// name is "" for this computer.
	name string
	// list and change answer on the UI loop. A refusal is a sentence.
	list   func(func([]serverEntry, string))
	change func(serverRequest, func(string))
	// say adds lines where the command was typed, and alert shows a refusal.
	say func(...string)
}

func (p serverPlace) where() string {
	if p.name == "" {
		return "this computer"
	}
	return p.name
}

// runServer carries a parsed command through: it finds the server by name, asks
// for a password or a confirmation, and makes the change.
func (a *app) runServer(p serverPlace, words []string) {
	r, problem := parseServer(words)
	if problem != "" {
		p.say(problem)
		a.message(problem)
		return
	}
	answer := func(text string) {
		p.say(text)
		a.message(text)
	}
	apply := func(name string) {
		p.change(r, func(refusal string) {
			if refusal != "" {
				answer(refusal)
				return
			}
			when := "after /disconnect and /connect"
			if p.name != "" {
				current := name
				if r.change.Name != nil {
					current = *r.change.Name
				}
				when = "with /reconnect " + current + ", or on " + p.name + " for a bouncer with networks open"
			}
			text := map[string]string{"add": "Saved " + name + " on " + p.where() + " · /connect " + name + " connects it",
				"edit": "Saved " + name + " on " + p.where() + " · a new address, nickname or account applies " + when, "remove": "Removed " + name + " from " + p.where()}[r.verb]
			if r.verb == "edit" && (r.change.Address != nil || r.change.Account != nil) && (r.change.Password == nil || *r.change.Password == "") {
				if p.name == "" {
					text += " · a password saved for the old one was not kept"
				} else if r.change.Address != nil {
					text += " · its account and saved password were removed · add -account=NAME to set them"
				} else {
					text += " · a password saved for the old one was not kept"
				}
			}
			answer(text)
		})
	}
	ask := func(name string) {
		switch {
		case r.verb == "remove":
			form := tview.NewForm()
			form.AddTextView("", clean("Disconnect "+name+" and delete it, any networks inside it and its saved passwords from "+p.where()+"?"), 58, 3, false, false)
			form.AddButton("Cancel", a.dismiss).AddButton("Remove", func() {
				a.dismiss()
				apply(name)
			})
			form.SetCancelFunc(a.dismiss)
			form.SetFocus(form.GetFormItemCount())
			a.modal(tview.Escape(clean("Remove "+name+" · "+p.where())), form)
		case r.password || r.change.Account != nil && *r.change.Account != "" || r.verb == "add" && r.change.Type != "":
			password, label := "", "Password"
			if r.change.Type == "injected" {
				label = "API token"
			}
			form := tview.NewForm()
			form.AddPasswordField(label+" ", "", 32, '*', func(text string) { password = text })
			form.AddButton("Save", func() {
				if password == "" {
					a.message("Enter the " + strings.ToLower(label))
					return
				}
				r.change.Password = &password
				a.dismiss()
				apply(name)
			}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
			a.modal(tview.Escape(clean(label+" for "+name+" · saved on "+p.where())), form)
		default:
			apply(name)
		}
	}
	if r.verb == "add" {
		ask(*r.change.Name)
		return
	}
	p.list(func(entries []serverEntry, refusal string) {
		if refusal != "" {
			answer(refusal)
			return
		}
		if r.verb == "list" {
			rows := []string{"Servers on " + p.where()}
			for _, e := range entries {
				rows = append(rows, fmt.Sprintf("%-20s %s", clean(e.name), clean(e.detail)))
			}
			if len(entries) == 0 {
				rows = append(rows, "None saved")
			}
			p.say(rows...)
			return
		}
		var found []serverEntry
		for _, e := range entries {
			if strings.EqualFold(oneSpaced(e.name), r.target) {
				found = append(found, e)
			}
		}
		switch len(found) {
		case 0:
			answer(clean(r.target) + " isn't a server on " + p.where() + " · /server list")
		case 1:
			r.change.ProfileID = found[0].id
			ask(found[0].name)
		default:
			answer("Several servers on " + p.where() + " are called " + clean(r.target) + " · rename one first")
		}
	})
}

// serverCommand is /server for this computer's own servers.
func (a *app) serverCommand(words []string) {
	if n := a.selected.n; n != nil && n.profile.Backend == "irkki" {
		a.message("/server here would change this computer's servers · run it in the Irkki window, and press Ctrl+T there for " + n.profile.Name)
		return
	}
	var place serverPlace
	place = serverPlace{
		say: func(lines ...string) { a.showBlock(false, lines[0], lines[1:], strings.Join(lines, " · ")) },
		list: func(done func([]serverEntry, string)) {
			if !a.reloadProfiles() {
				done(nil, "Cannot read the saved servers")
				return
			}
			var entries []serverEntry
			for _, p := range a.profiles {
				kind := serverType(p)
				if kind == "" {
					continue
				}
				state := "disconnected"
				if n := a.openNetwork(p.ID); n != nil && n.status != "" {
					state = n.status
				}
				entries = append(entries, serverEntry{p.ID, p.Name, fmt.Sprintf("%-8s %s  %s", kind, clean(p.Address), state)})
			}
			done(entries, "")
		},
		change: func(r serverRequest, done func(string)) {
			var run func()
			run = func() {
				a.changeServer(r.change, r.plain, nil, func(code string) {
					if code == hostLocked {
						a.unlockVault(func(ok bool) {
							if ok {
								run()
							} else {
								done(serverRefusal(code, "this computer"))
							}
						})
						return
					}
					done(serverRefusal(code, "this computer"))
				})
			}
			run()
		},
	}
	a.runServer(place, words)
}

// hostServers is what a relay client offers for the host's saved servers.
type hostServers interface {
	HostNetworks() ([]relayapi.HostNet, error)
	ChangeServer(string, relayapi.HostServer) (string, error)
}

// serverOnHost is /server for a relay host's servers. say writes where the
// command was typed.
func (a *app) serverOnHost(n *network, words []string, say func(...string)) {
	name := n.profile.Name
	generation := n.generation
	// The link may drop while a dialog is open, and another host may answer
	// after it. Nothing is sent then.
	client := func() (hostServers, string) {
		c, ok := n.relay.(hostServers)
		switch {
		case !ok || n.status != "connected" || n.generation != generation || !slices.Contains(a.networks, n):
			return nil, "The link to " + name + " changed · nothing was done"
		case n.hostBusy:
			return nil, "Still waiting for " + name
		}
		return c, ""
	}
	a.runServer(serverPlace{
		name: name,
		say:  say,
		list: func(done func([]serverEntry, string)) {
			c, problem := client()
			if problem != "" {
				done(nil, problem)
				return
			}
			n.hostBusy = true
			go func() {
				networks, err := c.HostNetworks()
				a.post(func() {
					n.hostBusy = false
					switch {
					case n.generation != generation:
						done(nil, name+" reconnected before it answered · ask again")
					case err != nil:
						done(nil, name+": "+clean(err.Error()))
					default:
						var entries []serverEntry
						for _, h := range networks {
							entries = append(entries, serverEntry{h.ID, h.Name, h.State})
						}
						done(entries, "")
					}
				})
			}()
		},
		change: func(r serverRequest, done func(string)) {
			c, problem := client()
			switch {
			case problem != "":
				done(problem)
				return
			case r.plain:
				done("A host's servers always use TLS · leave out -notls")
				return
			}
			n.hostBusy = true
			go func() {
				code, err := c.ChangeServer(r.verb, relayapi.HostServer{ID: r.change.ProfileID, Type: r.change.Type, Name: r.change.Name, Address: r.change.Address,
					Nick: r.change.Nick, Account: r.change.Account, Password: r.change.Password, Join: r.change.Join})
				a.post(func() {
					n.hostBusy = false
					switch {
					case errors.Is(err, relayapi.ErrUncertain) || n.generation != generation:
						done(name + ": the change may have happened · check /server list")
					case err != nil:
						done(name + ": " + clean(err.Error()))
					default:
						done(serverRefusal(code, name))
					}
				})
			}()
		},
	}, words)
}

// serverRefusal explains a refusal code. It is empty for a saved change.
func serverRefusal(code, where string) string {
	if code == "" {
		return ""
	}
	text, ok := map[string]string{
		hostUnknown:       "That server isn't on " + where + " any more",
		hostBusyCode:      where + " is busy · try again",
		hostChanged:       "It changed on " + where + " meanwhile · nothing was saved",
		hostLocked:        "Saved passwords are locked on " + where,
		hostStoreError:    "Passwords can't be saved or read on " + where + " · nothing was changed",
		hostHasChild:      "That is a bouncer with networks open · do it under Connections",
		serverNameTaken:   "A server with that name exists on " + where,
		serverBadName:     "Use a name of up to 40 characters that doesn't start with - or /",
		serverBadAddress:  "That address can't be used · WeeChat takes wss://host:port/api, others host[:port], and a host's server needs a public host name",
		serverBadNick:     "That nickname can't be used",
		serverBadJoin:     "List channels as -join=#one,#two",
		serverBadAccount:  "That account name or password can't be used · bouncers need -account, and a guest gives it with its password",
		serverNoNick:      "Add -nick=NICK",
		serverUnsupported: "Relays of your own are managed with /remote, and a network inside another goes with it",
		serverBadType:     "A server keeps the type it was added with",
		serverNeedsSecret: "That needs its password again · add -password, and -account=NAME for a bouncer",
		serverNeedsTLS:    "Injected needs TLS · leave out -notls",
		serverNoAccount:   "That type has no account · leave out -account",
		serverNoChannels:  "Only plain IRC servers take -join",
		serverNoNickname:  "A WeeChat relay has its own nickname · leave out -nick",
		serverTunnelled:   "That server is reached through SSH · change its address on " + where,
		serverSaveFailed:  "The settings file on " + where + " couldn't be written · nothing was changed",
		serverSecretLeft:  "The change was made, but an old saved password couldn't be deleted on " + where,
	}[code]
	if !ok {
		return where + " refused the change"
	}
	return text
}

// publicAddressKept clears the guest's restriction once someone at this
// computer types another address.
func publicAddressKept(old, edited core.Profile) bool {
	return old.PublicOnly && edited.Address == old.Address
}
