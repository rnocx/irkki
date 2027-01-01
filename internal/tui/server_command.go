package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
)

type (
	hostClient    = remote.HostClient
	serverRequest = remote.ServerRequest
)

const serverUsage = remote.ServerUsage

var (
	hostRequest   = remote.HostRequest
	isChannelName = remote.IsChannelName
	hostAnswer    = remote.HostAnswer
	oneSpaced     = remote.OneSpaced
	hostOutcome   = remote.HostOutcome
	parseServer   = remote.ParseServer
	serverRefusal = remote.ServerRefusal
)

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
	// cert is /server cert or unpin for the server found, on a host.
	cert func(verb, id, name string)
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
	if remote.CertVerb(r.Verb) && p.name == "" {
		a.certCommand(r.Verb, r.Target, p.say)
		return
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
				if r.Change.Name != nil {
					current = *r.Change.Name
				}
				when = "with /reconnect " + current + ", or on " + p.name + " for a bouncer with networks open"
			}
			text := map[string]string{"add": "Saved " + name + " on " + p.where() + " · /connect " + name + " connects it",
				"edit": "Saved " + name + " on " + p.where() + " · a new address, nickname or account applies " + when, "remove": "Removed " + name + " from " + p.where()}[r.Verb]
			if r.Verb == "edit" && (r.Change.Address != nil || r.Change.Account != nil) && (r.Change.Password == nil || *r.Change.Password == "") {
				if p.name == "" {
					text += " · a password saved for the old one was not kept"
				} else if r.Change.Address != nil {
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
		case remote.CertVerb(r.Verb):
			p.cert(r.Verb, r.Change.ProfileID, name)
		case r.Verb == "remove":
			form := tview.NewForm()
			form.AddTextView("", clean("Disconnect "+name+" and delete it, any networks inside it and its saved passwords from "+p.where()+"?"), 58, 3, false, false)
			form.AddButton("Cancel", a.dismiss).AddButton("Remove", func() {
				a.dismiss()
				apply(name)
			})
			form.SetCancelFunc(a.dismiss)
			form.SetFocus(form.GetFormItemCount())
			a.modal(tview.Escape(clean("Remove "+name+" · "+p.where())), form)
		case r.Password || r.Change.Account != nil && *r.Change.Account != "" || r.Verb == "add" && r.Change.Type != "":
			password, label := "", "Password"
			if r.Change.Type == "injected" {
				label = "API token"
			}
			form := tview.NewForm()
			form.AddPasswordField(label+" ", "", 32, '*', func(text string) { password = text })
			form.AddButton("Save", func() {
				if password == "" {
					a.message("Enter the " + strings.ToLower(label))
					return
				}
				r.Change.Password = &password
				a.dismiss()
				apply(name)
			}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
			a.modal(tview.Escape(clean(label+" for "+name+" · saved on "+p.where())), form)
		default:
			apply(name)
		}
	}
	if r.Verb == "add" {
		ask(*r.Change.Name)
		return
	}
	p.list(func(entries []serverEntry, refusal string) {
		if refusal != "" {
			answer(refusal)
			return
		}
		if r.Verb == "list" {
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
			if strings.EqualFold(oneSpaced(e.name), r.Target) {
				found = append(found, e)
			}
		}
		switch len(found) {
		case 0:
			answer(clean(r.Target) + " isn't a server on " + p.where() + " · /server list")
		case 1:
			r.Change.ProfileID = found[0].id
			ask(found[0].name)
		default:
			answer("Several servers on " + p.where() + " are called " + clean(r.Target) + " · rename one first")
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
				a.changeServer(r.Change, r.Plain, nil, func(code string) {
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
		cert: func(verb, id, server string) { a.hostCert(n, client, verb, id, server, say) },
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
			case r.Plain:
				done("A host's servers always use TLS · leave out -notls")
				return
			}
			n.hostBusy = true
			go func() {
				code, err := c.ChangeServer(r.Verb, relayapi.HostServer{ID: r.Change.ProfileID, Type: r.Change.Type, Name: r.Change.Name, Address: r.Change.Address,
					Nick: r.Change.Nick, Account: r.Change.Account, Password: r.Change.Password, Join: r.Change.Join})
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

// publicAddressKept clears the guest's restriction once someone at this
// computer types another address.
func publicAddressKept(old, edited core.Profile) bool {
	return old.PublicOnly && edited.Address == old.Address
}

// hostCerts is what a relay client offers for the certificates of the host's
// saved servers.
type hostCerts interface {
	HostCertificate(string) (relayapi.HostCertificate, error)
	HostPin(id, offer, sha256 string) (string, error)
	HostUnpin(string) (string, error)
}

// hostCert shows, pins or unpins the certificate of one of a host's servers.
// The host reads it, and this computer only sees what it reports.
func (a *app) hostCert(n *network, client func() (hostServers, string), verb, id, server string, say func(...string)) {
	host, generation := n.profile.Name, n.generation
	answer := func(text string) {
		say(text)
		a.message(text)
	}
	_, problem := client()
	c, ok := n.relay.(hostCerts)
	switch {
	case problem != "":
		answer(problem)
		return
	case !ok:
		answer("This relay has no certificates to show")
		return
	}
	// send runs one request, unless the link has changed or is busy.
	send := func(request func() (string, error), done string) {
		if _, problem := client(); problem != "" {
			answer(problem)
			return
		}
		n.hostBusy = true
		go func() {
			code, err := request()
			a.post(func() {
				n.hostBusy = false
				switch {
				case errors.Is(err, relayapi.ErrUncertain) || n.generation != generation:
					answer(host + ": the change may have happened · run /server cert " + clean(server) + " again")
				case err != nil:
					answer(host + ": " + clean(err.Error()))
				case code != "":
					answer(serverRefusal(code, host))
				default:
					answer(done)
				}
			})
		}()
	}
	if verb == "unpin" {
		send(func() (string, error) { return c.HostUnpin(id) }, "Pin removed on "+host+" · "+clean(server)+" is checked as usual from its next connection")
		return
	}
	asked := a.askState()
	n.hostBusy = true
	answer("Asking " + host + " for the certificate of " + clean(server) + "…")
	go func() {
		reply, err := c.HostCertificate(id)
		a.post(func() {
			n.hostBusy = false
			switch {
			case n.generation != generation:
				answer(host + " reconnected before it answered · ask again")
				return
			case err != nil:
				answer(host + ": " + clean(err.Error()))
				return
			case reply.Code != "":
				answer(serverRefusal(reply.Code, host))
				return
			}
			report, err := remote.HostReport(reply)
			if err != nil {
				answer(host + " sent a certificate this app can't read")
				return
			}
			say(remote.CertLines(report, reply.Pinned, clean)...)
			again := "the same server cert command"
			a.offerPin(server, reply.Pinned, report, asked, again, "/server unpin "+clean(server), answer, func() {
				if reply.Offer == "" {
					answer("Nothing to pin")
					return
				}
				send(func() (string, error) { return c.HostPin(id, reply.Offer, reply.SHA256) },
					"Pinned on "+host+" · connect "+clean(server)+" there to use it")
			})
		})
	}()
}
