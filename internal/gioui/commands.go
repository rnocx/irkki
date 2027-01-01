//go:build cgo && !ci

package gioui

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/version"
)

func (a *App) commandNames() []string {
	if a.inHostWindow() {
		return slices.Clone(hostCommandNames)
	}
	names := command.Names(false)
	if a.scripts.mgr != nil {
		names = append(names, scripthost.CommandNames(a.scripts.mgr)...)
	}
	sort.Strings(names)
	return names
}

func sortMentions(m []mentionLine) {
	sort.SliceStable(m, func(i, j int) bool { return m[i].entry.At.Before(m[j].entry.At) })
}

// savedNetworks lists the networks that have a profile of their own, with the
// names shown in Connections.
func (a *App) savedNetworks() (nets []*network, names []string) {
	for _, n := range a.profileNetworks() {
		if n.Parent == nil {
			nets, names = append(nets, n), append(names, n.edited().Name)
		}
	}
	return nets, names
}

// quickConnect handles /connect name.
func (a *App) quickConnect(name string) {
	nets, names := a.savedNetworks()
	found := core.FindName(names, name)
	switch {
	case len(names) == 0:
		a.localNotice("No saved profiles. Use /connect to add one.")
	case len(found) == 0:
		a.localNotice("No saved profile named " + name + ". Saved: " + strings.Join(names, ", "))
	case len(found) > 1:
		a.localNotice("Several profiles are named " + name + ". Use /connect to pick one.")
	default:
		n := nets[found[0]]
		if p := n.Phase(); p == session.PhaseConnected || p == session.PhaseConnecting {
			a.selectBuffer(n, "Server")
			return
		}
		a.connectSaved(n)
	}
}

// quickDisconnect disconnects the saved server by that name.
func (a *App) quickDisconnect(name string) {
	nets, names := a.savedNetworks()
	found := core.FindName(names, name)
	switch {
	case len(found) == 0:
		a.localNotice("No saved server named " + name + ".")
	case len(found) > 1:
		a.localNotice("Several servers are named " + name + ". Rename one first.")
	case nets[found[0]].Phase() == session.PhaseOffline:
		a.localNotice(names[found[0]] + " is not connected.")
	default:
		a.disconnect(nets[found[0]])
		a.localNotice("Disconnected " + names[found[0]] + ".")
	}
}

// localNotice writes a note into the current buffer (Server for Mentions).
func (a *App) localNotice(text string) {
	if a.onConsole() {
		// Kept even with the window hidden, as it is what is on screen.
		hidden := a.hideRows.irkki
		a.hideRows.irkki = false
		a.consoleAdd(strings.Split(strings.TrimRight(text, "\n"), "\n")...)
		a.hideRows.irkki = hidden
		return
	}
	n, _ := a.currentBuffer()
	if n == nil {
		l := a.listedNetworks()
		if len(l) == 0 {
			a.showNotice("Not connected", text)
			return
		}
		n = l[0]
		a.notice = nil
		if a.flat(n) {
			a.consoleAdd(strings.Split(strings.TrimRight(text, "\n"), "\n")...)
			return
		}
		n.Notice("Server", text)
		return
	}
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		n.Notice(a.sel.name, l)
	}
}

// submit handles a line typed in the input box: chat text or a slash command.
// Caller holds a.mgr.
func (a *App) submit(text string) {
	text = strings.TrimRight(text, "\r\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	typed := text // as entered, before any routing rewrites it
	if a.holdTarget(text) {
		return
	}
	// First, so that no script, alias or local command sees what belongs to
	// the host.
	if a.inHostWindow() && a.hostInput(text) {
		return
	}
	// Refused text stays in the input.
	if a.onConsole() && consoleRefuses(text) {
		a.input.SetText(text)
		a.localNotice(consoleChat)
		return
	}
	a.remember(text)
	if n, _ := a.currentBuffer(); n != nil {
		n.TypingStop()
	}
	a.resetCompletion()
	localOnly := false
	if n := a.sel.net; n != nil && core.IsWeeChatBackend(n.Profile.Backend) {
		route, err := command.RouteWeeChat(text, false)
		if err != nil {
			a.localNotice(err.Error())
			return
		}
		if route.Options {
			a.optionTable(a.weeChatRoot(n), route.Text)
			return
		}
		if route.Remote {
			a.forwardCommand(n, route.Text)
			return
		}
		text, localOnly = route.Text, route.Local
	}
	inv := command.Parse(text)
	if inv.Name == "" {
		if n, _ := a.currentBuffer(); n != nil && a.sel.name != "Server" && a.scriptInput(n, text) {
			return
		}
		if inv.Literal {
			text = text[1:]
		}
		a.sendChat(text, false)
		return
	}
	// Over an Irkki relay /otr is the host's.
	if n, _ := a.currentBuffer(); n != nil && n.Guest() && inv.Name == "/otr" {
		a.relayOTR(inv.Rest)
		return
	}
	// On a WeeChat relay /otr is WeeChat's, even if a script registered it.
	if a.weechatOTR(text, inv.Name) {
		return
	}
	// As in the terminal client, a script's command goes first. A script cannot
	// take a registry name, so this only overrides /away, which is left out of
	// the registry for that reason.
	if n, _ := a.currentBuffer(); !localOnly && a.scriptCommandLine(n, inv.Name, inv.Rest) {
		return
	}
	// WeeChat has its own /help; "/help irkki ..." is how to reach ours there.
	if n, _ := a.currentBuffer(); !localOnly && n != nil {
		if forward, local := core.WeeChatHelp(n.Profile.Backend, text); forward {
			a.forwardCommand(n, text)
			return
		} else if local != text {
			inv = command.Parse(local)
		}
	}
	// WeeChat's /debug takes arguments of its own.
	theirs := false
	if n, _ := a.currentBuffer(); !localOnly && n != nil && inv.Name == "/debug" {
		theirs = core.IsWeeChatBackend(n.Profile.Backend)
	}
	// As in the terminal, WeeChat has a /disconnect of its own.
	if n, _ := a.currentBuffer(); !localOnly && n != nil && inv.Name == "/disconnect" && inv.Rest != "" && core.IsWeeChatBackend(n.Profile.Backend) {
		a.forwardCommand(n, text)
		return
	}
	if spec, ok := command.Lookup(inv.Name); ok && !theirs {
		if err := spec.Check(inv); err != nil {
			a.localNotice(err.Error())
			return
		}
	}
	if !localOnly && inv.Name == "/search" && a.sel.net != nil && core.IsWeeChatBackend(a.sel.net.Profile.Backend) {
		a.openSearch(true, "")
		a.search.remote = true
		a.search.title = "Search WeeChat · latest 1,000 lines"
		a.search.ed.SetText(inv.Rest)
		a.runHistorySearch(inv.Rest)
		return
	}
	// "/irkki server" in a WeeChat buffer means this app's, not WeeChat's.
	if localOnly && inv.Name == "/server" {
		a.serverCommand(typed, inv.Fields)
		return
	}
	if localOnly && inv.Name == "/debug" {
		a.debugCommand(inv.Rest)
		return
	}
	a.typedLine = typed
	a.runCommand(inv)
	a.typedLine = ""
}

// weechatOTR forwards /otr to WeeChat's plugin, or says why it can't.
func (a *App) weechatOTR(text, name string) bool {
	n, _ := a.currentBuffer()
	if n == nil || !core.WeeChatOwnsCommand(n.Profile.Backend, name) {
		return false
	}
	buffer, gen := a.sel.name, n.Gen
	handled, err := n.WeeChatOTR(buffer, text, func(err error) {
		a.update(func() {
			if n.Gen == gen {
				n.Notice(buffer, "[OTR] "+err.Error())
			}
		})
	})
	if err != nil {
		n.Notice(buffer, "[OTR] "+err.Error())
	}
	return handled
}

func (a *App) sendChat(text string, action bool) {
	n, _ := a.currentBuffer()
	if n == nil || a.sel.name == "Server" {
		a.localNotice("Select a channel or conversation first.")
		return
	}
	a.sendTo(n, a.sel.name, text, action)
}

// sendTo sends a chat line and, when the server will not echo it back, shows
// it locally. The write happens off the UI goroutine.
func (a *App) sendTo(n *network, target, text string, action bool) {
	if n.IsHostWindow(target) {
		a.localNotice("The host's window takes commands, not messages.")
		return
	}
	if n.Client == nil || !n.Ready {
		n.Notice(target, "Not connected.")
		return
	}
	if n.Guest() {
		a.guestSend(n, target, text, action, 0)
		return
	}
	c, gen := n.Client, n.Gen
	go func() {
		echo, err := c.SendChat(target, text, action)
		lock := outgoingLock(c, target)
		a.update(func() {
			if n.Gen != gen {
				return
			}
			if err != nil {
				n.Notice(target, "Cannot send: "+err.Error())
				return
			}
			if echo {
				return // the server's echo is the authoritative copy
			}
			line := "<" + n.State.Nick + "> " + text
			if action {
				line = "* " + n.State.Nick + " " + text
			}
			n.State.Buffer(target).Add(core.Entry{Text: line, At: time.Now(), Lock: lock})
			if a.sel.net == n && n.State.Roster.Same(a.sel.name, target) {
				a.markSelectedRead()
			}
		})
	}()
}

// do runs an IRC call off the UI goroutine and reports an error as a notice.
func (a *App) do(n *network, fn func(c session.Client) error) {
	if n == nil || n.Client == nil || !n.Ready {
		a.localNotice("Not connected.")
		return
	}
	c, gen, buf := n.Client, n.Gen, a.sel.name
	go func() {
		if err := fn(c); err != nil {
			a.update(func() {
				if n.Gen == gen {
					n.Notice(buf, err.Error())
				}
			})
		}
	}()
}

func (a *App) runCommand(inv command.Invocation) {
	n, _ := a.currentBuffer()
	if a.refuseGuestCommand(n, inv) {
		return
	}
	rest, fields := inv.Rest, inv.Fields
	if n != nil && n.Guest() {
		chat := slices.Contains(guestChatCommands, inv.Name)
		if chat || slices.Contains(guestHostCommands, inv.Name) {
			if n.Parent == nil && len(a.mgr.Children(n.Network)) > 1 {
				a.localNotice("The host shares several networks. Click one of them first.")
				return
			}
			// The answer appears in the network's own server buffer, so that is
			// where the view goes.
			if only := a.onlyHostNetwork(n); only != n {
				n = only
				a.selectBuffer(n, "Server")
			}
		}
		if chat {
			a.guestCommand(n, a.sel.name, inv)
			return
		}
	}
	switch inv.Name {
	case "/help":
		name := ""
		if len(fields) > 0 {
			name = fields[0]
		}
		a.openHelp(name)
	case "/clear":
		if a.onConsole() {
			a.console.buf = core.Buffer{}
		}
		if n != nil {
			b := n.State.Buffer(a.sel.name)
			b.Entries, b.Lines = nil, nil
			b.SetCounts(0, 0)
		}
	case "/close":
		if a.sel.net == nil && isWindowPane(a.sel.name) {
			a.dropWindow(strings.TrimPrefix(a.sel.name, windowPrefix), true)
			return
		}
		if a.onConsole() {
			a.selectBuffer(nil, "")
			return
		}
		a.closeBuffer()
	case "/mentions":
		a.selectBuffer(nil, "")
	case "/events":
		a.eventsCommand(rest)
	case "/quiet":
		a.quietCommand(rest)
	case "/version":
		info := version.Get().String()
		switch {
		case rest == "":
			a.localNotice(info)
		case rest != "-o":
			a.localNotice("Usage: /version [-o]")
		case n == nil || a.sel.name == "Server":
			a.localNotice("Select a channel or query to send it to, or use /version without -o")
		default:
			a.sendChat(info, false)
		}
	case "/remote":
		a.remoteCommand(fields)
	case "/connect":
		if rest == "" {
			a.openConnect("")
		} else {
			a.quickConnect(rest)
		}
	case "/disconnect":
		if rest != "" {
			a.quickDisconnect(rest)
		} else if n != nil {
			if n.Guest() {
				a.localNotice("Disconnecting this computer. The host stays connected to its servers.")
			}
			a.disconnect(n)
		}
	case "/reconnect":
		if n != nil {
			a.connectSaved(n)
		}
	case "/join":
		if n == nil {
			a.localNotice("Select a network first.")
			return
		}
		key := ""
		if len(fields) > 1 {
			key = fields[1]
		}
		channels := strings.Split(fields[0], ",")
		from, here := a.sel.name, ""
		for i, channel := range channels {
			closed := n.Closed.Has(n.State.Roster, channel)
			back := n.Reopen(channel)
			if closed && len(channels) == 1 && n.WeeChatBufferID(channel) > 0 {
				a.selectBuffer(n, channel)
				return
			}
			if name, in := n.InChannel(channel); i == 0 && (in || back || n.WeeChatBufferID(channel) > 0) {
				here = channel
				if in {
					here = name
				}
			}
		}
		// A relay's chats are all the host's, so one already shared is just shown.
		if n.Guest() && len(channels) == 1 && n.HasChat(channels[0]) {
			here = channels[0]
			n.SetHidden(channels[0], false)
		}
		if n.Guest() && a.sel.name == "Server" && len(channels) == 1 && key == "" {
			if row, ok := n.HostJoinTarget(); ok {
				a.joinThroughHost(n, row, channels[0])
				return
			}
		}
		if n.Guest() {
			a.joinFrom = a.sel
			n.ExpectJoin(channels[0])
		} else {
			n.JoinFocus = channels[0]
		}
		a.do(n, func(c session.Client) error {
			if err := c.JoinKey(fields[0], key); err != nil {
				// No join to wait for, so a later one must not move the window.
				a.update(func() {
					if n.JoinFocus == channels[0] {
						n.JoinFocus = ""
					}
				})
				return err
			}
			n.ConfirmJoin(from, channels[0])
			return nil
		})
		// A channel we are already in gets no join event to switch on.
		if here != "" {
			n.JoinFocus = ""
			a.selectBuffer(n, here)
		}
	case "/part":
		if n == nil {
			return
		}
		channel, reason := a.sel.name, rest
		if len(fields) > 0 && isChannel(fields[0]) {
			channel = fields[0]
			reason = strings.TrimSpace(strings.TrimPrefix(rest, fields[0]))
		}
		if n != nil && n.Guest() {
			a.noteLeaving(n, channel)
			a.guestDo(n, func() (func() error, error) { return n.GuestPart(channel, reason) })
		} else {
			a.do(n, func(c session.Client) error { return c.Part(channel, reason) })
		}
	case "/query", "/msg":
		if n == nil {
			a.localNotice("Select a network first.")
			return
		}
		target := fields[0]
		if n.Guest() && isChannel(target) && !n.HasChat(target) {
			a.localNotice("The host doesn't share " + target + ".")
			return
		}
		n.Open(target)
		a.selectBuffer(n, target)
		if inv.Name == "/msg" {
			a.sendTo(n, target, strings.TrimSpace(strings.TrimPrefix(rest, target)), false)
		}
	case "/me":
		a.sendChat(rest, true)
	case "/nick":
		a.do(n, func(c session.Client) error { return c.Nick(fields[0]) })
	case "/whois":
		if n != nil && n.Guest() {
			buffer := a.sel.name
			a.guestDo(n, func() (func() error, error) { return n.GuestWhois(buffer, fields[0]) })
			return
		}
		a.do(n, func(c session.Client) error { return c.Whois(fields[0]) })
	case "/masks":
		a.openMasks(n, a.sel.name)
	case "/list":
		a.openBrowser(n, rest)
	case "/topic":
		if n == nil || !isChannel(a.sel.name) {
			a.localNotice("Select a channel first.")
			return
		}
		channel := a.sel.name
		if n.Guest() && rest == "" {
			a.localNotice("Topic: " + n.State.Buffer(channel).Topic)
			return
		}
		switch rest {
		case "":
			a.do(n, func(c session.Client) error { return c.Topic(channel) })
		case "-":
			a.setTopic(n, channel, "")
		default:
			a.setTopic(n, channel, rest)
		}
	case "/buffer":
		a.openBufferManager(n)
	case "/go":
		a.goCommand(rest)
	case "/netstatus":
		a.netstatus()
	case "/cap":
		a.capCommand(fields)
	case "/userinfo":
		if len(fields) == 0 {
			a.localNotice("Usage: /userinfo nickname")
			return
		}
		a.userInfo(fields[0])
	case "/save":
		a.localNotice("Everything is saved as you change it: profiles, layout, theme and settings.")
	case "/keybinds":
		a.openKeybindings()
	case "/config":
		a.configCommand(rest)
	case "/settings", "/theme":
		if inv.Name == "/settings" && strings.EqualFold(rest, "weechat") {
			a.weeChatSettings(n)
			return
		}
		if strings.HasPrefix("keys", strings.ToLower(rest)) && rest != "" || strings.HasPrefix(strings.ToLower(rest), "keybind") {
			a.openKeybindings()
			return
		}
		section := rest
		if inv.Name == "/theme" {
			section = "appearance"
		}
		a.openSettings(section)
	case "/search":
		a.openSearch(true, rest)
	case "/find":
		a.openSearch(false, "")
		a.search.ed.SetText(rest)
		a.runFind()
	case "/mute", "/hideevents":
		a.bufferFlagCommand(inv.Name[1:], rest)
	case "/hide":
		if n == nil || a.sel.name == "Server" {
			a.localNotice("/hide applies to a channel or query")
			return
		}
		n.SetHidden(a.sel.name, true)
		a.closedTo(n)
	case "/move":
		pos, err := strconv.Atoi(fields[0])
		if n == nil || a.sel.name == "Server" || err != nil || pos < 1 {
			a.localNotice("Usage: /move N (N is 1 or more) in a channel or query")
			return
		}
		n.Move(a.sel.name, pos-1)
	case "/ignore", "/unignore":
		a.ignoreCommand(inv.Name == "/unignore", rest)
	case "/typing":
		a.typingCommand(fields)
	case "/history":
		if n == nil || a.sel.name == "Server" && !n.Guest() {
			a.localNotice("/history loads older lines of a channel or query")
			return
		}
		if !n.CanRequestOlder(a.sel.name) {
			a.localNotice("No older history is available here.")
			return
		}
		n.RequestHistory(a.sel.name, true)
	case "/networks":
		if n != nil && core.IsWeeChatBackend(n.Profile.Backend) {
			a.weeChatNetworks(n)
			return
		}
		if n == nil {
			a.localNotice("Select a network first.")
			return
		}
		root := n
		if n.Parent != nil {
			root = a.netOf(n.Parent)
		}
		root.Discover()
		if (root.BouncerKind() != "" || root.HasInjectedNetworks()) && root.Listed() {
			a.openNetworks(root)
		}
	case "/vault":
		a.vaultCommand(rest)
	case "/numbers":
		a.numbersCommand(rest)
	case "/debug":
		// WeeChat has a /debug of its own.
		if n != nil && core.IsWeeChatBackend(n.Profile.Backend) {
			a.forwardCommand(n, inv.Raw)
			return
		}
		a.debugCommand(rest)
	case "/server":
		// In a WeeChat buffer /server is WeeChat's own command.
		// It never falls through to this computer, sent or not.
		if n != nil && core.IsWeeChatBackend(n.Profile.Backend) {
			if !a.forwardCommand(n, inv.Raw) {
				a.localNotice("Not sent to WeeChat. For this computer's servers, type /irkki server.")
			}
			return
		}
		line := a.typedLine
		if line == "" {
			line = inv.Raw
		}
		a.serverCommand(line, inv.Fields)
	case "/op", "/deop", "/voice", "/devoice", "/kick", "/ban", "/unban", "/ctcp":
		action, _, err := irc.ParseTool(a.sel.name, inv.Normalized())
		if err != nil {
			a.localNotice(err.Error())
			return
		}
		a.do(n, func(c session.Client) error { return c.Tool(action) })
	case "/saved":
		a.savedCommand(fields)
	case "/catchup":
		a.catchupCommand(fields)
	case "/script":
		a.scriptCommand("/script " + rest)
	case "/paste":
		a.pasteCommand(rest)
	case "/share":
		a.shareCommand(rest)
	case "/away":
		// Not in the shared registry: scripts may already define /away, and
		// the registry reserves its names against them. submit has already
		// given a script's /away its turn.
		reason := strings.TrimSpace(rest)
		done := "Marked away: " + reason
		if reason == "" {
			done = "You are no longer marked away."
		}
		// A relay can refuse, so it only says so once the host has taken it.
		guest := n != nil && n.Guest()
		a.do(n, func(c session.Client) error {
			err := c.Away(reason)
			if err == nil && guest {
				a.update(func() { a.localNotice(done) })
			}
			return err
		})
		if n != nil && n.Client != nil && n.Ready && !guest {
			a.localNotice(done)
		}
	case "/notify":
		a.notifyCommand(fields)
	default:
		if a.scriptCommandLine(n, inv.Name, rest) {
			return
		}
		if spec, ok := command.Lookup(inv.Name); ok && spec.Where&command.GUI != 0 {
			a.localNotice(fmt.Sprintf("%s is not yet available in the Gio client.", inv.Name))
			return
		}
		if n != nil && n.IRC != nil && irc.IsServerCommand(inv.Name) {
			client, buffer := n.IRC, a.sel.name
			a.do(n, func(session.Client) error { return client.ServerCommand(buffer, inv.Name, rest) })
			return
		}
		if _, known := command.Lookup(inv.Name); !known && n != nil && a.forwardCommand(n, inv.Raw) {
			return
		}
		a.localNotice(fmt.Sprintf("Unknown command %s. Type /help for the list.", inv.Name))
	}
}

// forwardCommand hands a line to the backend of a relay connection. It reports
// false for other connections.
func (a *App) forwardCommand(n *network, text string) bool {
	return a.forwardBufferCommand(n, a.sel.name, text)
}

func (a *App) forwardBufferCommand(n *network, buffer, text string) bool {
	gen := n.Gen
	handled, err := n.ForwardCommand(buffer, text, func(err error) {
		a.update(func() {
			if n.Gen == gen {
				n.Notice(buffer, err.Error())
			}
		})
	})
	if err != nil {
		n.Notice(buffer, err.Error())
	}
	return handled
}

// bufferFlagCommand handles /mute and /hideevents for the buffer on screen.
func (a *App) bufferFlagCommand(name, arg string) {
	n, _ := a.currentBuffer()
	if n == nil || a.sel.name == "Server" {
		a.localNotice("/" + name + " applies to a channel or query")
		return
	}
	flag, label := core.FlagMute, "Muted"
	if name == "hideevents" {
		flag, label = core.FlagHideEvents, "Hiding join/part/quit lines"
	}
	on, ok := core.ParseToggle(strings.TrimSpace(arg), n.Profile.BufferFlag(n.State.Roster, a.sel.name, flag))
	if !ok {
		a.localNotice("Usage: /" + name + " [on|off]")
		return
	}
	n.SetFlag(a.sel.name, flag, on)
	state := "off"
	if on {
		state = "on"
	}
	a.localNotice(label + " " + a.sel.name + ": " + state)
}

// ignoreCommand edits the ignore list, which every client shares through
// config.toml.
func (a *App) ignoreCommand(remove bool, rule string) {
	n, _ := a.currentBuffer()
	rules := a.mgr.Prefs.IgnoreRules
	rule = strings.TrimSpace(rule)
	if rule == "" {
		if len(rules) == 0 {
			a.localNotice("Nobody is ignored.")
		} else {
			a.localNotice("Ignoring: " + strings.Join(rules, ", "))
		}
		return
	}
	roster := irc.NewRoster()
	if n != nil {
		roster = n.State.Roster
	}
	out, ok := core.EditIgnores(roster, rules, rule, remove)
	if !ok {
		a.localNotice("Invalid ignore rule " + rule)
		return
	}
	a.mgr.Prefs.IgnoreRules = out
	if a.mgr.Persist {
		a.saves.add(func() {
			_ = core.UpdateConfig(func(cfg *core.Config) error { cfg.IgnoreRules = append([]string(nil), out...); return nil })
		})
	}
	if remove {
		a.localNotice("No longer ignoring " + rule)
	} else {
		a.localNotice("Ignoring " + rule)
	}
}

// typingCommand handles /typing [show|send] [on|off].
func (a *App) typingCommand(fields []string) {
	p := &a.mgr.Prefs
	state := func() string {
		text := "Typing: showing " + onOff(p.ShowTyping) + ", sending " + onOff(p.SendTyping)
		if n, _ := a.currentBuffer(); n != nil && n.Guest() {
			text += " · sending isn't supported over a relay"
		}
		return text
	}
	if len(fields) == 0 {
		a.localNotice(state())
		return
	}
	toggle := ""
	if len(fields) > 1 {
		toggle = fields[1]
	}
	switch strings.ToLower(fields[0]) {
	case "show":
		if on, ok := core.ParseToggle(toggle, p.ShowTyping); ok && len(fields) <= 2 {
			p.ShowTyping = on
			a.saveTyping()
			a.localNotice(state())
			return
		}
	case "send":
		if on, ok := core.ParseToggle(toggle, p.SendTyping); ok && len(fields) <= 2 {
			p.SendTyping = on
			a.saveTyping()
			a.localNotice(state())
			return
		}
	}
	a.localNotice("Usage: /typing [show|send] [on|off]")
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// vaultCommand handles /vault [lock|unlock].
func (a *App) vaultCommand(arg string) {
	// The demo must not open the real password store.
	if a.demo {
		a.localNotice("The demo has no password store.")
		return
	}
	go func() {
		_, vault, err := a.resolveStore()
		a.update(func() {
			switch {
			case err != nil:
				a.localNotice(err.Error())
			case vault == nil:
				a.localNotice("Passwords are kept in the system credential store; there is no vault to lock.")
			case strings.TrimSpace(arg) == "passwd" || strings.TrimSpace(arg) == "password":
				if !vault.Exists() {
					a.localNotice("No master password yet; it is created when you first save a password.")
					return
				}
				a.unlockVault(vault, func(ok bool) {
					if ok {
						a.changeVaultPassword(vault, "")
					}
				})
			case strings.TrimSpace(arg) == "lock":
				vault.Lock()
				a.localNotice("Saved passwords are locked.")
			case strings.TrimSpace(arg) == "" || strings.TrimSpace(arg) == "unlock":
				a.unlockVault(vault, func(ok bool) {
					if ok {
						a.localNotice("Saved passwords are unlocked.")
					}
				})
			default:
				a.localNotice("Usage: /vault [lock|unlock|passwd]")
			}
		})
	}()
}

// goCommand is /go [number|name]. A number is a position in the sidebar order,
// counted from 1. A name is matched the way the buffer switcher matches it, and
// the best hit wins. With no argument it returns to the previous buffer.
func (a *App) goCommand(arg string) {
	a.quiet()
	arg = strings.TrimSpace(arg)
	refs := a.allBuffers()
	if arg == "" {
		a.jumpLast()
		return
	}
	if num, err := strconv.Atoi(arg); err == nil {
		if num < 1 || num > len(refs) {
			a.localNotice(fmt.Sprintf("No buffer number %d. There are %d.", num, len(refs)))
			return
		}
		a.selectBuffer(refs[num-1].net, refs[num-1].name)
		return
	}
	// A chat of that name wins over this window when typed otherwise, and a
	// host's window never does.
	if arg == session.HostWindow || strings.EqualFold(arg, session.HostWindow) && !slices.ContainsFunc(refs, func(r bufferRef) bool {
		return !r.net.IsHostWindow(r.name) && strings.EqualFold(strings.TrimLeft(r.name, "#&"), session.HostWindow)
	}) {
		a.selectBuffer(nil, consoleView)
		return
	}
	// A host's window can be closed, which hides it. This brings it back.
	if window, host, ok := strings.Cut(arg, " @ "); ok && strings.EqualFold(window, session.HostWindow) {
		for _, n := range a.networks() {
			if n.IsHostWindow(session.HostWindow) && n.HasBuffer(session.HostWindow) && strings.EqualFold(n.Label(), host) {
				n.SetHidden(session.HostWindow, false)
				a.selectBuffer(n, session.HostWindow)
				a.aimAt(n)
				return
			}
		}
	}
	if strings.EqualFold(arg, session.HostWindow) {
		refs = slices.DeleteFunc(refs, func(r bufferRef) bool { return r.net.IsHostWindow(r.name) })
	}
	labels := make([]string, len(refs))
	for i, r := range refs {
		labels[i] = a.netLabel(r.net) + " · " + r.name
	}
	hits := core.RankFuzzy(arg, labels)
	if len(hits) == 0 {
		a.localNotice("No buffer matches " + arg + ".")
		return
	}
	a.selectBuffer(refs[hits[0]].net, refs[hits[0]].name)
}
