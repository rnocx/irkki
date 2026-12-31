package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
)

// With merge_irkki on, the Irkki window also shows the host window of every
// remote, and Ctrl+T moves the input between this computer and those hosts.

// merged reports whether the windows are shown as one. A hidden Irkki window
// leaves the remotes' own rows in place.
func (a *app) merged() bool { return a.visual.MergeIrkki && a.consoleShown() }

// hostWindowName is the buffer holding a remote's host window, or "".
func (n *network) hostWindowName() string {
	if n.profile.Backend == "irkki" && n.state != nil {
		for _, b := range n.state.Buffers {
			if n.isHostWindow(b.Name) {
				return b.Name
			}
		}
	}
	return ""
}

// hides reports whether a buffer has no row because the Irkki window shows it.
func (n *network) hides(name string) bool { return n.hideHost && n.isHostWindow(name) }

// syncMerged hides or restores the remotes' rows and moves off a hidden one. It
// reports whether it selected the Irkki window, which renders.
func (a *app) syncMerged() bool {
	merged := a.merged()
	if !merged {
		a.dropTarget()
	}
	for _, n := range a.networks {
		n.hideHost = merged && n.profile.Backend == "irkki"
	}
	if s := a.splitSelection; s.n != nil && a.hidden(s.n, s.name) {
		a.splitSelection, a.splitActive = selection{}, false
		a.relayout()
	}
	if s := a.selected; s.n != nil && a.hidden(s.n, s.name) {
		// Selecting takes the focus, which a dialog may be holding.
		focus := a.ui.GetFocus()
		a.selectBuffer(a.consoleSelection())
		if focus != nil {
			a.ui.SetFocus(focus)
		}
		return true
	}
	return false
}

// consoleTranscript is what the window shows. The remotes' lines are merged in
// here and never copied into this computer's own window, so a relay guest of
// this computer doesn't get them.
func (a *app) consoleTranscript() *core.Buffer {
	own := a.consoleNet.state.Buffer(consoleName)
	if !a.merged() {
		return own
	}
	type source struct {
		tag     string
		entries []core.Entry
	}
	sources := []source{{"", own.Entries}}
	width := 0
	for _, n := range a.networks {
		if name := n.hostWindowName(); name != "" {
			tag := clean(n.profile.Name)
			width = max(width, cellWidth(tag))
			sources = append(sources, source{tag, n.state.Buffer(name).Entries})
		}
	}
	if len(sources) == 1 {
		return own
	}
	view := &core.Buffer{Name: consoleName}
	for {
		// The earliest head goes next. Each source keeps its own order, so a
		// host with a wrong clock can't scramble its lines.
		next := -1
		for i, s := range sources {
			if len(s.entries) > 0 && (next < 0 || s.entries[0].At.Before(sources[next].entries[0].At)) {
				next = i
			}
		}
		if next < 0 {
			return view
		}
		e := sources[next].entries[0]
		sources[next].entries = sources[next].entries[1:]
		tag := sources[next].tag
		if tag != "" {
			e.ID, e.RelayCursor = fmt.Sprintf("%s:%s", tag, e.ID), 0
		}
		e.Text = tag + strings.Repeat(" ", width-cellWidth(tag)+2) + e.Text
		view.Entries = append(view.Entries, e)
	}
}

// markConsoleRead marks the window read, with what is merged into it.
func (a *app) markConsoleRead() {
	a.consoleNet.state.Buffer(consoleName).MarkRead(time.Now())
	if !a.merged() {
		return
	}
	for _, n := range a.networks {
		if name := n.hostWindowName(); name != "" {
			// Up to the newest line, by the host's clock.
			if b := n.state.Buffer(name); len(b.Entries) > 0 {
				b.MarkRead(b.Entries[len(b.Entries)-1].At)
			}
		}
	}
}

// inputTarget is the remote the window types to, or nil for this computer. A
// remote stops being the target once the window is left or the link drops.
func (a *app) inputTarget() *network {
	n := a.consoleTarget
	if n == nil {
		return nil
	}
	if a.merged() && isConsole(a.selected) && slices.Contains(a.networks, n) &&
		n.status == "connected" && n.generation == a.targetGeneration && n.hostWindowName() != "" {
		return n
	}
	a.dropTarget()
	return nil
}

// dropTarget returns the input to this computer. A line typed for the remote
// must not run here by surprise, so the next Enter in the window is held.
func (a *app) dropTarget() {
	if a.consoleTarget == nil {
		return
	}
	a.consoleTarget = nil
	// The line is in the composer, or in the window's draft once left.
	line := a.input.GetText()
	if !isConsole(a.selected) {
		line = a.view(a.consoleSelection()).Draft
	}
	a.targetHeld = a.targetHeld || strings.TrimSpace(line) != ""
}

// switchTarget moves the input to the next host, and after the last one back to
// this computer.
func (a *app) switchTarget() {
	current := a.inputTarget()
	targets := []*network{nil}
	for _, n := range a.networks {
		if n.status == "connected" && n.hostWindowName() != "" {
			targets = append(targets, n)
		}
	}
	if len(targets) == 1 {
		a.message("No remote has an Irkki window to type to")
		return
	}
	next := targets[(slices.Index(targets, current)+1)%len(targets)]
	a.consoleTarget, a.targetHeld = next, false
	a.homeUses++
	if next == nil {
		a.message("Typing to this computer")
	} else {
		a.targetGeneration = next.generation
		a.message("Typing to " + next.profile.Name + " · Ctrl+T for the next")
	}
	a.render()
}

// mergedInput takes a line entered in the merged window. It reports whether the
// line was dealt with, or else it runs on this computer.
func (a *app) mergedInput(text string) bool {
	if !isConsole(a.selected) {
		return false
	}
	// Enter has already emptied the composer, so whether there was a target is
	// noted before the check that may drop it.
	typed := a.consoleTarget != nil
	n := a.inputTarget()
	if a.targetHeld || typed && n == nil {
		a.targetHeld, a.heldByMove = false, false
		a.message("This line is in the Irkki window now · press Enter again to run it on this computer")
		a.input.SetText(text)
		return true
	}
	if n == nil {
		return false
	}
	return a.hostLine(n, n.hostWindowName(), text, true)
}

// targetLabel is the input prompt in the merged window.
func (a *app) targetLabel() string {
	if n := a.inputTarget(); n != nil {
		return "[::r]" + tview.Escape(" @"+clean(n.profile.Name)+" ❯ ") + "[::-] "
	}
	return "me ❯ "
}

// hostLines adds lines to a host's window. They stay on this computer, below
// the host's own.
func (a *app) hostLines(n *network, name string, lines ...string) {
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

// hostLine runs one line meant for a host. add writes to that host's window,
// which the merged window shows too. strict refuses everything the host can't
// be asked, where the separate window lets this computer's own commands through.
func (a *app) hostLine(n *network, name, text string, strict bool) bool {
	keep := func(message string) bool {
		a.message(message)
		a.input.SetText(text)
		return true
	}
	usage := "Here: /relay " + strings.Join(relayapi.HostReports, "|") + ", /networks, /connect, /disconnect and /reconnect NETWORK, /join NETWORK #channel, /server"
	if strict {
		usage = "Typing to " + n.profile.Name + " · /relay " + strings.Join(relayapi.HostReports, "|") + ", /networks, /connect, /disconnect, /reconnect, /join, /server · Ctrl+T switches"
	}
	refuse := func() bool {
		if strict {
			return keep(usage)
		}
		return keep("Run that on the host · " + usage)
	}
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
	case "/relay":
		report := "status"
		if len(words) > 1 {
			report = strings.ToLower(words[1])
		}
		verb, ok = report, len(words) <= 2 && slices.Contains(relayapi.HostReports, report)
	case "/server":
		// Always the host's servers here, never this computer's.
		a.serverOnHost(n, words[1:], func(lines ...string) { a.hostLines(n, name, lines...) })
		return true
	case "/networks", "/connect", "/disconnect", "/reconnect", "/join":
		// These mean the host's networks here, never this computer's.
		verb, target, ok = hostRequest(append([]string{command[1:]}, words[1:]...))
	case "/remote":
		if strict {
			return keep(usage)
		}
		return false
	case "/web":
		return refuse()
	default:
		if strict {
			return keep(usage)
		}
		return false
	}
	if !ok {
		return refuse()
	}
	add := func(lines ...string) { a.hostLines(n, name, lines...) }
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
