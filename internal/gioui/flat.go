//go:build cgo && !ci

package gioui

import (
	"regexp"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/session"
)

// While the Irkki window is shown, a relay host's networks are listed beside
// this computer's own, by their own names. The remote's row and its Server
// buffer are left out, and what they reported shows in the Irkki window. With
// the window hidden the row comes back, so nothing is lost.

// flat reports a remote whose rows stand beside this computer's own.
func (a *App) flat(n *network) bool {
	return n != nil && n.Guest() && n.Parent == nil && !a.hideRows.irkki
}

// flatHome reports a buffer whose place the Irkki window has taken.
func (a *App) flatHome(n *network, name string) bool { return name == "Server" && a.flat(n) }

// hiddenRow reports a buffer with no row of its own.
func (a *App) hiddenRow(n *network, name string) bool {
	return a.merged() && n.IsHostWindow(name) || a.flatHome(n, name)
}

// resolveView is the view that is shown when n's buffer name is asked for.
func (a *App) resolveView(n *network, name string) (*network, string) {
	if a.flatHome(n, name) {
		return nil, consoleView
	}
	return n, name
}

// homeView holds what is typed or recalled in a network's Server buffer.
func (a *App) homeView(n *network) *bufView {
	if a.flat(n) {
		return &a.console.view
	}
	return n.view("Server")
}

// closedTo moves off a closed buffer to n's Server. Where that is the Irkki
// window, a line waiting there is held, as the user asked for another place.
func (a *App) closedTo(n *network) {
	if a.flatHome(n, "Server") {
		a.leaveView(n, "Server", true)
		return
	}
	a.selectBuffer(n, "Server")
}

// windowTakes reports that a notice with no buffer of its own would land in a
// remote's Server buffer, which has no row.
func (a *App) windowTakes() bool {
	if n, _ := a.currentBuffer(); n != nil || a.onConsole() {
		return false
	}
	l := a.listedNetworks()
	return len(l) > 0 && a.flat(l[0])
}

// rowless reports a remote with no row of its own: something of its host's is
// there to stand for it. One still connecting keeps its row.
func (a *App) rowless(n *network) bool {
	if !a.flat(n) {
		return false
	}
	window := false
	for _, name := range n.Buffers() {
		switch {
		case name == "Server":
		case n.IsHostWindow(name):
			window = !a.merged()
		default:
			return false
		}
	}
	return window || slices.ContainsFunc(a.mgr.Children(n.Network), (*session.Network).Listed)
}

// nested reports a network drawn under its parent's row.
func (a *App) nested(n *network) bool {
	return n.Parent != nil && !a.flatNetworks && !a.flat(a.netOf(n.Parent))
}

// netLabel names a network to the user. One listed beside this computer's own
// goes by its own name. Label stays the key that drafts are kept under.
func (a *App) netLabel(n *network) string {
	if n.Parent != nil && a.flat(a.netOf(n.Parent)) {
		return strings.TrimPrefix(n.Label(), n.Parent.Label()+" / ")
	}
	return n.Label()
}

var portNumber = regexp.MustCompile(`:[0-9]+`)

// repeatsOutage reports a line about a link that is down which has been shown
// once already. Every retry says the same again, and would push everything
// else out of the window.
func (a *App) repeatsOutage(id, line string) bool {
	key := ""
	switch {
	case strings.HasPrefix(line, "Connected to "):
		delete(a.console.outage, id)
		return false
	case strings.HasPrefix(line, "Connecting to "), strings.HasPrefix(line, "Connection lost: "):
		// Some errors name a local port, which differs on every attempt.
		key = portNumber.ReplaceAllString(line, "")
	case strings.HasPrefix(line, "Reconnecting in "):
		key = "Reconnecting"
	default:
		return false
	}
	if a.console.outage[id][key] {
		return true
	}
	if a.console.outage == nil {
		a.console.outage = map[string]map[string]bool{}
	}
	if a.console.outage[id] == nil {
		a.console.outage[id] = map[string]bool{}
	}
	a.console.outage[id][key] = true
	return false
}

// forgetMirror drops what is remembered about a remote that has gone, as the
// next one by its name has the same ID.
func (a *App) forgetMirror(id string) {
	delete(a.console.mirrored, id)
	delete(a.console.noted, id)
	delete(a.console.outage, id)
}

// mirrorRemotes copies what a remote says in its Server buffer into the Irkki
// window while that buffer has no row.
func (a *App) mirrorRemotes() {
	for _, n := range a.networks() {
		if !n.Guest() || n.Parent != nil {
			continue
		}
		// Cleared here too, as nothing is mirrored while the window is hidden.
		if n.connected() {
			delete(a.console.outage, n.ID)
		}
		b := n.State.Buffer("Server")
		total := b.Dropped + len(b.Entries)
		seen := a.console.mirrored[n.ID]
		if total < seen {
			seen = 0
		}
		if total == seen {
			continue
		}
		if a.console.mirrored == nil {
			a.console.mirrored = map[string]int{}
		}
		a.console.mirrored[n.ID] = total
		if !a.flat(n) {
			continue
		}
		for _, e := range b.Entries[max(0, len(b.Entries)-max(0, total-seen)):] {
			if !a.repeatsOutage(n.ID, e.Text) {
				a.consoleAdd("[" + n.Label() + "] " + e.Text)
			}
		}
		n.MarkRead("Server")
	}
}
