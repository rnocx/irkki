//go:build cgo && !ci

package gioui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/share"
	"github.com/rnocx/irkki/internal/webbridge"
)

// Saved relays ("remotes") are shared with the terminal client. They are not
// profiles: one has a network here only once it has been connected.

const remoteUsage = "/remote add NAME URL [-allow-plain] | list | status [name] | connect|reconnect|disconnect|remove NAME | autoconnect NAME on|off"

// remoteNetwork is the network of a remote that has been connected, or nil.
func (a *App) remoteNetwork(name string) *network {
	if n := a.mgr.Network(remote.ID(name)); n != nil {
		return a.netOf(n)
	}
	return nil
}

// withStore runs fn with the password store unlocked, on the UI goroutine under
// the lock. fail hears why it couldn't.
func (a *App) withStore(fn func(credentials.Store), fail func(error)) {
	go func() {
		store, vault, err := a.resolveStore()
		a.update(func() {
			if err == nil && store == nil {
				err = errors.New("saved-password store is unavailable")
			}
			if err != nil {
				fail(err)
				return
			}
			a.unlockVault(vault, func(ok bool) {
				if !ok {
					fail(errors.New("saved passwords are locked"))
					return
				}
				fn(store)
			})
		})
	}()
}

// nextRemote makes anything still under way for a remote give up.
func (a *App) nextRemote(name string) int {
	if a.remoteGen == nil {
		a.remoteGen = map[string]int{}
	}
	a.remoteGen[name]++
	return a.remoteGen[name]
}

// openRemote connects a saved remote with the address and password it has now.
// show switches to it.
func (a *App) openRemote(name string, show bool) {
	a.dropped = nil
	if a.demo {
		a.report("The demo does not connect to servers.")
		return
	}
	// An attempt someone asked for is reported in full, unlike a retry.
	if n := a.remoteNetwork(name); n != nil {
		delete(a.console.outage, n.ID)
	}
	gen := a.nextRemote(name)
	fail := func(err error) {
		if gen == a.remoteGen[name] {
			a.report("Cannot connect remote " + name + ": " + err.Error())
		}
	}
	at := a.clickState()
	a.withStore(func(store credentials.Store) {
		if gen != a.remoteGen[name] {
			return
		}
		a.saves.add(func() {
			login, err := remote.Load(store, name)
			a.update(func() {
				if gen != a.remoteGen[name] {
					return
				}
				if err != nil {
					fail(fmt.Errorf("it could not be read · /remote add %s URL saves it again", name))
					return
				}
				p := remote.Profile(name, login)
				a.leaveOldHost(name, p.Address)
				if show {
					a.connectClicked(p, login.Password, at)
					return
				}
				a.netOf(a.mgr.Connect(p, login.Password, ""))
			})
		})
	}, fail)
}

// startRemotes connects the remotes marked for the desktop client.
func (a *App) startRemotes(cfg core.Config) int {
	if cfg.Desktop == nil {
		return 0
	}
	var names []string
	for _, name := range remote.Names(cfg) {
		if slices.Contains(cfg.Desktop.RemoteAutoconnect, name) {
			names = append(names, name)
		}
	}
	show := a.sel.net == nil
	for i, name := range names {
		a.openRemote(name, show && i == 0)
	}
	return len(names)
}

// profileNetworks are the networks that are connections of the configuration,
// which relays and the networks under them are not.
func (a *App) profileNetworks() []*network {
	return slices.DeleteFunc(slices.Clone(a.networks()), func(n *network) bool { return n.Guest() })
}

// saveRemote asks for a remote's password and stores it with its address.
func (a *App) saveRemote(name, address string, plain bool) {
	u, err := relayapi.Endpoint(address, plain)
	if err != nil {
		a.report(err.Error())
		return
	}
	title := "Save " + name + " · " + core.ShortAddress(u.String(), 60)
	if u.Scheme == "http" {
		title += " · UNENCRYPTED"
	}
	field := newField("Relay password", "the password set with /relay password", true)
	a.openPrompt(&promptState{title: title, action: "Save", text: "The password is kept with your saved passwords.",
		fields: []*promptField{field},
		submit: func(values []string) string {
			if !remote.ValidPassword(values[0]) {
				return "Use a relay password of 12–1024 bytes"
			}
			a.storeRemote(name, remote.Login{URL: u.String(), Password: values[0], AllowPlain: plain}, func(err error) {
				if err != nil {
					a.report("Cannot save remote " + name + ": " + err.Error())
					return
				}
				a.report("Remote saved, password not checked yet · /remote connect " + name)
			})
			return ""
		}})
}

// storeRemote saves a remote and reports on the UI goroutine under the lock.
func (a *App) storeRemote(name string, login remote.Login, done func(error)) {
	gen := a.nextRemote(name)
	a.withStore(func(store credentials.Store) {
		if gen != a.remoteGen[name] {
			return
		}
		a.saves.add(func() {
			old, _ := remote.Load(store, name)
			err := remote.Save(store, name, login)
			a.update(func() {
				// Drafts for another address belong to another host.
				if err == nil && old.URL != login.URL {
					a.forgetDrafts(name)
				}
				done(err)
			})
		})
	}, done)
}

// disconnectRemote also stops a connection still being set up.
func (a *App) disconnectRemote(name string) bool {
	a.nextRemote(name)
	n := a.remoteNetwork(name)
	if n == nil || !n.Listed() {
		return false
	}
	a.dropped, a.droppedAt = n.Network, time.Now()
	n.UserDisconnect()
	return true
}

func (a *App) removeRemote(name string, done func(error)) {
	a.disconnectRemote(name)
	gen := a.remoteGen[name]
	a.withStore(func(store credentials.Store) {
		if gen != a.remoteGen[name] {
			return
		}
		a.saves.add(func() {
			err := remote.Remove(store, name)
			a.update(func() {
				// Its lines and counts go with it.
				if n := a.remoteNetwork(name); err == nil && gen == a.remoteGen[name] && n != nil {
					if a.sel.net == n || a.sel.net != nil && a.sel.net.Parent == n.Network {
						a.leaveView(nil, "", true)
					}
					a.mgr.Remove(n.Network)
					a.forgetDrafts(name)
					delete(a.wrap, n.Network)
				}
				done(err)
			})
		})
	}, done)
}

// remoteState says how a connected remote is doing.
func remoteState(n *network) string {
	if n == nil {
		return "not connected"
	}
	if !n.Ready {
		return n.Status
	}
	if strings.HasPrefix(n.Profile.Address, "http://") {
		return "connected · HTTP (unencrypted)"
	}
	return "connected · HTTPS"
}

func (a *App) remoteCommand(args []string) {
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		a.report("Cannot load remotes")
		return
	}
	if len(args) == 0 || len(args) == 1 && strings.EqualFold(args[0], "list") {
		// Real names would end up in screenshots of the demo.
		if a.demo {
			a.report("The demo has no saved remotes")
			return
		}
		var rows []string
		for _, name := range remote.Names(cfg) {
			row := name
			if cfg.Desktop != nil && slices.Contains(cfg.Desktop.RemoteAutoconnect, name) {
				row += " (auto)"
			}
			if n := a.remoteNetwork(name); n != nil && n.Listed() {
				row += " " + remoteState(n)
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			a.report("No saved remotes · /remote add")
			return
		}
		a.report("Remotes · " + strings.Join(rows, " · "))
		return
	}
	sub := strings.ToLower(args[0])
	if (sub == "add" || sub == "remove" || sub == "autoconnect") && a.remotesFixed() {
		return
	}
	if sub == "run" {
		a.remoteRun(args[1:])
		return
	}
	// In a relay buffer a bare status is about that relay.
	if sub == "status" && len(args) == 1 {
		if n, _ := a.currentBuffer(); n != nil && n.Guest() {
			root := n
			if n.Parent != nil {
				root = a.netOf(n.Parent)
			}
			args = append(args, root.Profile.Name)
		}
	}
	if len(args) < 2 || !remote.ValidName(args[1]) {
		a.report(remoteUsage)
		return
	}
	name := strings.ToLower(args[1])
	_, saved := cfg.RemoteAutoconnect[name]
	report := func(what, ok string) func(error) {
		return func(err error) {
			if err != nil {
				a.report(what + " " + name + ": " + err.Error())
				return
			}
			a.report(ok)
		}
	}
	switch {
	case sub == "add" && (len(args) == 3 || len(args) == 4 && args[3] == "-allow-plain"):
		a.saveRemote(name, args[2], len(args) == 4)
	case sub == "autoconnect" && len(args) == 3 && (args[2] == "on" || args[2] == "off"):
		if !saved {
			a.report("Save the remote with /remote add first")
			return
		}
		on := args[2] == "on"
		a.saves.add(func() {
			err := remote.SetDesktopAutoconnect(name, on)
			a.update(func() {
				report("Cannot save autoconnect for", "Remote "+name+" autoconnect "+args[2]+" in the desktop app")(err)
			})
		})
	case len(args) != 2:
		a.report(remoteUsage)
	case sub == "status":
		n := a.remoteNetwork(name)
		status := name + " · " + remoteState(n)
		if n != nil {
			if access := n.GuestAccess(); access != "" {
				status += " · " + access
			}
		}
		a.report(status)
	case sub == "connect" || sub == "reconnect":
		a.openRemote(name, true)
	case sub == "disconnect":
		if !a.disconnectRemote(name) {
			a.report("Remote is not connected")
		}
	case sub == "remove":
		a.removeRemote(name, report("Cannot remove remote", "Removed remote "+name))
	default:
		a.report(remoteUsage)
	}
}

// --- relay buffers --------------------------------------------------------

// What a command typed in a relay buffer may do. Anything not named here is
// refused, so that nothing typed there acts on this computer by accident.
var (
	guestLocalCommands = []string{"/help", "/go", "/numbers", "/debug", "/mentions", "/find", "/search", "/catchup", "/saved", "/settings", "/theme", "/keybinds",
		"/version", "/events", "/quiet", "/buffer", "/hide", "/mute", "/hideevents", "/notify", "/script", "/vault", "/config", "/typing",
		"/history", "/paste", "/share", "/netstatus", "/connect", "/move", "/close", "/save", "/disconnect", "/reconnect", "/remote"}
	guestHostCommands = []string{"/me", "/msg", "/query", "/join", "/part", "/topic", "/nick", "/away", "/whois"}
	// guestChatCommands go to the host as typed. It decides what is allowed and
	// names the setting that would allow it.
	guestChatCommands    = []string{"/notice", "/ctcp", "/mode", "/invite", "/op", "/deop", "/voice", "/devoice", "/kick", "/ban", "/unban"}
	guestRefusedCommands = map[string]string{
		"/relay":    "For the host's relay, type /remote run NAME status.",
		"/server":   "/server changes this computer's servers, so type it in your own buffers. For the host's, type /remote run NAME server list.",
		"/networks": "For the host's networks, type /remote run NAME networks.",
		"/web":      "/web is only in the terminal app.",
		"/ignore":   "Relayed lines carry no sender to ignore.",
		"/unignore": "Relayed lines carry no sender to ignore.",
		"/clear":    "A relay buffer shows the host's lines, so it can't be cleared here.",
	}
)

// refuseGuestCommand stops a command that may not run from a relay buffer and
// says why.
func (a *App) refuseGuestCommand(n *network, inv command.Invocation) bool {
	// Menus and shortcuts come here without passing submit.
	if n == nil && a.inHostWindow() && !slices.Contains(hostViewCommands, inv.Name) {
		a.localNotice(hostWindowUsage)
		return true
	}
	if n == nil || !n.Guest() {
		return false
	}
	if n.IsHostWindow(a.sel.name) && !slices.Contains(hostViewCommands, inv.Name) {
		a.localNotice(hostWindowUsage)
		return true
	}
	if why, ok := guestRefusedCommands[inv.Name]; ok {
		a.localNotice(why)
		return true
	}
	if inv.Name == "/remote" && len(inv.Fields) > 0 {
		switch strings.ToLower(inv.Fields[0]) {
		case "add", "remove", "autoconnect":
			a.localNotice("Change saved remotes from the Connections window or one of your own buffers.")
			return true
		}
	}
	if inv.Name == "/version" && inv.Rest != "" {
		a.localNotice("/version -o isn't available in a relay buffer.")
		return true
	}
	if slices.Contains(guestLocalCommands, inv.Name) || slices.Contains(guestHostCommands, inv.Name) || slices.Contains(guestChatCommands, inv.Name) {
		return false
	}
	a.localNotice(inv.Name + " is not available in a relay buffer in the desktop app yet.")
	return true
}

// guestSend sends a line typed in a relay buffer. It is bound to the chat it
// was typed in before anything else happens.
func (a *App) guestSend(n *network, target, text string, action bool, want relay.ID) {
	// keep puts back what was typed, unless something else is there by now.
	// Put back as text: a message "/part" must not return as the command.
	typed := share.LiteralDraft(text)
	if action {
		typed = "/me " + text
	}
	gen := n.Gen
	bound := want
	if bound == 0 {
		bound = n.GuestBinding(target)
	}
	key, known := n.GuestChatKey(target)
	// The host may rename chats while a line is in flight. A dropped link, or
	// one the host has lost, leaves the chat what it was.
	moved := func() bool {
		if a.mgr.Network(n.ID) != n.Network {
			return true
		}
		now, ok := n.GuestChatKey(target)
		if !ok {
			return known && n.Ready
		}
		// A binding equal to the chat's ID means it can't be written to now.
		binding := n.GuestBinding(target)
		return known && now != key || bound != 0 && binding != bound && binding != relay.ID(now)
	}
	keep := func() {
		if moved() {
			root := n
			if n.Parent != nil {
				root = a.netOf(n.Parent)
			}
			v := a.homeView(root)
			v.history = append(v.history, share.LiteralDraft(typed))
			where := "this buffer"
			if a.flat(root) {
				where = "the Irkki window"
			}
			root.Notice("Server", "Not sent, and "+target+" changed on the host. Up in "+where+" brings the text back.")
			return
		}
		// Held until a deliberate second Enter if it can't go out right now.
		v := n.view(target)
		if !n.Ready || !n.GuestWritable(target) {
			v.held = true
		}
		if a.sel.net == n && n.State.Roster.Same(a.sel.name, target) && a.input.Text() == "" {
			a.input.SetText(typed)
			a.input.SetCaret(len([]rune(typed)), len([]rune(typed)))
			return
		}
		if v.draft == "" {
			v.draft = typed
		}
	}
	send, err := n.GuestSend(target, text, action, want)
	if err != nil {
		n.Notice(target, "Cannot send: "+err.Error())
		keep()
		return
	}
	var report func(error)
	report = func(err error) {
		if n.Gen != gen && err == nil {
			return
		}
		var confirm *session.ConfirmError
		where := target
		if moved() {
			where = "Server"
		}
		switch {
		case err == nil:
		case errors.As(err, &confirm):
			sent := false
			a.openPrompt(&promptState{title: "Send a long message to " + target + "?", action: "Send",
				text: "The host asks before sending a message this long.",
				submit: func([]string) string {
					sent = true
					go func() {
						err := confirm.Send()
						a.update(func() { report(err) })
					}()
					return ""
				},
				cancelled: func() {
					if !sent {
						keep()
					}
				}})
		case errors.Is(err, relayapi.ErrUncertain) || errors.Is(err, webbridge.ErrDelivery):
			// Sending it again could say it twice, so it isn't put back.
			n.Notice(where, "May have been sent · check before sending it again")
		default:
			n.Notice(where, "Cannot send: "+err.Error())
			keep()
		}
	}
	go func() {
		err := send()
		a.update(func() { report(err) })
	}()
}

const newRelay = "Add new…"

// remotesFixed refuses to change saved relays where nothing may be saved.
func (a *App) remotesFixed() bool {
	if a.demo || !a.mgr.Persist {
		a.localNotice("The demo doesn't change saved relays.")
		return true
	}
	return false
}

// openRelays is the window of saved relays. chosen is the one shown, or "" for
// the first.
func (a *App) openRelays(chosen string) {
	if a.remotesFixed() {
		return
	}
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		a.showNotice("Irkki relays", "Cannot load saved relays: "+err.Error())
		return
	}
	names := remote.Names(cfg)
	choices := append(slices.Clone(names), newRelay)
	sel := max(slices.Index(choices, chosen), 0)
	adding := choices[sel] == newRelay
	name := choices[sel]
	auto := !adding && cfg.Desktop != nil && slices.Contains(cfg.Desktop.RemoteAutoconnect, name)

	d := &dialogState{title: "Irkki relays", width: 640}
	nameRow := textRow("Name", "home", false, "")
	hint, passHint := "https://relay.example.org:9001", "the password set with /relay password"
	if !adding {
		hint, passHint = "to change it, enter the address and password", "both are needed, so a password never moves to a new address"
	}
	address := textRow("Address", hint, false, "")
	password := textRow("Password", passHint, true, "")
	plain := &dlgRow{check: new(widget.Bool), text: "Allow unencrypted HTTP"}
	start := &dlgRow{check: &widget.Bool{Value: auto}, text: "Connect when the desktop app starts"}
	d.rows = []*dlgRow{{label: "Relay", choices: choices, sel: sel, onPick: func(i int) { a.openRelays(choices[i]) }}}
	if adding {
		d.rows = append(d.rows, nameRow)
		d.paras = []string{"Connect to another Irkki that runs /relay. Its passwords are kept with your saved passwords, and the terminal app sees the same relays."}
	} else {
		d.paras = []string{name + " · " + remoteState(a.remoteNetwork(name))}
	}
	d.rows = append(d.rows, address, password, plain, start)

	// save stores what was typed, if anything, and then calls then.
	save := func(then func(name string)) {
		target := name
		if adding {
			target = strings.ToLower(strings.TrimSpace(nameRow.ed.Text()))
			switch {
			case !remote.ValidName(target):
				d.err = "Name it with letters, digits, - or _, up to 48."
				return
			case slices.Contains(names, target):
				d.err = "A relay is already saved under that name."
				return
			}
		}
		url, secret := strings.TrimSpace(address.ed.Text()), password.ed.Text()
		wanted := start.check.Value
		finish := func() {
			a.saves.add(func() {
				err := remote.SetDesktopAutoconnect(target, wanted)
				a.update(func() {
					if err != nil {
						a.localNotice("Cannot save autoconnect for " + target + ": " + err.Error())
					}
					then(target)
				})
			})
		}
		if url == "" && secret == "" && !adding {
			finish()
			return
		}
		u, err := relayapi.Endpoint(url, plain.check.Value)
		switch {
		case url == "" || secret == "":
			d.err = "Enter both the address and the password."
			return
		case err != nil:
			d.err = err.Error()
			return
		case !remote.ValidPassword(secret):
			d.err = "Use a relay password of 12–1024 bytes."
			return
		}
		a.storeRemote(target, remote.Login{URL: u.String(), Password: secret, AllowPlain: plain.check.Value}, func(err error) {
			if err != nil {
				a.showNotice("Irkki relays", "Cannot save "+target+": "+err.Error())
				return
			}
			finish()
		})
	}

	d.actions = []*dlgAction{{label: "Close", run: a.closeDialog}}
	if !adding {
		remove := &dlgAction{label: "Remove"}
		remove.run = func() {
			if remove.label == "Remove" {
				remove.label = "Remove " + name + "?"
				return
			}
			a.closeDialog()
			a.removeRemote(name, func(err error) {
				if err != nil {
					a.showNotice("Irkki relays", "Cannot remove "+name+": "+err.Error())
					return
				}
				a.localNotice("Removed remote " + name)
			})
		}
		d.actions = append(d.actions, remove)
		if n := a.remoteNetwork(name); n != nil && n.Listed() {
			d.actions = append(d.actions, &dlgAction{label: "Disconnect", run: func() {
				a.disconnectRemote(name)
				a.closeDialog()
			}})
		}
		d.actions = append(d.actions, &dlgAction{label: "Save", run: func() {
			d.err = ""
			save(func(string) { a.localNotice("Saved relay " + name) })
			if d.err == "" {
				a.closeDialog()
			}
		}})
	}
	label := "Connect"
	if adding {
		label = "Save & connect"
	}
	d.actions = append(d.actions, &dlgAction{label: label, primary: true, run: func() {
		d.err = ""
		save(func(target string) { a.openRemote(target, true) })
		if d.err == "" {
			a.closeDialog()
		}
	}})
	a.openDialog(d)
}

// relayName is the saved name of the relay a network comes from.
func (a *App) relayName(n *network) string {
	if n.Parent != nil {
		n = a.netOf(n.Parent)
	}
	return n.Profile.Name
}

// relayLines turns tabs into spaces and reports whether every line can be sent
// through a relay. A refused paste is returned as it was.
func relayLines(lines []string) ([]string, bool) {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = strings.ReplaceAll(line, "\t", "    ")
		if strings.HasPrefix(strings.TrimSpace(out[i]), "/") || strings.ContainsFunc(out[i], unicode.IsControl) {
			return lines, false
		}
	}
	return out, true
}

// guestDo binds a relay command under the lock, then runs it without it.
func (a *App) guestDo(n *network, prepare func() (func() error, error)) {
	run, err := prepare()
	if err != nil {
		a.localNotice(err.Error())
		return
	}
	a.do(n, func(session.Client) error { return run() })
}

func (a *App) setTopic(n *network, channel, text string) {
	if n != nil && n.Guest() {
		a.guestDo(n, func() (func() error, error) { return n.GuestTopic(channel, text) })
		return
	}
	a.do(n, func(c session.Client) error { return c.SetTopic(channel, text) })
}

// guestCommand sends a typed command to the host.
func (a *App) guestCommand(n *network, buffer string, inv command.Invocation) {
	line := strings.TrimSpace(inv.Name + " " + inv.Rest)
	run, err := n.GuestCommand(buffer, line)
	if err != nil {
		a.localNotice(err.Error())
		return
	}
	var report func(error)
	report = func(err error) {
		var confirm *session.ConfirmError
		switch {
		case err == nil:
		case errors.As(err, &confirm):
			a.openPrompt(&promptState{title: "Send a long command?", action: "Send",
				text: "The host asks before sending a line this long.",
				submit: func([]string) string {
					go func() {
						err := confirm.Send()
						a.update(func() { report(err) })
					}()
					return ""
				}})
		case errors.Is(err, relayapi.ErrUncertain) || errors.Is(err, webbridge.ErrDelivery):
			n.Notice(buffer, inv.Name+" may have happened · check before trying again")
		default:
			n.Notice(buffer, inv.Name+": "+err.Error())
		}
	}
	go func() {
		err := run()
		a.update(func() { report(err) })
	}()
}

// onlyHostNetwork is the network a command typed in the relay's own buffer is
// for, when the host shares just one.
func (a *App) onlyHostNetwork(n *network) *network {
	if n == nil || !n.Guest() || n.Parent != nil {
		return n
	}
	if children := a.mgr.Children(n.Network); len(children) == 1 {
		return a.netOf(children[0])
	}
	return n
}

// guestNickItems is the nickname menu of a relay channel: what stays on this
// computer, and what the host allows.
func (a *App) guestNickItems(n *network, buffer, nick string, local []menuItem) []menuItem {
	at, want := a.sel, n.GuestBinding(buffer)
	// The menu may be answered after the chat changed on the host.
	checked := func(label string, run func()) menuItem {
		return menuItem{label: label, run: func() {
			if a.sel != at || n.GuestBinding(buffer) != want {
				a.localNotice("Select a nickname again")
				return
			}
			run()
		}}
	}
	items := []menuItem{checked("Message "+nick, func() { n.Open(nick); a.selectBuffer(n, nick) })}
	actions := n.GuestNickActions(buffer, nick)
	for _, action := range actions {
		switch action {
		case "Query": // Message does this.
		case "WHOIS":
			items = append(items, checked("Whois", func() { a.runLine("/whois " + nick) }))
		default:
			items = append(items, checked(action+" "+nick, func() { a.runLine("/" + strings.ToLower(action) + " " + nick) }))
		}
	}
	for _, item := range local {
		switch item.label {
		case "Mention", "Copy nickname", "Search messages from " + nick:
			items = append(items, item)
		}
	}
	return items
}
