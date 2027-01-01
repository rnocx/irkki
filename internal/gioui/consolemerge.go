//go:build cgo && !ci

package gioui

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/session"
)

// With merging on, the Irkki window also shows the host window of every relay,
// and Ctrl+T moves the input between this computer and those hosts.

const hereTag = "this computer"

// typingTarget is the host the merged window types to.
type typingTarget struct {
	n       *network
	current func() bool // false once the link it was chosen on has gone
	left    bool        // the input came back here without being asked to
	held    bool        // the next Enter only says where the line would go
	byMove  bool        // held only because the view moved here unasked
	acked   bool        // a switch key has been used up on saying so
	// switched is set for the frame in which the key moved the input, as an
	// Enter in that frame was pressed for the computer named before.
	switched  bool
	hostDraft string // what was typed for a host that was then left
}

// stayPut reports whether the view must not move by itself: the input goes to
// a host, a line is typed, or an Enter is being held.
func (a *App) stayPut() bool {
	// Asked first, as it drops a host that has been lost and holds the Enter.
	host := a.hostNet() != nil
	// A buffer the input was moved to by a lost host holds its Enter only while
	// it stays on screen.
	if n, _ := a.currentBuffer(); n != nil && n.view(a.sel.name).rebound {
		return true
	}
	return host || a.moved || a.input.Text() != "" || a.onConsole() && a.typing.held
}

// merged reports whether the windows are shown as one. A hidden Irkki window
// leaves the hosts' own rows in place.
func (a *App) merged() bool { return a.mergeIrkki && !a.hideRows.irkki }

// mergedHosts are the relays whose window is shown in this computer's.
func (a *App) mergedHosts() []*network {
	if !a.merged() {
		return nil
	}
	return slices.DeleteFunc(a.networks(), func(n *network) bool {
		return !n.IsHostWindow(session.HostWindow) || !n.HasBuffer(session.HostWindow) || n.IsHidden(session.HostWindow)
	})
}

// target is the host the input goes to from the merged window, or nil for this
// computer. It is dropped once the window is left, the link changes or the
// host's window goes.
func (a *App) target() *network {
	n := a.typing.n
	if n == nil {
		return nil
	}
	if a.onConsole() && a.typing.current() && slices.Contains(a.mergedHosts(), n) {
		return n
	}
	a.dropTarget()
	return nil
}

// dropTarget returns the input to this computer. A line meant for the host must
// not run here by surprise: the next Enter is held if the window was on screen,
// as the next line may still be meant for the host, or if one was typed.
func (a *App) dropTarget() {
	if a.typing.n == nil {
		return
	}
	a.typing.n, a.typing.current = nil, nil
	// The line is in the input, or in the window's draft once left.
	line := a.console.view.draft
	if a.onConsole() {
		line = a.input.Text()
	}
	a.typing.left, a.typing.acked, a.typing.hostDraft = true, false, line
	a.typing.held, a.typing.byMove = true, false
}

// holdTarget keeps back the first Enter after the input has come back to this
// computer with a line typed for a host.
func (a *App) holdTarget(text string) bool {
	if !a.onConsole() {
		return false
	}
	// Enter has already emptied the input, so whether there was a host is noted
	// before the check that may drop it.
	typed := a.typing.n != nil
	n := a.target()
	held := a.typing.held || a.typing.switched || typed && n == nil
	a.typing.held, a.typing.left, a.typing.switched, a.typing.byMove = false, false, false, false
	if !held {
		return false
	}
	a.quiet()
	// It was typed for a host, so Help must not put it in the history here.
	a.typing.hostDraft = text
	a.input.SetText(text)
	where := "this computer"
	if n != nil {
		where = n.Label()
	}
	a.localNotice("The input now goes to " + where + " · press Enter once more to run this line there")
	return true
}

// switchTarget moves the input to the next host, and after the last one back to
// this computer. It does nothing outside the merged window.
func (a *App) switchTarget() {
	if !a.onConsole() || !a.merged() || a.overlayOpen() {
		return
	}
	had := a.typing.n != nil
	current := a.target()
	// A host was lost under the user's feet. The key may well have been meant
	// to come back here, so it must not move on to another host.
	if current == nil && (had || a.typing.held && !a.typing.acked) {
		a.typing.acked = true
		a.setFlash("Typing to this computer · Ctrl+T again for a host")
		return
	}
	targets := []*network{nil}
	for _, n := range a.mergedHosts() {
		if _, _, ok := n.HostLink(); ok {
			targets = append(targets, n)
		}
	}
	if len(targets) == 1 {
		a.setFlash("No relay has an Irkki window to type to")
		return
	}
	next := targets[(slices.Index(targets, current)+1)%len(targets)]
	a.typing = typingTarget{n: next, hostDraft: a.typing.hostDraft}
	if next != nil {
		_, a.typing.current, _ = next.HostLink()
	}
	a.homeUses++
	a.resetCompletion()
	if v := a.historyView(); v != nil {
		v.histIdx, v.histScratch = -1, ""
	}
}

// syncMerged follows the setting: it drops the target when the windows are
// apart again, and moves off a host window that now has no row.
func (a *App) syncMerged() {
	// A remote's Server buffer on screen has just lost its row.
	if n := a.sel.net; n != nil && a.flatHome(n, a.sel.name) {
		focus := a.wantFocus
		a.selectBuffer(nil, consoleView)
		// What follows may have been meant for the remote.
		a.typing.held, a.typing.byMove = true, false
		if a.overlayOpen() {
			a.wantFocus = focus
		}
	}
	if !a.merged() {
		a.dropTarget()
		return
	}
	if n := a.sel.net; n != nil && n.IsHostWindow(a.sel.name) {
		// A dialog or Settings may be holding the focus.
		focus := a.wantFocus
		typed := a.input.Text()
		a.selectBuffer(nil, consoleView)
		// What was typed there was for the host and would now run here.
		a.typing.held, a.typing.left, a.typing.hostDraft = true, true, typed
		if typed != "" && !sensitiveLine(typed) {
			a.input.SetText(typed)
		}
		if a.overlayOpen() {
			a.wantFocus = focus
		}
	}
}

// consoleLines is what the window shows. A host's lines are put in here and
// never copied into this computer's own.
func (a *App) consoleLines() []remote.Line {
	sources := []remote.Source{{Entries: a.console.buf.Entries}}
	for _, n := range a.mergedHosts() {
		sources = append(sources, remote.Source{Tag: n.Label(), Entries: n.State.Buffer(session.HostWindow).Entries})
	}
	if len(sources) > 1 {
		sources[0].Tag = hereTag
	}
	// Drawn every frame, so merged again only when a source changes.
	var key strings.Builder
	fmt.Fprint(&key, len(a.console.buf.Entries), a.console.buf.Dropped)
	for _, n := range a.mergedHosts() {
		b := n.State.Buffer(session.HostWindow)
		fmt.Fprint(&key, "|", n.ID, len(b.Entries), b.Dropped)
		if len(b.Entries) > 0 {
			fmt.Fprint(&key, b.Entries[0].At.UnixNano(), b.Entries[len(b.Entries)-1].At.UnixNano(), b.Entries[len(b.Entries)-1].Text)
		}
	}
	if len(a.console.buf.Entries) > 0 {
		last := a.console.buf.Entries[len(a.console.buf.Entries)-1]
		fmt.Fprint(&key, "|", last.At.UnixNano(), last.Text)
	}
	if key.String() != a.console.mergedKey {
		a.console.mergedKey, a.console.merged = key.String(), remote.MergeWindows(sources)
	}
	return a.console.merged
}

func (a *App) consoleUnread() int {
	unread := a.console.buf.Unread
	for _, n := range a.mergedHosts() {
		if !n.Muted(session.HostWindow) {
			unread += n.State.Buffer(session.HostWindow).Unread
		}
	}
	return unread
}

func (a *App) consoleTitle() (string, string) {
	if n := a.target(); n != nil {
		return "Irkki · typing to " + n.Label(), "Commands run on " + n.Label()
	}
	if len(a.mergedHosts()) > 0 {
		return "Irkki · typing to this computer", "Output from this computer and your hosts"
	}
	return "Irkki", "This computer · output from /remote and /server"
}

func (a *App) consoleHint() string {
	if n := a.target(); n != nil {
		return "Type a command for " + n.Label() + ", e.g. /networks"
	}
	return "Type a command, e.g. /remote list"
}

func (a *App) consoleStatus() string {
	if n := a.target(); n != nil {
		return "typing to " + n.Label()
	}
	return "this computer"
}

// targetChip names the computer the input goes to, beside it in the merged
// window. Clicking it does what Ctrl+T does.
func (a *App) targetChip(gtx layout.Context) layout.Dimensions {
	if !a.onConsole() || len(a.mergedHosts()) == 0 {
		return layout.Dimensions{}
	}
	n := a.target()
	label, bg, fg := hereTag, a.col.Panel, a.col.Fg
	if n != nil {
		label, bg, fg = "@"+n.Label(), a.col.Lit, a.col.LitFg
	}
	btn := &a.targetBtn
	if btn.Clicked(gtx) {
		a.switchTarget()
		a.wantFocus = true
	}
	gtx.Constraints.Min = image.Point{}
	return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.clickable(gtx, btn, 14, func(gtx layout.Context) layout.Dimensions {
			return background(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10, Right: 10, Top: 5, Bottom: 5}.Layout(gtx, a.sans(13, fg, label).Layout)
			})
		})
	})
}
