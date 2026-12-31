package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
	"sort"
	"strconv"
	"strings"
	"time"
)

type bufferView struct {
	expanded    map[string]bool
	visited     uint64
	LocallyRead bool
	heldDraft   bool
	// rebound marks a relay guest's draft restored under a new name.
	rebound                 bool
	Read                    core.ReadSync
	Draft, Scratch, Divider string
	Inputs                  []string
	Index, Row, Column      int
	Hold                    bool
}

func (a *app) view(s selection) *bufferView {
	if s.n.views == nil {
		s.n.views = map[string]*bufferView{}
	}
	key := s.n.state.Roster.Fold(s.name)
	v := s.n.views[key]
	if v == nil {
		v = &bufferView{Index: -1}
		s.n.views[key] = v
	}
	return v
}
func entryKey(e core.Entry) string {
	if e.ID != "" {
		return e.ID
	}
	return e.At.String() + "|" + e.Text
}
func (a *app) selectBuffer(s selection) {
	if a.classic() && isScripts(s) && a.scripts != nil {
		a.showStudio("Local")
		return
	}
	if a.chrome.panel.kind != panelClosed {
		a.chrome.panel = classicPanel{}
		a.relayout()
	}
	if s.n != nil && a.hidden(s.n, s.name) {
		s = a.consoleSelection()
	}
	// Leaving the window returns its input to this computer, before the draft
	// is put away.
	if !isConsole(s) {
		a.dropTarget()
	}
	a.clearChatSelection()
	// Keep each pane in place when a jump targets the visible split.
	if a.classic() && s.n != nil && s == a.splitSelection && s != a.selected && !isMentions(s) {
		if a.selected.n == nil || isVirtual(a.selected) && !isMentions(a.selected) {
			a.splitSelection = selection{}
		} else {
			a.splitSelection = a.selected
		}
		a.splitActive = !a.splitActive
		a.relayout()
	}
	a.completion = nil
	a.completionRequest++
	a.completionBusy = false
	if a.selected.n != nil {
		if a.selected != s {
			a.restoreFSet(a.selected.n)
		}
		v := a.view(a.selected)
		v.Draft = a.input.GetText()
		v.Row, v.Column = a.chat.GetScrollOffset()
		v.Divider = ""
	}
	if isHelp(s) && a.selected.n != nil && !isVirtual(a.selected) {
		a.help.back = a.selected
	}
	if a.selected.n != nil && a.selected != s {
		a.chrome.visited++
		a.view(a.selected).visited = a.chrome.visited
		a.previous = a.selected
	}
	a.typingStop()
	changed := a.selected != s
	switched := s.n != nil && !isVirtual(s) && !isWindow(s) && (a.selected.n != s.n)
	a.chrome.cursor = ""
	a.selected = s
	if switched {
		a.networkMessage(s.n.statusText())
	}
	if changed && s.n != nil && !isVirtual(s) {
		a.emit("buffer", map[string]any{"network": s.n.profile.Name, "buffer": s.name})
	}
	a.typingQuiet = true
	a.input.SetText(a.view(s).Draft)
	a.typingQuiet = false
	a.refreshWeeChatUnread(s)
	a.render()
	a.refreshTyping()
	a.ui.SetFocus(a.input)
	if changed && s.n != nil && !isVirtual(s) && !isWindow(s) {
		a.loadListed(s.n, s.name)
	}
}

// loadListed asks for the history of an Injected conversation that was listed
// without it, ahead of the client's background loading.
func (a *app) loadListed(n *network, name string) {
	if n.relay == nil || !core.IsInjectedBackend(n.profile.Backend) || n.historyPending[n.state.Roster.Fold(name)] {
		return
	}
	if _, ok := n.remote[name]; ok && len(n.state.Buffer(name).Entries) < 20 {
		a.requestHistory(n, name, false)
	}
}
func (a *app) recordInput(text string) {
	if a.selected.n == nil || text == "" {
		return
	}
	v := a.view(a.selected)
	if len(v.Inputs) == 0 || v.Inputs[len(v.Inputs)-1] != text {
		v.Inputs = append(v.Inputs, text)
		if len(v.Inputs) > 100 {
			v.Inputs = v.Inputs[1:]
		}
	}
	v.Index = -1
	v.Draft = ""
}
func (a *app) recall(up bool) {
	if a.selected.n == nil {
		return
	}
	v := a.view(a.selected)
	if len(v.Inputs) == 0 {
		return
	}
	if up {
		if v.Index < 0 {
			v.Scratch = a.input.GetText()
			v.Index = len(v.Inputs)
		}
		v.Index = max(0, v.Index-1)
	} else {
		if v.Index < 0 {
			return
		}
		v.Index++
		if v.Index >= len(v.Inputs) {
			v.Index = -1
			a.input.SetText(v.Scratch)
			return
		}
	}
	a.input.SetText(v.Inputs[v.Index])
}
func (a *app) nextUnread(mentions bool) {
	// The merged window comes first: what is unread in it has no row of its own.
	if !mentions && a.merged() && !isConsole(a.selected) && a.consoleUnread() > a.consoleNet.state.Buffer(consoleName).Unread {
		a.selectBuffer(a.consoleSelection())
		return
	}
	all := []selection{}
	for _, n := range a.networks {
		for _, b := range n.sidebarBuffers() {
			// A hidden Server buffer is never read, so it would be found forever.
			if n.skipWeeChatBuffer(b.Name) || a.hidden(n, b.Name) {
				continue
			}
			all = append(all, selection{n, b.Name})
		}
	}
	start := -1
	for i, s := range all {
		if s == a.selected {
			start = i
		}
	}
	for offset := 1; offset <= len(all); offset++ {
		s := all[(start+offset)%len(all)]
		b := s.n.state.Buffer(s.name)
		if b.Unread > 0 && (!mentions || b.Highlights > 0) {
			a.selectBuffer(s)
			a.reveal(s)
			return
		}
	}
	a.message("No unread buffers")
}
func (a *app) reveal(s selection) {
	root := a.tree.GetRoot()
	if root == nil {
		return
	}
	parents := map[*tview.TreeNode]*tview.TreeNode{}
	var selected *tview.TreeNode
	root.Walk(func(node, parent *tview.TreeNode) bool {
		parents[node] = parent
		if node.GetReference() == s {
			selected = node
		}
		return true
	})
	if selected == nil && s.name != "" {
		// Status windows have no child row; the network or server row owns them.
		root.Walk(func(node, parent *tview.TreeNode) bool {
			switch ref := node.GetReference().(type) {
			case *network:
				if ref == s.n && s.name == "Server" {
					selected = node
				}
			case bufferGroup:
				if ref.network == s.n && ref.statusBuffer() == s.name {
					selected = node
				}
			}
			return true
		})
	}
	if selected != nil {
		for parent := parents[selected]; parent != nil; parent = parents[parent] {
			parent.SetExpanded(true)
		}
		a.tree.SetCurrentNode(selected)
	}
}

// switcher (Ctrl+P) is a list to browse, not a search box: every buffer is
// visible at once, mentions first, then unread, then the rest in sidebar order.
// Up/Down and Enter are enough; digits 1-9 jump to the first rows, and typing
// letters is an optional shortcut that moves to the next matching name.
func (a *app) switcher() {
	if a.classic() {
		a.bufferPicker()
		return
	}
	type row struct {
		s               selection
		label, detail   string
		unread, mention int
		current         bool
	}
	var rows []row
	if a.consoleShown() {
		s := a.consoleSelection()
		rows = append(rows, row{s: s, label: consoleName, detail: "output from Irkki itself", unread: a.consoleUnread(), current: s == a.selected})
	}
	if a.mentionsWindowFor() {
		s := a.mentionsSelection()
		detail := "all your highlights"
		if c := a.unreadMentions(); c > 0 {
			detail = strconv.Itoa(c) + " unread mentions"
		}
		rows = append(rows, row{s: s, label: mentionsName, detail: detail, mention: a.unreadMentions(), current: s == a.selected})
	}
	for _, n := range a.networks {
		for _, b := range n.state.Buffers {
			if n.closed.Has(n.state.Roster, b.Name) || a.hidden(n, b.Name) {
				continue
			}
			s := selection{n, b.Name}
			detail := "channel"
			meta, _ := n.described(b.Name)
			switch {
			case b.Name == "Server" || meta.Local["type"] == "server":
				detail = "server messages"
			case !strings.HasPrefix(b.Name, "#") && !strings.HasPrefix(b.Name, "&") && meta.Local["type"] != "channel":
				detail = "private conversation"
			}
			if b.Unread > 0 && (s != a.selected || a.view(s).Hold) {
				detail = strconv.Itoa(b.Unread) + " unread"
				if b.Highlights > 0 {
					detail += " · " + strconv.Itoa(b.Highlights) + " mention"
					if b.Highlights != 1 {
						detail += "s"
					}
				}
			}
			rows = append(rows, row{s: s, label: a.place(s), detail: detail, unread: b.Unread, mention: b.Highlights, current: s == a.selected})
		}
	}
	if len(rows) == 0 {
		a.message("No buffers yet · Ctrl+N connects")
		return
	}
	rank := func(r row) int {
		switch {
		case r.mention > 0:
			return 0
		case r.unread > 0:
			return 1
		}
		return 2
	}
	sort.SliceStable(rows, func(i, j int) bool { return rank(rows[i]) < rank(rows[j]) })
	list := tview.NewList().ShowSecondaryText(true).SetWrapAround(true)
	for i, r := range rows {
		r := r
		text := tview.Escape(clean(r.label))
		if r.current {
			text += " (here)"
		}
		shortcut := rune(0)
		if i < 9 {
			shortcut = rune('1' + i)
		}
		list.AddItem(text, "  "+r.detail, shortcut, func() {
			a.dismiss()
			a.selectBuffer(r.s)
			a.reveal(r.s)
		})
	}
	title := "Switch buffer · ↑↓ Enter · Esc"
	typed := ""
	list.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		switch e.Key() {
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if typed != "" {
				typed = typed[:len(typed)-1]
			}
		case tcell.KeyRune:
			if e.Rune() >= '1' && e.Rune() <= '9' && typed == "" {
				return e // row shortcut
			}
			typed += string(e.Rune())
		default:
			return e
		}
		if typed == "" {
			list.SetTitle(" " + title + " ")
			return nil
		}
		want := strings.ToLower(typed)
		for off := 0; off < len(rows); off++ {
			i := (list.GetCurrentItem() + off) % len(rows)
			if off == 0 && len(typed) == 1 {
				continue // a new first letter moves on to the next match
			}
			if strings.Contains(strings.ToLower(rows[i].label), want) {
				list.SetCurrentItem(i)
				break
			}
		}
		list.SetTitle(" Jump to “" + tview.Escape(typed) + "” · Backspace clears ")
		return nil
	})
	a.listModal(title, list, len(rows)*2)
	list.SetTitle(" " + title + " ")
}
func (a *app) markRead(n *network, b *core.Buffer) {
	if len(b.Entries) == 0 {
		return
	}
	at := b.Entries[len(b.Entries)-1].At
	v := a.view(selection{n, b.Name})
	v.LocallyRead = true
	if at.After(b.ReadAt) || b.Unread > 0 {
		b.MarkRead(at)
		a.saveRead(n, b)
	}
	a.syncRead(n, b)
}

// Synchronize the already-read boundary, never the newest unseen entry.
func (a *app) syncRead(n *network, b *core.Buffer) {
	if core.IsWeeChatBackend(n.profile.Backend) && n.profile.WeeChat.LocalReads {
		return
	}
	if n.closed.Has(n.state.Roster, b.Name) {
		return
	}
	v := a.view(selection{n, b.Name})
	if n.status != "connected" {
		return
	}
	if n.profile.Backend == "irkki" {
		if a.selected == (selection{n, b.Name}) && !v.Hold && b.Unread == 0 {
			a.syncRemoteRead(n, b)
		}
		return
	}
	at, gen := b.ReadAt, n.generation
	var send func() error
	if n.irc != nil && canSyncIRCRead(n, b.Name) && n.irc.ReadCommand() != "" {
		client, target := n.irc, b.Name
		send = func() error { return client.ReadMarker(target, at) }
	} else if n.relay != nil && (b.Unread == 0 || relay.ReadsPosition(n.relay)) {
		// WeeChat can only clear a whole buffer, so a partial read waits until
		// the buffer is opened.
		if id, ok := n.remote[b.Name]; ok {
			client := n.relay
			last := ""
			if len(b.Entries) > 0 {
				last = b.Entries[len(b.Entries)-1].ID
			}
			send = func() error { return relay.ReadThrough(client, id, at, last) }
		}
	}
	if send == nil || !v.Read.BeginBufferRead(gen, b, core.IsWeeChatBackend(n.profile.Backend), time.Now()) {
		return
	}
	go func() {
		err := send()
		a.post(func() {
			if gen != n.generation {
				return
			}
			if core.IsWeeChatBackend(n.profile.Backend) && !v.Read.InFlight() {
				return
			}
			a.readSyncResult(n, b, gen, at, err)
		})
	}()
}

func (a *app) readSyncResult(n *network, b *core.Buffer, generation int, at time.Time, err error) {
	if generation != n.generation || n.closed.Has(n.state.Roster, b.Name) {
		return
	}
	v := a.view(selection{n, b.Name})
	v.Read.Done(at, time.Now(), err)
	if err != nil {
		a.message("Read marker was not synchronized: " + err.Error())
		return
	}
	// Reads made during the request still need sending after this acknowledgment.
	a.syncRead(n, b)
}

func (a *app) saveRead(n *network, b *core.Buffer) {
	if n.profile.ReadMarkers == nil {
		n.profile.ReadMarkers = map[string]time.Time{}
	}
	n.profile.ReadMarkers[n.state.Roster.Fold(b.Name)] = b.ReadAt
	a.saveSettings()
}
func (a *app) saveSettings() {
	if !a.persist {
		return
	}
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveTimer = time.AfterFunc(time.Second, func() {
		a.post(func() {
			a.saveSettingsNow()
		})
	})
}

// arrange reorders buffers to follow names (which must be a permutation of them).
func arrange(buffers []*core.Buffer, names []string) []*core.Buffer {
	byName := map[string]*core.Buffer{}
	for _, b := range buffers {
		byName[b.Name] = b
	}
	out := make([]*core.Buffer, 0, len(buffers))
	for _, name := range names {
		out = append(out, byName[name])
	}
	return out
}
func bufferNames(buffers []*core.Buffer) []string {
	names := make([]string, len(buffers))
	for i, b := range buffers {
		names[i] = b.Name
	}
	return names
}
func (a *app) orderBuffers(n *network) {
	names := core.ApplyOrder(bufferNames(n.state.Buffers), n.profile.BufferOrder, n.state.Roster.Fold)
	n.state.Buffers = arrange(n.state.Buffers, names)
}
func (a *app) closeBuffer() {
	a.noteLeaving("/close") // a key or menu closes without typed text
	if isWindow(a.selected) {
		a.dropWindow(a.selected.name)
		return
	}
	if isScripts(a.selected) {
		a.closeScripts()
		return
	}
	if isHelp(a.selected) {
		a.closeHelp()
		return
	}
	if isConsole(a.selected) {
		a.message("Hide the Irkki window under /settings · Layout")
		return
	}
	if isMentions(a.selected) {
		a.message("Mentions is a read-only virtual buffer")
		return
	}
	if a.job != nil && a.selected.n == a.job.n && a.selected.name == a.job.target {
		a.cancelShare()
	}
	if a.selected.n == nil {
		return
	}
	n := a.selected.n
	name := a.selected.name
	if name == "Server" {
		a.closeNetwork(n)
		return
	}
	if n.profile.Backend == "irkki" {
		// A remote disconnected on purpose has no row to close it from, so
		// closing one of its chats takes it off the list.
		if a.flat(n) && n.letGo() {
			a.closeNetwork(n)
			return
		}
		a.closeOnHost(n, name)
		return
	}
	a.closeConversation(n, name, false, func(err error) {
		if err != nil {
			a.message(err.Error())
		}
	})
}

// closeOnHost asks the relay host to close a buffer. The host's next window
// drops it here and on every other guest.
func (a *app) closeOnHost(n *network, name string) {
	if n.isRelayStatus(name) {
		a.message("The host's networks can't be closed from here")
		return
	}
	client, id := n.relay, n.remote[name]
	if client == nil || id <= 0 {
		message := "Not connected to the host · nothing closed"
		if a.flat(n) {
			message += " · /remote disconnect " + n.profile.Name + ", then /close, removes it from the list"
		}
		a.message(message)
		return
	}
	if checker, ok := client.(interface{ Supports(string) bool }); ok && !checker.Supports("close") {
		a.message("This relay can't close buffers · update the host, or allow commands or private chats on it")
		return
	}
	generation := n.generation
	go func() {
		err := client.Input(id, "/close")
		a.post(func() {
			if generation == n.generation && err != nil {
				a.message(err.Error())
			}
		})
	}()
}

// closeConversation leaves and closes a channel or private chat, as /close
// does. It moves the selection only when the closed buffer is the one on
// screen, and for a guest's request it leaves focus, dialogs and panels alone.
// done runs on the UI loop once the buffer is closed or could not be.
func (a *app) closeConversation(n *network, name string, guest bool, done func(error)) {
	if a.job != nil && a.job.n == n && a.job.target == name {
		a.cancelShare()
	}
	here := selection{n, name}
	if core.IsWeeChatBackend(n.profile.Backend) {
		// Keep the remote binding and transcript for /join and /query.
		n.closed = n.closed.Close(n.state.Roster, name)
		n.profile.ClosedBuffers = n.closed
		a.saveSettings()
		next := "Server"
		if b, ok := n.metadata[name]; ok && b.Local["server"] != "" {
			for candidate, meta := range n.metadata {
				if meta.Local["type"] == "server" && meta.Local["server"] == b.Local["server"] && candidate != name {
					next = candidate
					break
				}
			}
		}
		if next == "Server" && name != "core.weechat" && n.remote["core.weechat"] > 0 {
			next = "core.weechat"
		}
		switch {
		case a.selected != here:
		case guest:
			a.view(here).Draft = a.input.GetText()
			a.selected = selection{n, next}
			a.input.SetText(a.view(a.selected).Draft)
		default:
			a.selectBuffer(selection{n, next})
		}
		if a.splitSelection == here {
			a.splitSelection.name = next
		}
		a.render()
		done(nil)
		return
	}
	// Injected says when a channel has been left, which can be before the
	// close request returns. The mark must not be set again after that.
	leaving := n.relay != nil && core.IsInjectedBackend(n.profile.Backend) && n.metadata[name].Local["type"] == "channel"
	remove := func() {
		if _, open := n.remote[name]; open || !leaving {
			n.closed = n.closed.Close(n.state.Roster, name)
			n.profile.ClosedBuffers = n.closed
		}
		channels := []string{}
		for _, channel := range n.profile.Channels {
			if !n.state.Roster.Same(channel, name) {
				channels = append(channels, channel)
			}
		}
		n.profile.Channels = channels
		a.saveSettings()
		for i, b := range n.state.Buffers {
			if n.state.Roster.Same(b.Name, name) {
				n.state.Buffers = append(n.state.Buffers[:i], n.state.Buffers[i+1:]...)
				break
			}
		}
		if a.splitSelection.n == n && n.state.Roster.Same(a.splitSelection.name, name) {
			a.splitSelection.name = "Server"
		}
		if a.selected.n == n && n.state.Roster.Same(a.selected.name, name) {
			a.view(a.selected).Draft = a.input.GetText()
			a.selected = selection{n, "Server"}
			a.input.SetText(a.view(a.selected).Draft)
		}
		// A half-written message outlives the buffer, in case it is reopened.
		if key := n.state.Roster.Fold(name); n.views[key] != nil && n.views[key].Draft == "" {
			delete(n.views, key)
		}
		a.render()
		done(nil)
	}
	if n.relay != nil {
		client := n.relay
		id := n.remote[name]
		generation := n.generation
		go func() {
			err := client.Input(id, "/buffer close")
			a.post(func() {
				switch {
				case generation != n.generation:
					done(webbridge.ErrTarget)
				case err != nil:
					done(err)
				default:
					remove()
				}
			})
		}()
		return
	}
	if n.irc != nil && strings.HasPrefix(name, "#") {
		client := n.irc
		generation := n.generation
		go func() {
			err := client.Part(name, "")
			a.post(func() {
				switch {
				case generation != n.generation:
					done(webbridge.ErrTarget)
				case err != nil:
					done(err)
				default:
					remove()
				}
			})
		}()
		return
	}
	remove()
}
func (a *app) closeNetwork(n *network) {
	if a.job != nil && a.job.n == n {
		a.cancelShare()
	}
	a.saveSettingsNow()
	a.dismissed[n.profile.ID] = true
	a.removeChildren(n)
	n.generation++
	if n.cancel != nil {
		n.cancel()
	}
	if n.irc != nil {
		n.irc.Close()
	}
	if n.relay != nil {
		n.relay.Close()
	}
	n.secret = ""
	for i, item := range a.networks {
		if item == n {
			a.networks = append(a.networks[:i], a.networks[i+1:]...)
			break
		}
	}
	if a.splitSelection.n == n {
		a.splitSelection, a.splitActive = selection{}, false
		a.relayout()
	}
	a.selected = selection{}
	a.input.SetText("")
	a.chat.SetText("")
	a.nicks.SetText("")
	if len(a.networks) > 0 {
		a.selectBuffer(selection{a.networks[0], "Server"})
	}
	a.render()
}
func (a *app) workflowCommand(text string) bool {
	if a.jumpCommand(text) {
		return true
	}
	switch text {
	case "/next":
		a.nextUnread(false)
		return true
	case "/mentions":
		a.nextUnread(true)
		return true
	case "/close":
		a.closeBuffer()
		return true
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	n := a.selected.n
	if text == "/netstatus" {
		a.networkStatus()
		return true
	}
	if text == "/reconnect" {
		if n == nil || isVirtual(a.selected) {
			return true
		}
		a.reconnect(n)
		return true
	}
	if text == "/history" {
		a.older()
		return true
	}
	if fields[0] == "/move" && n != nil {
		if len(fields) != 2 {
			a.message("/move position (1-based)")
			return true
		}
		pos, err := strconv.Atoi(fields[1])
		if err != nil || pos < 1 || pos > len(n.state.Buffers) {
			a.message("Invalid buffer position")
			return true
		}
		b := n.state.Buffer(a.selected.name)
		names := core.MoveTo(bufferNames(n.state.Buffers), b.Name, pos, 0, n.state.Roster.Same)
		n.state.Buffers = arrange(n.state.Buffers, names)
		n.profile.BufferOrder = names
		a.saveSettings()
		a.render()
		return true
	}
	if (fields[0] == "/msg" || fields[0] == "/me") && n != nil {
		target, body, action := a.selected.name, "", fields[0] == "/me"
		if action {
			body = strings.TrimSpace(strings.TrimPrefix(text, "/me"))
		} else {
			parts := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(text, "/msg")), " ", 2)
			if len(parts) != 2 {
				a.message("/msg nick message")
				return true
			}
			target, body = parts[0], parts[1]
		}
		if body == "" || target == "Server" {
			a.message("Select a chat and enter text")
			return true
		}
		if n.relay != nil {
			return false
		}
		if n.irc == nil {
			a.message("Not connected")
			return true
		}
		a.reopenClosedBuffer(n, target)
		n.state.Buffer(target)
		a.selectBuffer(selection{n, target})
		a.requestHistory(n, target, false)
		a.sendIRCChat(n, target, body, action, false)
		return true
	}
	return false
}

func (a *app) saveSettingsNow() {
	if !a.persist {
		return
	}
	for i, p := range a.profiles {
		for _, n := range a.networks {
			if n.profile.ID == p.ID {
				a.profiles[i].Channels = append([]string(nil), n.profile.Channels...)
			}
		}
	}
	if repo, err := core.DefaultRepository(); err == nil {
		a.savePlaybackMarks(repo)
	}
	// Profiles first, so an unsaved profile exists before its settings update.
	if err := a.commitProfiles(); err != nil {
		a.message(err.Error())
		return
	}
	repo, err := core.DefaultRepository()
	if err != nil {
		a.message(err.Error())
		return
	}
	// Layout and read state use the shared settings update (last writer, read
	// markers only advance) so a desktop frontend editing the same profile never
	// turns them into merge conflicts.
	for i, p := range a.profiles {
		for _, n := range a.networks {
			if n.profile.ID != p.ID {
				continue
			}
			failure := repo.SaveBufferSettings(p.ID, "", n.profile.BufferSettingsFor(""))
			for _, child := range a.networks {
				if child.profile.ParentID == p.ID {
					if err := repo.SaveBufferSettings(p.ID, child.profile.NetworkID, child.profile.BufferSettingsFor("")); err != nil {
						failure = err
					}
				}
			}
			if failure != nil {
				a.message(failure.Error())
				continue
			}
			// Pick up newer read positions saved by another frontend, in place:
			// n.closed aliases n.profile.ClosedBuffers and must keep doing so.
			if saved, ok := repo.LoadBufferSettings(p.ID, ""); ok {
				if n.profile.ReadMarkers == nil {
					n.profile.ReadMarkers = map[string]time.Time{}
				}
				for key, at := range saved.Read {
					if at.After(n.profile.ReadMarkers[key]) {
						n.profile.ReadMarkers[key] = at
					}
				}
			}
			a.adoptSavedSettings(repo, i)
		}
	}
}

// adoptSavedSettings copies the just-saved layout fields from disk into both
// the working profile and the merge base, so commitProfiles sees no difference.
func (a *app) adoptSavedSettings(repo core.Repository, i int) {
	disk, err := repo.Load()
	if err != nil {
		return
	}
	for _, d := range disk {
		if d.ID != a.profiles[i].ID {
			continue
		}
		for _, target := range []*core.Profile{&a.profiles[i], baseProfile(a.profileBase, d.ID)} {
			if target == nil {
				continue
			}
			clone := core.CloneProfiles([]core.Profile{d})[0]
			target.BufferOrder, target.ClosedBuffers, target.HiddenBuffers = clone.BufferOrder, clone.ClosedBuffers, clone.HiddenBuffers
			target.MutedBuffers, target.QuietBuffers = clone.MutedBuffers, clone.QuietBuffers
			target.ReadMarkers, target.NetworkSettings = clone.ReadMarkers, clone.NetworkSettings
		}
	}
}
func baseProfile(base []core.Profile, id string) *core.Profile {
	for i := range base {
		if base[i].ID == id {
			return &base[i]
		}
	}
	return nil
}

func (a *app) reconnect(n *network) {
	if n.profile.Backend == "irkki" {
		a.remoteCommand([]string{"connect", n.profile.Name})
		return
	}
	if n.secret != "" || (n.profile.SASLUser == "" && n.profile.Backend != "weechat" && !core.IsInjectedBackend(n.profile.Backend)) {
		a.connect(n.profile, n.secret, "")
		return
	}
	prompt := func() {
		form := tview.NewForm()
		secret := ""
		form.AddPasswordField("Password", "", 32, '*', func(text string) { secret = text })
		form.AddButton("Reconnect", func() {
			if secret == "" {
				return
			}
			a.dismiss()
			a.connect(n.profile, secret, "")
		}).AddButton("Cancel", a.dismiss)
		a.modal("Reconnect "+clean(n.profile.Name), form)
	}
	if n.profile.Password != "" && !n.profile.RememberPassword {
		a.connect(n.profile, n.profile.Password, "")
		return
	}
	if !n.profile.RememberPassword {
		prompt()
		return
	}
	profile, gen := n.profile, n.generation
	go func() {
		secret, err := a.keychain.Get(core.CredentialKey(profile, false))
		a.post(func() {
			if n.generation != gen {
				return
			}
			if lockedErr(err) {
				a.unlockVault(func(ok bool) {
					if ok {
						a.reconnect(n)
					} else {
						prompt()
					}
				})
			} else if err != nil {
				a.message("Unlock " + a.storeName() + " or enter your password")
				prompt()
			} else {
				a.connect(profile, secret, "")
			}
		})
	}()
}

// Server activity is local UI state. Unbound bouncer sessions are control
// connections; read markers belong to their separately bound chat sessions.
func canSyncIRCRead(n *network, target string) bool {
	if n.state.Roster.Same(target, "Server") {
		return false
	}
	if n.profile.NetworkID != "" {
		return true
	}
	if n.profile.Bouncer != "" {
		return false
	}
	if n.irc != nil && !strings.Contains(n.profile.SASLUser, "/") && (n.irc.HasCapability("soju.im/bouncer-networks") || n.irc.HasCapability("draft/bouncer-networks")) {
		return false
	}
	return true
}

func (a *app) commitProfiles() error {
	if !a.persist {
		return nil
	}
	repo, err := core.DefaultRepository()
	if err != nil {
		return err
	}
	merged, err := repo.Merge(a.profileBase, a.profiles)
	if err != nil {
		return err
	}
	a.profiles = merged
	a.profileBase = core.CloneProfiles(merged)
	return nil
}

func (a *app) reopenClosedBuffer(n *network, target string) {
	if n.closed.Reopen(n.state.Roster, target) {
		n.profile.ClosedBuffers = n.closed
		a.saveSettings()
	}
}

// reopenRelayChannels undoes a close before a relay join. A relay's buffers go
// by their own names, so they are matched on the channel and on the server of
// from, the buffer the join is typed in.
func (a *app) reopenRelayChannels(n *network, from, channels string) {
	server := n.metadata[from].Local["server"]
	for _, channel := range strings.Split(channels, ",") {
		for name, b := range n.metadata {
			if b.Local["server"] == server && (n.profile.Backend != "irkki" || serverOf(b) == serverOf(n.metadata[from])) && n.state.Roster.Same(b.Local["channel"], channel) {
				a.reopenClosedBuffer(n, name)
			}
		}
	}
}

// Sending returns the current conversation to live chat after success. A late
// acknowledgment cannot move another conversation or revive a closed buffer.
func (a *app) sentTo(destination selection, generation int) {
	if destination.n == nil || destination.n.generation != generation || a.selected != destination || !a.selectionExists(destination) {
		return
	}
	a.clearChatSelection()
	a.chrome.cursor = ""
	v := a.view(destination)
	v.Hold = false
	v.Row, v.Column = 0, 0
	a.chat.ScrollToEnd()
	a.render()
}
