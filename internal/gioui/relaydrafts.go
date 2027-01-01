//go:build cgo && !ci

package gioui

import (
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/session"
)

// A relay host that restarts, or loses a network, takes a guest's buffers away.
// What was half written is kept here and put back by network and chat name, as
// in the terminal app. It stays in memory only, since it may be a password, and
// a returned draft is never sent or run on the first Enter.

const (
	// returnWindow is how long the user is taken back to a chat that reappears.
	returnWindow = 10 * time.Minute
	// leaveWindow is how long after /part or /close a lost chat counts as meant.
	leaveWindow = time.Minute
)

type chatKey struct{ relay, server, name string }

type keptDraft struct {
	key chatKey
	// id is the network it was typed in, which names one run of the host.
	id                  string
	text                string
	selected, ambiguous bool
	// visit is the count of views chosen once the user had been moved away.
	visit int
	// home is the Irkki window's input after the move there, and uses how much
	// had been done in that window by then.
	home string
	uses int
	at   time.Time
}

// hostRun is the part of a relay network's ID that one run of the host shares.
func hostRun(id string) string {
	run, _, _ := strings.Cut(id, ".")
	return run
}

func (a *App) relayKey(n *network, name string) chatKey {
	return chatKey{a.relayName(n), n.Label(), n.Fold(name)}
}

// noteLeaving remembers a chat the user is closing, so nothing takes them back.
func (a *App) noteLeaving(n *network, name string) {
	if n != nil && n.Guest() {
		if a.left == nil {
			a.left = map[chatKey]time.Time{}
		}
		a.left[a.relayKey(n, name)] = time.Now()
	}
}

// twinned reports another network of the same run of the host under this name.
func (a *App) twinned(n *network) bool {
	if n.Parent == nil {
		return false
	}
	// One of the two may already be gone by the time the other is dropped.
	if a.twins[hostRun(n.ID)+"\x00"+n.Label()] {
		return true
	}
	return slices.ContainsFunc(a.mgr.Children(n.Parent), func(o *session.Network) bool {
		return o != n.Network && o.Label() == n.Label() && hostRun(o.ID) == hostRun(n.ID)
	})
}

// noteTwins remembers which names the host gives to more than one network.
func (a *App) noteTwins(owner *session.Network) {
	seen := map[string]bool{}
	for _, child := range a.mgr.Children(owner) {
		key := hostRun(child.ID) + "\x00" + child.Label()
		if seen[key] {
			if a.twins == nil {
				a.twins = map[string]bool{}
			}
			a.twins[key] = true
		}
		seen[key] = true
	}
}

// keepDraft runs before a relay chat's buffer, or a whole host network, is
// dropped.
func (a *App) keepDraft(n *network, name string) {
	if !n.Guest() || n.Parent == nil {
		return
	}
	v := n.view(name)
	selected := a.sel.net == n && n.State.Roster.Same(a.sel.name, name)
	if selected {
		v.draft = a.input.Text()
		a.input.SetText("")
	}
	if sensitiveLine(v.draft) {
		v.draft = ""
	}
	key := a.relayKey(n, name)
	left := time.Since(a.left[key]) < leaveWindow
	// A server buffer is only worth coming back to for what was typed there.
	if text := v.draft; text != "" || selected && !left && name != "Server" {
		a.kept = append(a.kept, keptDraft{key: key, id: n.ID, text: text, selected: selected && !left, ambiguous: a.twinned(n), at: time.Now()})
	}
	v.draft, v.held, v.rebound = "", false, false
}

// forgetDrafts drops what belonged to a relay that was removed or now points
// somewhere else.
func (a *App) forgetDrafts(relay string) {
	a.kept = slices.DeleteFunc(a.kept, func(d keptDraft) bool { return d.key.relay == relay })
}

// returnDrafts puts kept drafts back into the chats the host now shares. It
// runs after each update from the host.
func (a *App) returnDrafts(owner *session.Network) {
	a.noteTwins(owner)
	if len(a.kept) == 0 {
		return
	}
	// Newest first, so an older draft never takes the newer one's place.
	slices.SortStableFunc(a.kept, func(x, y keptDraft) int { return y.at.Compare(x.at) })
	var waiting []keptDraft
	for _, d := range a.kept {
		if d.key.relay == owner.Profile.Name {
			// Whatever moved the user away has happened by now.
			if d.visit == 0 {
				d.visit, d.home, d.uses = a.visits, "", a.homeUses
				if a.onConsole() {
					d.home = a.input.Text()
				}
			}
			if a.returnDraft(owner, d) {
				continue
			}
		}
		waiting = append(waiting, d)
	}
	a.kept = waiting
}

// returnDraft reports whether the draft has been dealt with.
func (a *App) returnDraft(owner *session.Network, d keptDraft) bool {
	var found []*network
	var names []string
	exact := false
	for _, child := range a.mgr.Children(owner) {
		same := child.ID == d.id
		// Within one run of the host only the very same network will do.
		if !same && (hostRun(child.ID) == hostRun(d.id) || child.Label() != d.key.server) {
			continue
		}
		for _, name := range child.Buffers() {
			if child.Fold(name) == d.key.name && (name == "Server" || child.HasChat(name)) {
				found, names = append(found, a.netOf(child)), append(names, name)
				exact = exact || same
			}
		}
	}
	if len(found) == 0 {
		return false
	}
	n, name := found[0], names[0]
	command := strings.HasPrefix(d.text, "/") && !strings.HasPrefix(d.text, "//")
	// A name that could mean two chats gets neither.
	if !exact && (d.ambiguous || len(found) > 1) {
		return a.parkDraft(a.netOf(owner), d, command)
	}
	selected := a.sel.net == n && n.State.Roster.Same(a.sel.name, name)
	v := n.view(name)
	if d.text != "" {
		if v.draft != "" && v.draft != d.text || selected && a.input.Text() != "" && a.input.Text() != d.text {
			return false // the newer text goes first
		}
		v.draft = d.text
		// Enter never sends a returned line at once.
		if command || name == "Server" {
			v.rebound = true
		} else {
			v.held = true
		}
		if selected {
			a.input.SetText(d.text)
		}
	}
	// Only someone who has chosen nothing else since being moved is taken back.
	if d.selected && time.Since(d.at) < returnWindow && a.visits == d.visit && a.untouched(d) && !a.overlayOpen() {
		// The Irkki window's line was only held while it stood in for the chat.
		if a.onConsole() && a.typing.byMove {
			a.typing.held, a.typing.byMove = false, false
		}
		a.selectBuffer(n, name)
	}
	return true
}

// untouched reports that nothing has been done where the user was moved to.
func (a *App) untouched(d keptDraft) bool {
	if !a.onConsole() {
		return a.input.Text() == ""
	}
	return a.input.Text() == d.home && a.typing.n == nil && a.homeUses == d.uses
}

// parkDraft puts a message where Enter can't send it. A command could run from
// there, so it is dropped.
func (a *App) parkDraft(root *network, d keptDraft, command bool) bool {
	chat := d.key.name + " on " + d.key.server
	if d.text == "" {
		return true
	}
	if command {
		root.Notice("Server", "Command typed in "+chat+" not restored · more than one chat has that name")
		return true
	}
	v := a.homeView(root)
	selected, where := a.sel.net == root && a.sel.name == "Server", "here"
	if a.flat(root) {
		// The window's input may be going to a host, which this wasn't for.
		selected, where = a.onConsole(), "to the Irkki window"
		if selected && a.typing.n != nil {
			return false
		}
	}
	if v.draft != "" || selected && a.input.Text() != "" {
		return false
	}
	v.draft = d.text
	if selected {
		a.input.SetText(d.text)
	}
	root.Notice("Server", "Draft for "+chat+" moved "+where+" · more than one chat has that name")
	return true
}

// holdRebound swallows one Enter on a command that was moved to another buffer
// without the user asking.
func (a *App) holdRebound() bool {
	where := "here"
	n, _ := a.currentBuffer()
	switch {
	case a.moved:
		a.moved = false
	case n != nil && n.view(a.sel.name).rebound:
		n.view(a.sel.name).rebound = false
		where = "in " + a.sel.name
	default:
		return false
	}
	a.quiet()
	a.setFlash("Press Enter again to use this " + where)
	return true
}

// leaveOldHost drops everything half typed for a relay that now points at
// another address, so none of it reaches the new host. The terminal app may
// have changed the address.
func (a *App) leaveOldHost(name, address string) {
	root := a.remoteNetwork(name)
	if root == nil || root.Profile.Address == address {
		return
	}
	a.forgetDrafts(name)
	nets := []*network{root}
	for _, child := range a.mgr.Children(root.Network) {
		nets = append(nets, a.netOf(child))
	}
	for _, n := range nets {
		if a.sel.net == n {
			a.input.SetText("")
		}
		for _, v := range n.views {
			v.draft, v.held, v.rebound = "", false, false
			// Up must not offer the old host's lines to the new one.
			v.history, v.histIdx, v.histScratch = nil, -1, ""
		}
	}
}
