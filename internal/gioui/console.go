//go:build cgo && !ci

package gioui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/session"
)

// The desktop's own Irkki window keeps what /remote says. It belongs to no
// network, so nothing typed there can be sent anywhere.

const (
	consoleView  = "irkki" // the selection name of the Irkki window
	consoleLimit = 1000    // lines kept
)

type console struct {
	buf   core.Buffer
	view  bufView
	noted map[string]string // what was last written about each relay
	// mirrored counts the lines of each remote's Server buffer dealt with.
	mirrored map[string]int
	// outage holds what has been shown about each remote's link since it was
	// last up.
	outage map[string]map[string]bool

	merged    []remote.Line // the last merge with the hosts' windows
	mergedKey string
}

const consoleChat = "Nothing is sent from this window · type a /command or pick a channel"

func (a *App) onConsole() bool { return a.sel.net == nil && a.sel.name == consoleView }

// consoleAdd appends lines and marks them unread until the window is looked at.
// It does nothing while the window is hidden.
func (a *App) consoleAdd(lines ...string) {
	if a.hideRows.irkki {
		return
	}
	b := &a.console.buf
	for _, line := range lines {
		b.Add(core.Entry{Text: scripthost.Clean(line), At: time.Now(), Unread: true, Live: true})
	}
	if drop := len(b.Entries) - consoleLimit; drop > 0 {
		b.Entries = slices.Delete(b.Entries, 0, drop)
		b.Lines = slices.Delete(b.Lines, 0, min(drop, len(b.Lines)))
	}
	a.markConsoleRead()
}

func (a *App) markConsoleRead() {
	if !a.onConsole() || !a.mgr.Focused {
		return
	}
	b := &a.console.buf
	b.SetCounts(0, 0)
	for i := range b.Entries {
		b.Entries[i].Unread = false
	}
	for _, n := range a.mergedHosts() {
		if b := n.State.Buffer(session.HostWindow); b.Unread > 0 || b.Highlights > 0 {
			n.MarkRead(session.HostWindow)
		}
	}
}

// report answers a command where it was typed and keeps the answer in the Irkki
// window.
func (a *App) report(text string) {
	if !a.onConsole() {
		a.consoleAdd(text)
		if a.windowTakes() {
			a.notice = nil
			return
		}
	}
	a.localNotice(text)
}

// answerAt writes an answer that arrives later: into the Irkki window, and
// into the buffer it was asked from, which may no longer be on screen.
func (a *App) answerAt(asked selection, lines []string) {
	if len(lines) == 0 {
		return
	}
	shown := !a.hideRows.irkki
	if shown {
		a.consoleAdd(lines...)
	}
	note := strings.Join(lines, " · ")
	if shown && len(lines) > 1 {
		note = lines[0] + " · in the Irkki window"
	}
	switch {
	// The window has it already.
	case shown && a.flatHome(asked.net, asked.name):
	case asked.net != nil && asked.net.Listed() && (asked.name == "Server" || asked.net.HasBuffer(asked.name)):
		asked.net.Notice(asked.name, note)
	case asked.name == consoleView && asked.net == nil:
		if !shown {
			a.hideRows.irkki = false
			a.consoleAdd(lines...)
			a.hideRows.irkki = true
		}
	case !(shown && (a.onConsole() || a.windowTakes())):
		a.localNotice(note)
	}
}

// noteRemotes records when a relay connects, drops or gives up.
func (a *App) noteRemotes() {
	a.mirrorRemotes()
	for _, n := range a.networks() {
		if !n.Guest() || n.Parent != nil {
			continue
		}
		last := a.console.noted[n.ID]
		line := ""
		switch {
		case n.connected():
			line = "connected"
		case strings.HasPrefix(n.Status, "Offline") || strings.HasPrefix(n.Status, "Authentication"):
			line = n.Status
		case last == "connected":
			line = "disconnected"
		}
		if line == "" || line == last {
			continue
		}
		if a.console.noted == nil {
			a.console.noted = map[string]string{}
		}
		a.console.noted[n.ID] = line
		// A remote listed beside this computer's says so in its mirrored lines.
		if line != "connected" && line != "disconnected" || !a.flat(n) {
			a.consoleAdd("[" + n.Label() + "] " + line)
		}
	}
}

// consoleRefuses reports whether a line would send or change something from
// the Irkki window, which has no network to do it on.
func consoleRefuses(text string) bool {
	if !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") {
		return true
	}
	words := strings.Fields(text)
	if len(words) > 1 && strings.EqualFold(words[0], "/irkki") {
		words = words[1:]
	}
	name := "/" + strings.ToLower(strings.TrimPrefix(words[0], "/"))
	// With a name it says which server, which this window can't.
	if name == "/disconnect" {
		return len(words) == 1
	}
	return slices.Contains([]string{"/me", "/part", "/topic", "/move", "/history", "/paste", "/upload", "/share", "/reconnect", "/query", "/msg"}, name)
}

// sensitiveLine reports whether a command may carry a password, typed by
// mistake or not, so that it is kept out of the input history. A /remote or
// /vault line is kept only in a form known to hold none.
func sensitiveLine(text string) bool {
	text = strings.TrimSpace(text)
	words := strings.Fields(text)
	if len(words) > 1 && strings.EqualFold(words[0], "/irkki") {
		words = words[1:]
	}
	if len(words) < 2 || !strings.HasPrefix(text, "/") {
		return false
	}
	verb := strings.ToLower(words[1])
	switch strings.ToLower(strings.TrimPrefix(words[0], "/")) {
	case "server":
		request, problem := remote.ParseServer(words[1:])
		return problem != "" || request.Verb != "list" && request.Verb != "remove" && !remote.CertVerb(request.Verb)
	case "relay", "web":
		// The desktop has neither, but a terminal user may type them.
		return len(words) > 2 || verb == "password"
	case "vault":
		return len(words) > 2 || verb != "lock" && verb != "unlock" && verb != "passwd"
	case "remote":
		switch {
		case verb == "list" && len(words) == 2:
		case slices.Contains([]string{"status", "connect", "reconnect", "disconnect", "remove"}, verb) && len(words) <= 3:
		case verb == "autoconnect" && len(words) == 4 && (words[3] == "on" || words[3] == "off"):
		case verb == "run" && len(words) > 3 && strings.EqualFold(words[3], "server"):
			request, problem := remote.ParseServer(words[4:])
			return problem != "" || request.Verb != "list" && request.Verb != "remove" && !remote.CertVerb(request.Verb)
		case verb == "run" && len(words) > 3:
			request, _, ok := remote.HostRequest(words[3:])
			// A join or a change names a network and nothing else.
			return !ok || request == ""
		default:
			return true
		}
		return false
	}
	return false
}

// historyView is where the current selection keeps its input history, or nil.
func (a *App) historyView() *bufView {
	if a.onConsole() {
		// A host's lines have their own history, so that Up never offers one
		// meant for another computer.
		if n := a.target(); n != nil {
			return n.view(session.HostWindow)
		}
		return &a.console.view
	}
	if n, _ := a.currentBuffer(); n != nil {
		return n.view(a.sel.name)
	}
	return nil
}

// remember adds a line to the input history of where it was typed.
func (a *App) remember(text string) {
	v := a.historyView()
	if v == nil {
		return
	}
	if !sensitiveLine(text) && (len(v.history) == 0 || v.history[len(v.history)-1] != text) {
		v.history = append(v.history, text)
	}
	v.histIdx, v.histScratch, v.draft = -1, "", ""
}

func (a *App) layoutConsole(gtx layout.Context) layout.Dimensions {
	lines := a.consoleLines()
	const cols = 1 // there are no nicks, so only a gap after the time
	list := &a.console.view.list
	list.Axis, list.ScrollToEnd = layout.Vertical, true
	a.markConsoleRead()
	a.console.view.pageHeight = gtx.Constraints.Max.Y
	return inset(18, 6, 12, 6, func(gtx layout.Context) layout.Dimensions {
		if len(lines) == 0 {
			return layout.Center.Layout(gtx, a.sans(14, a.col.Muted, "Output from /remote and /server is kept here until you quit.").Layout)
		}
		return material.List(a.th, list).Layout(gtx, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
			return a.layoutLine(gtx, lines[i].Entry, lines[i].Tag, cols, nil)
		})
	})(gtx)
}
