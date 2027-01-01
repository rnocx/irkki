//go:build cgo && !ci

package gioui

import (
	"strings"
	"time"
)

// selectBuffer is for a view the user asked for. A move they didn't ask for
// goes through offerView or forceView, so that the next Enter can't send a line
// somewhere they weren't looking.

// repeatGap is how close to a swallowed Enter another one has to follow to be
// taken for the same key still held down.
const repeatGap = 600 * time.Millisecond

// repeatRate is the longest gap between the repeats of a key held down.
const repeatRate = 150 * time.Millisecond

// repeatLimit ends the swallowing of separate presses, so pressing Enter again
// always gets through.
const repeatLimit = 1500 * time.Millisecond

// typeAhead is how soon after an unasked move typing was likely meant for the
// view before it.
const typeAhead = time.Second

// clickState is where the user was when they asked for something that finishes
// later.
type clickState struct {
	visits int
	typed  string
}

func (a *App) clickState() clickState { return clickState{a.visits, a.input.Text()} }

// offerView shows a view when something finishes, unless the user is busy where
// they are. It reports whether the view is now on screen.
func (a *App) offerView(n *network, name string) bool {
	// A remote has nothing of its own to show, so connecting one leaves a chat
	// on screen.
	if a.flatHome(n, name) && a.sel.net != nil {
		return false
	}
	n, name = a.resolveView(n, name)
	if a.sel == (selection{n, name}) {
		return true
	}
	// An open dialog or switcher means the user is in the middle of something.
	if a.overlayOpen() || a.stayPut() {
		return false
	}
	a.selectBuffer(n, name)
	a.holdArrival()
	return true
}

// offerUnasked is offerView for a move nothing the user just did leads to. They
// may be about to type, so typing straight away is held.
func (a *App) offerUnasked(n *network, name string) {
	if a.flatHome(n, name) && a.sel.net != nil {
		return
	}
	n, name = a.resolveView(n, name)
	if a.sel != (selection{n, name}) && a.offerView(n, name) {
		a.movedAt = time.Now()
	}
}

// typedAfterMove holds a line begun just as the view moved.
func (a *App) typedAfterMove() {
	if a.movedAt.IsZero() || a.input.Text() == "" {
		return
	}
	if time.Since(a.movedAt) < typeAhead {
		a.holdHere()
	}
	a.movedAt = time.Time{}
}

// showAsked shows what a click led to, if the user has done nothing else since.
func (a *App) showAsked(n *network, name string, at clickState) {
	// Mentions and script windows keep no draft, so a line typed there stays.
	if a.clickState() != at || a.hostNet() != nil || a.sel.net == nil && !a.onConsole() && a.input.Text() != "" {
		a.offerUnasked(n, name)
		return
	}
	if a.flatHome(n, name) && a.sel.net != nil {
		return
	}
	n, name = a.resolveView(n, name)
	if a.sel != (selection{n, name}) {
		a.selectBuffer(n, name)
		a.holdArrival()
	}
}

// holdArrival holds the Enter when the view moved to had a line waiting.
func (a *App) holdArrival() {
	if strings.TrimSpace(a.input.Text()) != "" {
		a.holdHere()
	}
}

// forceView leaves a view that has gone. The next Enter is held even with
// nothing typed, as the next line may still be meant for the old one.
func (a *App) forceView(n *network, name string) {
	a.selectBuffer(n, name)
	a.holdHere()
}

// leaveView is forceView for a view that went because the user asked it to,
// which needs no hold unless they have typed something since.
func (a *App) leaveView(n *network, name string, asked bool) {
	if asked && strings.TrimSpace(a.input.Text()) == "" {
		a.selectBuffer(n, name)
		a.holdArrival()
		return
	}
	a.forceView(n, name)
}

// holdHere makes the next Enter only say where the line would go.
func (a *App) holdHere() {
	if a.onConsole() {
		// Noted when nothing else was holding, so a draft that takes the user
		// back can lift it.
		if !a.typing.held {
			a.typing.held, a.typing.byMove = true, true
		}
		return
	}
	if n, _ := a.currentBuffer(); n != nil {
		n.view(a.sel.name).rebound = true
		return
	}
	a.moved = true
}

// aimAt points the merged window at a host the user named.
func (a *App) aimAt(n *network) {
	if !a.onConsole() || !a.merged() {
		return
	}
	_, current, ok := n.HostLink()
	if !ok {
		return
	}
	// A line already in the input was written for this computer.
	a.typing = typingTarget{n: n, current: current, held: strings.TrimSpace(a.input.Text()) != "", hostDraft: a.typing.hostDraft}
}

// enterPressed is the Enter key in the message box.
func (a *App) enterPressed() {
	now := time.Now()
	if now.Sub(a.swallowed) < repeatRate || now.Before(a.quietUntil) && now.Before(a.quietEnd) {
		a.swallowed = now
		a.quietUntil = now.Add(repeatGap)
		a.setFlash("Press Enter again in a moment")
		return
	}
	// The view may have changed since the frame this was pressed on.
	if a.drawn && a.sel != a.frameSel {
		a.holdArrival()
	}
	a.submitInput()
}

// quiet stops a key that is still held down from getting past a hold.
func (a *App) quiet() {
	now := time.Now()
	a.quietUntil, a.quietEnd = now.Add(repeatGap), now.Add(repeatLimit)
}

// noteTyped remembers which network a line typed in a relay's own buffer was
// for, when the host shares just one.
func (a *App) noteTyped() {
	n, _ := a.currentBuffer()
	if n == nil {
		return
	}
	v := n.view(a.sel.name)
	if a.input.Text() == "" {
		v.typedFor = ""
	} else if v.typedFor == "" {
		v.typedFor = a.soleHostNetwork()
	}
}

// soleHostNetwork names the network a command in the relay's own buffer would
// run on, or nothing elsewhere.
func (a *App) soleHostNetwork() string {
	n, _ := a.currentBuffer()
	if n == nil || !n.Guest() || n.Parent != nil || a.sel.name != "Server" {
		return ""
	}
	if only := a.onlyHostNetwork(n); only != n {
		return only.Label()
	}
	return ""
}

// holdSwapped keeps back a command whose network changed on the host while it
// was being typed. Any other hold on the buffer is used up with it.
func (a *App) holdSwapped(text string) bool {
	now := a.soleHostNetwork()
	n, _ := a.currentBuffer()
	if now == "" || !strings.HasPrefix(text, "/") {
		return false
	}
	v := n.view(a.sel.name)
	if v.typedFor == "" || v.typedFor == now {
		return false
	}
	v.typedFor, v.rebound, a.moved = now, false, false
	a.quiet()
	a.setFlash("The host's network changed · press Enter again to run this on " + now)
	return true
}
