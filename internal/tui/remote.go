package tui

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

var remoteAlias = regexp.MustCompile("^[A-Za-z0-9_-]{1,48}$")

// Store the destination and secret as one credential so changing a URL
// can never implicitly reuse the old host's password.
type remoteLogin struct {
	URL, Password string
	AllowPlain    bool
}

func (a *app) relayStoreReady() bool {
	if a.credentialStorePending || a.browser.storeFailed || a.keychain == nil {
		a.message("Relay requires available password storage")
		return false
	}
	if a.vault != nil && !a.vault.Unlocked() {
		a.message("Unlock saved passwords with /vault unlock first")
		return false
	}
	return true
}

// A locked vault defers automatic connections until the first unlock.
// Never reopen a manually disconnected guest on later unlocks.
func (a *app) startRemotes() {
	if !a.persist || a.remoteStartupDone || a.vault != nil && !a.vault.Unlocked() {
		return
	}
	a.remoteStartupDone = true
	cfg, err := core.LoadConfig()
	if err != nil {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.RemoteAutoconnect)) {
		if cfg.RemoteAutoconnect[name] && remoteAlias.MatchString(name) && a.remoteGeneration[name] == 0 {
			a.openRemote(name, false)
		}
	}
}

func (a *app) openRemote(name string, focus bool) {
	if a.remoteGeneration == nil {
		a.remoteGeneration = make(map[string]uint64)
	}
	a.remoteGeneration[name]++
	generation, store := a.remoteGeneration[name], a.keychain
	go func() {
		data, err := store.Get("irkki:remote:v1:" + name)
		var login remoteLogin
		if err == nil {
			err = json.Unmarshal([]byte(data), &login)
		}
		// Older previews stored only the credential. Index it after the
		// first explicit lookup so existing users need not re-enter it.
		if focus && err == nil && login.Password != "" {
			cfg, readErr := core.LoadConfig()
			if _, known := cfg.RemoteAutoconnect[name]; !known && (readErr == nil || core.MissingProfiles(readErr)) {
				err = saveRemoteIndex(name, false, false)
			}
		}
		a.post(func() {
			if generation != a.remoteGeneration[name] || !a.relayStoreReady() {
				return
			}
			if err != nil || login.Password == "" {
				a.message("Cannot load remote · /remote add " + name + " URL")
				return
			}
			p := core.Profile{ID: "remote:" + name, Backend: "irkki", Name: name, Address: login.URL, DisableTLS: login.AllowPlain, Reconnect: true}
			if focus {
				a.connect(p, login.Password, "")
			} else {
				a.connectNetwork(p, login.Password, "", false)
			}
		})
	}()
}

func (a *app) listRemotes() {
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		a.report("Cannot load remotes")
		return
	}
	var rows []string
	for _, name := range slices.Sorted(maps.Keys(cfg.RemoteAutoconnect)) {
		if !remoteAlias.MatchString(name) {
			continue
		}
		label := name
		if cfg.RemoteAutoconnect[name] {
			label += " (auto)"
		}
		for _, n := range a.networks {
			if n.profile.Backend == "irkki" && n.profile.ID == "remote:"+name {
				label += " " + remoteStatus(n, false)
			}
		}
		rows = append(rows, label)
	}
	if len(rows) == 0 {
		a.report("No saved remotes · /remote add")
		return
	}
	a.reportBlock("Remotes", rows, "Remotes · "+strings.Join(rows, " · "))
}

func saveRemoteIndex(name string, auto, remove bool) error {
	return core.UpdateConfig(func(cfg *core.Config) error {
		if remove {
			delete(cfg.RemoteAutoconnect, name)
			return nil
		}
		if cfg.RemoteAutoconnect == nil {
			cfg.RemoteAutoconnect = make(map[string]bool)
		}
		cfg.RemoteAutoconnect[name] = auto
		return nil
	})
}

func (a *app) beginRemoteSave(name string) {
	if a.remoteSaving == nil {
		a.remoteSaving = make(map[string]bool)
	}
	a.remoteSaving[name] = true
	if a.remoteGeneration == nil {
		a.remoteGeneration = make(map[string]uint64)
	}
	a.remoteGeneration[name]++
}

func (a *app) remoteCommand(args []string) {
	const usage = "/remote add NAME URL [-allow-plain] | connect|reconnect|disconnect|remove|status NAME | list | autoconnect NAME on|off | run NAME status|clients|logins|list|networks, connect|disconnect|reconnect NETWORK, or join NETWORK #channel"
	if len(args) == 0 || len(args) == 1 && strings.EqualFold(args[0], "list") {
		a.listRemotes()
		return
	}
	if len(args) > 0 && strings.EqualFold(args[0], "run") {
		a.remoteRun(args[1:])
		return
	}
	if len(args) == 1 && strings.EqualFold(args[0], "status") && a.selected.n != nil && a.selected.n.profile.Backend == "irkki" {
		args = append(args, a.selected.n.profile.Name)
	}
	if len(args) < 2 || !remoteAlias.MatchString(args[1]) {
		a.report(usage)
		return
	}
	sub, name := strings.ToLower(args[0]), strings.ToLower(args[1])
	key := "irkki:remote:v1:" + name
	id := "remote:" + name
	if a.remoteSaving[name] && sub != "disconnect" {
		a.report("Remote save in progress")
		return
	}
	if sub == "autoconnect" && len(args) == 3 && (args[2] == "on" || args[2] == "off") {
		cfg, err := core.LoadConfig()
		if _, ok := cfg.RemoteAutoconnect[name]; err != nil || !ok {
			a.report("Save the remote with /remote add first")
			return
		}
		if saveRemoteIndex(name, args[2] == "on", false) != nil {
			a.report("Cannot save autoconnect")
			return
		}
		a.report("Remote " + name + " autoconnect " + args[2])
		return
	}
	if sub != "add" && len(args) != 2 {
		a.report(usage)
		return
	}
	if sub == "status" {
		for _, n := range a.networks {
			if n.profile.Backend == "irkki" && n.profile.ID == id {
				a.report(name + " · " + remoteStatus(n, true))
				return
			}
		}
		a.report("No active session · /remote connect " + name)
		return
	}
	if sub == "disconnect" || sub == "remove" {
		if a.remoteGeneration == nil {
			a.remoteGeneration = make(map[string]uint64)
		}
		a.remoteGeneration[name]++
	}
	if sub == "disconnect" {
		for _, n := range a.networks {
			if n.profile.ID == id && n.profile.Backend == "irkki" {
				a.disconnectNetwork(n)
				return
			}
		}
		a.report("Remote is not connected")
		return
	}
	if !a.relayStoreReady() {
		return
	}
	store := a.keychain
	switch sub {
	case "add":
		plain := len(args) == 4 && args[3] == "-allow-plain"
		if len(args) != 3 && !plain {
			a.report(usage)
			return
		}
		u, err := relayapi.Endpoint(args[2], plain)
		if err != nil {
			a.report(err.Error())
			return
		}
		form := tview.NewForm()
		var password string
		form.AddPasswordField("Relay password", "", 32, '*', func(s string) { password = s })
		form.AddButton("Save", func() {
			if len(password) < 12 || len(password) > 1024 {
				a.message("Use a relay password of 12–1024 bytes")
				return
			}
			a.dismiss()
			a.beginRemoteSave(name)
			data, _ := json.Marshal(remoteLogin{u.String(), password, plain})
			go func() {
				cfg, err := core.LoadConfig()
				previous, existed := cfg.RemoteAutoconnect[name]
				if err == nil || core.MissingProfiles(err) {
					// Disable automatic login before replacing the destination.
					err = saveRemoteIndex(name, false, false)
					if err == nil {
						err = store.Set(key, string(data))
						if err != nil {
							_ = saveRemoteIndex(name, previous, !existed)
						}
					}
				}
				a.post(func() {
					delete(a.remoteSaving, name)
					if err != nil {
						a.report("Cannot save remote")
						return
					}
					a.report("Remote saved, password not checked yet · /remote connect " + name)
				})
			}()
		}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
		title := "Save " + name + " · " + clean(u.String())
		if u.Scheme == "http" {
			title += " · UNENCRYPTED"
		}
		a.modal(title, form)
	case "connect", "reconnect":
		a.openRemote(name, true)
	case "remove":
		a.beginRemoteSave(name)
		for _, n := range slices.Clone(a.networks) {
			if n.profile.ID == id && n.profile.Backend == "irkki" {
				a.disconnectNetwork(n)
				if a.flat(n) {
					back := a.selected
					// Closing clears the composer, so keep what is in it.
					if back.n == nil {
						a.closeNetwork(n)
						continue
					}
					a.view(back).Draft = a.input.GetText()
					a.closeNetwork(n)
					if back.n != n {
						a.selectBuffer(back)
					}
				}
			}
		}
		go func() {
			err := store.Delete(key)
			if err == nil {
				err = saveRemoteIndex(name, false, true)
			}
			a.post(func() {
				delete(a.remoteSaving, name)
				if err != nil {
					a.report("Cannot remove remote")
					return
				}
				a.report("Removed remote " + name)
			})
		}()
	default:
		a.report(usage)
	}
}

// Replace the bounded window on each revision. Never infer identity from
// channel names or timestamps, which may coincide on different networks.
func (a *app) irkkiState(n *network, data []byte) {
	var state relayapi.Delivery
	if json.Unmarshal(data, &state) != nil {
		return
	}
	// A restarted listener can reuse numeric IDs. Scope the UI selection
	// and drafts to the specific listener that assigned them.
	statusName := func(b relayapi.Buffer) string {
		return fmt.Sprintf("irkki.%s.%d.%d.status", state.Epoch, b.Network, b.Group)
	}
	bufferName := func(b relayapi.Buffer) string {
		if b.Status {
			return statusName(b)
		}
		return fmt.Sprintf("irkki.%s.%d.%d", state.Epoch, b.Network, b.ID)
	}
	present := map[string]bool{"Server": true}
	seen := make(map[relay.ID]bool)
	for _, b := range state.Buffers {
		present[bufferName(b)] = true
		seen[b.Binding()] = true
	}
	// One status buffer per network on the host, so its row can be opened. An
	// older host, or one that keeps server buffers, sends none: stand in an
	// empty one.
	statuses := make(map[string]relay.Buffer)
	for _, b := range state.Buffers {
		name := statusName(b)
		if b.Status {
			continue
		}
		statuses[name] = relay.Buffer{Name: name, ShortName: clean(b.Server), LastRead: -1, Local: map[string]string{
			"type": "server", "server": clean(b.Server), "server_id": fmt.Sprintf("%d.%d", b.Network, b.Group), "channel": clean(b.Server), "nick": clean(b.Nick),
		}}
		present[name] = true
	}
	for _, b := range state.Buffers {
		if b.Status {
			delete(statuses, statusName(b))
		}
	}
	for name, meta := range n.metadata {
		if meta.Local["type"] == "server" && !present[name] {
			delete(n.metadata, name)
		}
	}
	a.keepDrafts(n, present)
	for id, name := range n.ids {
		if !seen[id] {
			n.state.Roster.ForgetRelayChannel(name)
			if present[name] {
				delete(n.ids, id)
				if _, standIn := statuses[name]; standIn && n.remote[name] == id {
					delete(n.remote, name)
				}
				if n.scriptIDs != nil {
					n.scriptIDs.Delete(id)
				}
			} else {
				if a.selected == (selection{n, name}) {
					a.selectBuffer(selection{n, "Server"})
					a.movedHome()
				}
				a.closeRelayBuffer(n, relay.Buffer{ID: id})
			}
		}
	}
	// Reconnect restores cached buffers before we receive the first
	// snapshot, when the current relay ID map is still empty.
	if a.selected.n == n && !present[a.selected.name] {
		a.selectBuffer(selection{n, "Server"})
		a.movedHome()
	}
	a.leftDrafts(n)
	for name := range n.shown {
		if !present[name] {
			delete(n.shown, name)
		}
	}
	n.state.Buffers = slices.DeleteFunc(n.state.Buffers, func(b *core.Buffer) bool { return !present[b.Name] })
	windows := make(map[relay.ID]remoteWindow, len(state.Buffers))
	// Cursors rise across the whole listener, so anything above the newest one
	// seen is new. The first snapshot only sets the mark.
	seenBefore := n.remoteSeen
	n.remoteTyping = make(map[string]string)
	for _, b := range state.Buffers {
		name := bufferName(b)
		meta := relay.Buffer{ID: b.Binding(), Name: name, ShortName: clean(b.Name), LastRead: -1, Local: map[string]string{
			"type": "channel", "server": clean(b.Server), "server_id": fmt.Sprintf("%d.%d", b.Network, b.Group), "channel": clean(b.Name), "nick": clean(b.Nick),
		}}
		if b.Private {
			meta.Local["type"] = "private"
		}
		if b.Status {
			meta.Local["type"], meta.Local["channel"] = "server", clean(b.Server)
			meta.ShortName = clean(b.Server)
		}
		if b.Host {
			label := consoleName + " @ " + n.profile.Name
			meta.Local["host"], meta.Local["server"], meta.Local["channel"], meta.ShortName = "1", label, label, label
		}
		// Line-only revisions carry the full member list. Leave Root empty
		// to preserve the installed roster, but explicitly install empty
		// membership when the last person leaves or a binding changes.
		group := n.groups[name]
		if !b.Status && (n.ids[meta.ID] != name || group.ID == 0 || !n.state.Roster.Has(name) ||
			!slices.EqualFunc(group.Nicks, b.Members, func(old relay.Nick, next relayapi.Member) bool {
				return old.Name == next.Nick && old.Prefix == next.Prefix
			})) {
			meta.Root.ID = 1
			meta.Root.Nicks = make([]relay.Nick, len(b.Members))
			for i, m := range b.Members {
				meta.Root.Nicks[i] = relay.Nick{Name: clean(m.Nick), Prefix: clean(m.Prefix), Visible: true}
			}
		}
		a.relayBuffer(n, meta)
		buf := n.state.Buffer(name)
		buf.Topic = clean(b.Topic)
		old := n.remoteWindows[b.Binding()]
		window := remoteWindow{more: b.HasOlder}
		var prefix []core.Entry
		if replay, disjoint := state.Replay[b.ID]; disjoint {
			if replay == nil {
				msg := "Relay gap in " + clean(b.Server) + " / " + clean(b.Name) + " · some live messages could not be recovered"
				n.state.Buffer("Server").Append(msg)
				// It names the host's channels, so this computer's guests
				// don't get it.
				if a.flat(n) {
					a.consoleWrite(false, []string{"[" + n.profile.Name + "] " + msg})
				}
				a.message(msg)
				b.ReadTarget = 0
			} else {
				prefix = buf.Entries
				b.Lines = slices.Concat(replay, b.Lines)
				window.expanded = true
				window.more = old.more
			}
		} else if b.HasOlder && len(b.Lines) > 0 && (old.expanded || n.historyPending[n.state.Roster.Fold(name)]) {
			// Keep the older prefix only across an exact overlap in this binding.
			cursor := b.Lines[0].Cursor
			i := slices.IndexFunc(buf.Entries, func(e core.Entry) bool { return e.RelayCursor == cursor })
			if cursor != 0 && i >= 0 {
				prefix = buf.Entries[:i]
				window = old
			}
		}
		if b.Typing != "" {
			n.remoteTyping[name] = clean(b.Typing)
		}
		var fresh *relayapi.Line
		for i, line := range b.Lines {
			n.remoteSeen = max(n.remoteSeen, line.Cursor)
			// Lines the host first shares now can be old, such as a reopened chat.
			if n.remoteAlerts && line.Cursor > seenBefore && line.Highlight && !line.Playback && time.Since(line.At) < 5*time.Minute {
				fresh = &b.Lines[i]
			}
		}
		entries := make([]core.Entry, len(prefix), len(prefix)+len(b.Lines))
		copy(entries, prefix)
		for _, line := range b.Lines {
			entries = append(entries, remoteEntry(line, buf))
		}
		if b.Status || b.Private && secretChat(b.Name) {
			entries = keepLocal(entries, buf.Entries)
		}
		// The first lines of a server buffer are history, not unread.
		history := b.Status && buf.ReadAt.IsZero() && len(entries) > 0
		buf.ReplaceRemoteWindow(entries)
		if history {
			buf.MarkRead(entries[len(entries)-1].At)
		}
		if fresh != nil {
			alerted := remoteEntry(*fresh, buf)
			a.alert(n, name, alerted)
		}
		window.writable = b.Target != 0
		window.queued = old.queued && b.ReadTarget == old.readTarget
		window.readTarget = b.ReadTarget
		window.sent, window.reading = old.sent, old.reading
		windows[b.Binding()] = window
	}
	n.remoteWindows = windows
	for name, meta := range statuses {
		n.state.Buffer(name)
		n.rememberMetadata(meta)
	}
	a.returnDrafts(n)
	n.remoteAlerts = true
	a.refreshTyping()
	a.chatCache = nil
}

// A newer update can already be in the socket queue. Acknowledge only
// the exact window installed by irkkiState on the UI loop.
func (a *app) syncRemoteRead(n *network, b *core.Buffer) {
	id := n.remote[b.Name]
	w := n.remoteWindows[id]
	client, ok := n.relay.(interface{ MarkRead(relay.ID, uint64) error })
	if !ok || w.readTarget == 0 || w.sent == w.readTarget || n.ids[id] != b.Name {
		return
	}
	if w.reading {
		w.queued = true
		n.remoteWindows[id] = w
		return
	}
	w.reading = true
	w.sent = w.readTarget
	n.remoteWindows[id] = w
	gen := n.generation
	go func() {
		err := client.MarkRead(id, w.readTarget)
		a.post(func() {
			current, exists := n.remoteWindows[id]
			if gen != n.generation || !exists || current.sent != w.readTarget || n.ids[id] != b.Name {
				return
			}
			queued := current.queued
			current.reading, current.queued = false, false
			n.remoteWindows[id] = current
			if queued {
				// A render during the request may have acknowledged a newer window locally.
				a.syncRead(n, b)
			} else if err != nil && current.readTarget == w.readTarget {
				a.message("Relay read marker was not synchronized")
			}
		})
	}()
}

func remoteStatus(n *network, details bool) string {
	if n.status != "connected" {
		label := n.status
		if strings.HasPrefix(label, "retry in ") {
			label = fmt.Sprintf("attempt %d · %s", n.retry.Attempts, retryStatus(n))
		}
		if details && n.connectionError != "" {
			label += " · " + clean(n.connectionError)
		}
		return label
	}
	client, ok := n.relay.(*relayapi.Client)
	if !ok {
		return n.status
	}
	label := "connected · HTTPS"
	if strings.HasPrefix(n.profile.Address, "http://") {
		label = "connected · HTTP (unencrypted)"
	}
	if client.Supports("read-only") {
		label += " · read-only"
	}
	if details {
		var caps []string
		for _, cap := range []string{"send", "history", "me", "query", "msg", "read", "join", "part", "nick", "topic", "whois", "away", "invite", "notice", "ctcp", "op", "deop", "voice", "devoice", "kick", "ban", "unban", "mode", "close", "otr", "service", "status-v1", "host-v1"} {
			if client.Supports(cap) {
				caps = append(caps, cap)
			}
		}
		if client.Capabilities() == nil {
			label += " · legacy host, capabilities unknown"
		} else {
			label += " · " + strings.Join(caps, " ")
		}
	}
	return label
}

func (a *app) remoteWhois(s selection, id relay.ID, nick string) {
	n, gen := s.n, s.n.generation
	client, ok := n.relay.(*relayapi.Client)
	if !ok {
		return
	}
	a.message("Looking up " + clean(nick))
	go func() {
		lines, err := client.Whois(id, nick)
		a.post(func() {
			if gen != n.generation || a.selected != s || !n.isRelayStatus(s.name) && n.remote[s.name] != id {
				return
			}
			if err != nil {
				a.message(err.Error())
				return
			}
			if a.pages.HasPage("dialog") {
				return
			}
			for i, line := range lines {
				lines[i] = clean(line)
			}
			form := tview.NewForm().AddTextView("WHOIS ", clean(nick), 52, 1, false, false).AddTextView("Details ", strings.Join(lines, "\n"), 52, 12, false, true)
			form.AddButton("Close", a.dismiss).SetCancelFunc(a.dismiss)
			a.modal("Relay user information", form)
		})
	}()
}

func nicknameChoices(s selection, nick string) []string {
	n := s.n
	if n == nil || n.profile.Backend != "irkki" {
		return nickChoices
	}
	client, ok := n.relay.(*relayapi.Client)
	if !ok || !n.remoteWindows[n.remote[s.name]].writable {
		return []string{"Copy", "Find lines"}
	}
	choices := []string{"Address"}
	self := n.ownNick(s.name)
	if s.isChannel() && slices.ContainsFunc(n.state.Roster.Members(s.name), func(m irc.Member) bool { return m.Nick == nick }) {
		other := !n.state.Roster.Same(nick, self)
		if other && client.Supports("query") && !strings.HasSuffix(strings.ToLower(nick), "serv") {
			choices = append(choices, "Query")
		}
		if client.Supports("whois") {
			choices = append(choices, "WHOIS")
		}
		if other && strings.ContainsAny(n.state.Roster.Prefix(s.name, self), "~&@") {
			for _, action := range []string{"Op", "Deop", "Voice", "Devoice", "Kick"} {
				if client.Supports(strings.ToLower(action)) {
					choices = append(choices, action)
				}
			}
		}
	}
	return append(choices, "Copy", "Find lines")
}

func (a *app) remoteNickMenu(nick string) {
	if a.classic() {
		a.showPanel(panelNick, nick)
		return
	}
	s := a.selected
	gen, id := s.n.generation, s.n.remote[s.name]
	list := tview.NewList().ShowSecondaryText(false)
	for _, choice := range nicknameChoices(s, nick) {
		if choice == "Find lines" {
			continue
		}
		list.AddItem(choice, "", 0, func() {
			a.dismiss()
			if a.selected != s || s.n.generation != gen || s.n.remote[s.name] != id || !slices.Contains(nicknameChoices(s, nick), choice) || nick == "" || strings.ContainsAny(nick, " ,:\r\n\t\x00\x01") {
				a.message("Select a nickname again")
				return
			}
			a.performNickAction(choice, nick)
		})
	}
	a.listModal(tview.Escape(clean(nick)), list, list.GetItemCount())
}
