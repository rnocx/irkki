package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

// A host listener that restarts, or an IRC network that drops, gives a guest's
// buffers new names or takes them away. A half-written message is kept here and
// put back by server and channel name. It stays in memory only, since it may be
// a password, and a draft that lands under a new name is never sent or run on
// the first Enter.

// returnWindow is how long a guest is taken back to a buffer that reappears.
// Later than that, moving them would be a surprise.
const returnWindow = 10 * time.Minute

// leaveWindow is how long after /part or /close a buffer's loss counts as meant.
const leaveWindow = time.Minute

type chatKey struct{ server, kind, channel string }

// keptDraft is stored under the name of the buffer it came from.
type keptDraft struct {
	key       chatKey
	text      string
	held      bool
	rebound   bool
	ambiguous bool
	selected  bool
	split     bool
	settled   bool
	visited   uint64
	home      string // the composer after the user was moved home
	uses      int    // lines entered in the Irkki window by then
	at        time.Time
}

func (n *network) chatKey(b relay.Buffer) chatKey {
	return chatKey{b.Local["server"], b.Local["type"], n.state.Roster.Fold(b.Local["channel"])}
}

// hostNetwork splits a relay buffer's name into the listener run that named it
// and the host's number for its network.
func hostNetwork(name string) (epoch, network string) {
	parts := strings.Split(name, ".")
	if len(parts) < 3 {
		return "", ""
	}
	return parts[1], parts[2]
}

// noteLeaving remembers a buffer the user is closing, so that nothing takes
// them back to it.
func (a *app) noteLeaving(text string) {
	n := a.selected.n
	fields := strings.Fields(text)
	if n == nil || n.profile.Backend != "irkki" || len(fields) == 0 {
		return
	}
	switch strings.ToLower(fields[0]) {
	case "/part", "/leave", "/close":
	default:
		return
	}
	name := a.selected.name
	if len(fields) > 1 && strings.ContainsAny(fields[1][:1], "#&!+") {
		server := n.shown[name].Local["server_id"]
		for other, b := range n.shown {
			if b.Local["server_id"] == server && n.state.Roster.Same(b.Local["channel"], fields[1]) {
				name = other
			}
		}
	}
	n.leaving, n.leftAt = name, time.Now()
}

// keepDrafts runs before a new window drops the buffers that aren't in present.
func (a *app) keepDrafts(n *network, present map[string]bool) {
	// The remote now points at another address, so these belong to another host.
	if n.forgetDrafts {
		n.forgetDrafts = false
		a.leavePanes(n, present)
		return
	}
	count := make(map[chatKey]int, len(n.shown))
	for _, b := range n.shown {
		count[n.chatKey(b)]++
	}
	for name, b := range n.shown {
		if present[name] {
			continue
		}
		s := selection{n, name}
		v := a.view(s)
		if a.selected == s {
			v.Draft = a.input.GetText()
		}
		selected := a.selected == s || n.resumeBuffer == name
		split := a.splitSelection == s || n.resumeSplitBuffer == name
		if name == n.leaving && time.Since(n.leftAt) < leaveWindow {
			selected, split, n.leaving = false, false, ""
		}
		if n.resumeBuffer == name {
			n.resumeBuffer = ""
		}
		if n.resumeSplitBuffer == name {
			n.resumeSplitBuffer = ""
		}
		if v.Draft == "" && !selected && !split {
			continue
		}
		if n.kept == nil {
			n.kept = make(map[string]keptDraft)
		}
		key := n.chatKey(b)
		n.kept[name] = keptDraft{key: key, text: v.Draft, held: v.heldDraft, rebound: v.rebound, ambiguous: count[key] > 1, selected: selected, split: split, at: time.Now()}
	}
	a.leavePanes(n, present)
}

// leavePanes moves both panes off buffers about to be dropped. It runs while
// they all still exist, since a render in between would close a split that
// points at a buffer already gone. The selection moves first, so that moving it
// can't swap the panes.
func (a *app) leavePanes(n *network, present map[string]bool) {
	if a.selected.n == n && !present[a.selected.name] {
		a.selectBuffer(selection{n, "Server"})
		a.movedHome()
	}
	if a.splitSelection.n == n && !present[a.splitSelection.name] {
		a.splitSelection = a.remoteHome(n)
	}
}

// leftDrafts runs once the user has been moved off the buffers being dropped.
func (a *app) leftDrafts(n *network) {
	for name, d := range n.kept {
		if d.settled {
			continue
		}
		// Moving away saved the composer under the old name again.
		v := a.view(selection{n, name})
		v.Draft, v.heldDraft, v.rebound = "", false, false
		d.settled, d.visited = true, a.chrome.visited
		d.home, d.uses = a.input.GetText(), a.homeUses
		n.kept[name] = d
	}
}

// returnDrafts puts kept drafts into the buffers of the window just installed.
func (a *app) returnDrafts(n *network) {
	if len(n.kept) == 0 {
		return
	}
	found := make(map[chatKey][]string, len(n.shown))
	for _, b := range n.state.Buffers {
		if meta, ok := n.shown[b.Name]; ok {
			key := n.chatKey(meta)
			found[key] = append(found[key], b.Name)
		}
	}
	// Newest first, so an older draft never takes the newer one's place.
	old := make([]string, 0, len(n.kept))
	for name := range n.kept {
		old = append(old, name)
	}
	slices.SortFunc(old, func(x, y string) int { return n.kept[y].at.Compare(n.kept[x].at) })
	for _, from := range old {
		d := n.kept[from]
		to := from
		// The same name is the same buffer. Otherwise the name of the chat has
		// to pick out exactly one.
		if !slices.Contains(found[d.key], from) {
			epoch, net := hostNetwork(from)
			names := slices.DeleteFunc(slices.Clone(found[d.key]), func(name string) bool {
				e, other := hostNetwork(name)
				return e == epoch && other != net
			})
			if len(names) == 0 {
				continue
			}
			if d.ambiguous || len(names) > 1 {
				a.parkDraft(n, from, d, names[0])
				continue
			}
			to = names[0]
		}
		s := selection{n, to}
		v := a.view(s)
		if d.text != "" {
			if v.Draft != "" && v.Draft != d.text || a.selected == s && a.input.GetText() != "" && a.input.GetText() != d.text {
				continue // keep it until the newer text is gone
			}
			v.Draft = d.text
			v.rebound = d.rebound || to != from
			v.heldDraft = d.held || v.rebound && plainDraft(d.text)
			if a.selected == s {
				a.input.SetText(d.text)
			}
		}
		delete(n.kept, from)
		if time.Since(d.at) >= returnWindow {
			continue
		}
		if d.split && a.splitSelection == a.remoteHome(n) {
			a.splitSelection = s
		}
		back := d.selected && a.untouchedHome(n, d) &&
			!a.pages.HasPage("dialog") && a.chrome.panel.kind == panelClosed && a.ui.GetFocus() == a.input
		if back {
			a.selectBuffer(s)
			// The window's own line was only held while it stood in for the chat.
			if a.heldByMove {
				a.targetHeld, a.heldByMove = false, false
			}
		}
	}
}

// parkDraft handles a draft that could belong to more than one buffer. A plain
// message goes to the Server buffer or the Irkki window, where Enter can't send
// it. A command
// could run from there, so it is dropped.
func (a *app) parkDraft(n *network, from string, d keptDraft, like string) {
	if d.text == "" {
		delete(n.kept, from)
		return
	}
	label := clean(n.bufferLabel(like))
	if strings.HasPrefix(d.text, "/") {
		delete(n.kept, from)
		a.message("Command typed in " + label + " not restored · more than one buffer has that name")
		return
	}
	s := a.remoteHome(n)
	v := a.view(s)
	if v.Draft != "" || a.selected == s && a.input.GetText() != "" {
		return
	}
	delete(n.kept, from)
	v.Draft = d.text
	if a.selected == s {
		a.input.SetText(d.text)
	}
	where := "Server"
	if isConsole(s) {
		where = "the Irkki window"
	}
	a.message("Draft for " + label + " moved to " + where + " · more than one buffer has that name")
}
