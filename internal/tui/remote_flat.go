package tui

import "strings"

// While the Irkki window is shown, a relay host's networks are listed beside
// this computer's own, by their own names. The remote's row and its Server
// buffer are left out, and what they reported shows in the Irkki window. With
// the window hidden the row comes back, so nothing is lost.

func (a *app) flat(n *network) bool {
	return n != nil && n.profile.Backend == "irkki" && a.consoleShown()
}

// hidden reports whether a buffer has no row of its own.
func (a *app) hidden(n *network, name string) bool {
	return n.hides(name) || name == "Server" && a.flat(n)
}

// remoteHome is where a remote's Server buffer is reached: what a user is moved
// to when a buffer of the remote goes away.
func (a *app) remoteHome(n *network) selection {
	if a.flat(n) {
		return a.consoleSelection()
	}
	return selection{n, "Server"}
}

// movedHome runs after a user was moved off a remote's buffer without asking.
// A line waiting in the Irkki window must not run on the Enter that was meant
// for the chat, so the first one is held.
func (a *app) movedHome() {
	if isConsole(a.selected) && strings.TrimSpace(a.input.GetText()) != "" {
		a.heldByMove = a.heldByMove || !a.targetHeld
		a.targetHeld = true
	}
}

// untouchedHome reports whether a user moved to the remote's home has done
// nothing there since, so they can be taken back.
func (a *app) untouchedHome(n *network, d keptDraft) bool {
	if a.selected != a.remoteHome(n) || a.chrome.visited != d.visited {
		return false
	}
	if isConsole(a.selected) {
		return a.input.GetText() == d.home && a.consoleTarget == nil && a.homeUses == d.uses
	}
	return a.input.GetText() == ""
}

// letGo reports whether a remote was disconnected on purpose, or never
// started, so that nothing will bring it back.
func (n *network) letGo() bool {
	return n.status == "disconnected" && (n.ctx == nil || n.ctx.Err() != nil)
}

// place names a buffer together with its network.
func (a *app) place(s selection) string {
	if b, ok := s.n.described(s.name); ok && a.flat(s.n) && serverOf(b) != "" && b.Local["host"] == "" {
		return b.Local["server"] + " / " + s.n.bufferLabel(s.name)
	}
	return s.n.displayName() + " / " + s.n.bufferPath(s.name)
}
