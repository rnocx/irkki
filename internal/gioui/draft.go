//go:build cgo && !ci

package gioui

import (
	"strings"

	"gioui.org/layout"
)

// Draft recovery.
//
// Each buffer keeps what was typed in it when you switch away (bufView.draft),
// also while its network is offline or reconnecting. A chat line you submit
// while the network is not connected is not sent and not thrown away: it stays
// in the input as a held draft ("Draft kept · nothing sent"). After the
// network is back, a held draft is not sent by Enter either. The buffer shows
// a bar, "Unsent draft → Network / #channel", and the line goes out only when
// you press Send there, because the conversation may have moved on while you
// were away. "Keep editing" clears the hold and returns to normal typing.

// draftText reports whether text is a chat draft worth holding: something
// other than a command (a /me action or an escaped //text counts).
func draftText(text string) bool {
	t := strings.TrimSpace(text)
	return t != "" && (!strings.HasPrefix(t, "/") || strings.HasPrefix(t, "//") || strings.HasPrefix(strings.ToLower(t), "/me "))
}

// connected reports whether chat lines can be sent on the network now.
func (n *network) connected() bool { return n.Client != nil && n.Ready }

// trackDraft runs when the input changes: it holds the text while the network
// is down and releases the hold once the text is no longer a draft.
func (a *App) trackDraft() {
	n, _ := a.currentBuffer()
	if n == nil || a.sel.name == "Server" {
		return
	}
	v := n.view(a.sel.name)
	switch text := a.input.Text(); {
	case !draftText(text):
		v.held = false
	case !n.connected():
		v.held = true
	}
}

// noteOutages marks the drafts of a network that just lost its connection as
// held. It is called every frame and costs a few comparisons.
func (a *App) noteOutages() {
	for _, n := range a.networks() {
		up := n.connected()
		if n.wasUp && !up {
			for _, v := range n.views {
				if draftText(v.draft) {
					v.held = true
				}
			}
			if a.sel.net == n && draftText(a.input.Text()) {
				n.view(a.sel.name).held = true
			}
		}
		n.wasUp = up
	}
}

// holdOnSubmit decides what Enter does with a chat draft. It returns true
// when the text must stay in the input and not be sent.
func (a *App) holdOnSubmit(text string) bool {
	n, _ := a.currentBuffer()
	if n != nil && n.InjectedReadOnly() && draftText(text) {
		a.setFlash("Read-only token · send access required")
		return true
	}
	if n == nil || a.sel.name == "Server" || n.IsHostWindow(a.sel.name) || !draftText(text) {
		return false
	}
	if n.Guest() && n.connected() && !n.GuestWritable(a.sel.name) {
		n.view(a.sel.name).held = true
		a.setFlash("The host doesn't allow sending here right now · draft kept")
		return true
	}
	v := n.view(a.sel.name)
	switch {
	case !n.connected():
		v.held = true
		a.setFlash("Draft kept · nothing sent")
		return true
	case v.held:
		a.setFlash("Review the unsent draft first")
		return true
	}
	return false
}

// sendReviewed sends the held draft after the user pressed Send in the bar.
func (a *App) sendReviewed() {
	n, _ := a.currentBuffer()
	if n == nil || !n.connected() || n.InjectedReadOnly() {
		return
	}
	text := a.input.Text()
	if !draftText(text) {
		return
	}
	if isChannel(a.sel.name) && !n.IsRelay() && !n.State.Roster.Has(a.sel.name) {
		a.setFlash("Wait for the channel to rejoin")
		return
	}
	v := n.view(a.sel.name)
	v.held, v.rebound = false, false
	a.input.SetText("")
	a.submit(text)
}

// keepEditing drops the hold; the text stays where it is.
func (a *App) keepEditing() {
	if n, _ := a.currentBuffer(); n != nil {
		n.view(a.sel.name).held = false
	}
	a.wantFocus = true
}

// heldDraftVisible says whether the review bar belongs on screen.
func (a *App) heldDraftVisible() bool {
	n, _ := a.currentBuffer()
	if n == nil || a.sel.name == "Server" || !n.connected() {
		return false
	}
	return n.view(a.sel.name).held && draftText(a.input.Text())
}

// layoutDraftBar is the "Unsent draft" bar above the input.
func (a *App) layoutDraftBar(gtx layout.Context) layout.Dimensions {
	if !a.heldDraftVisible() {
		return layout.Dimensions{}
	}
	n, _ := a.currentBuffer()
	if a.draftSend.Clicked(gtx) {
		a.sendReviewed()
	}
	if a.draftEdit.Clicked(gtx) {
		a.keepEditing()
	}
	label := "Unsent draft → " + a.netLabel(n) + " / " + a.sel.name
	return layout.Inset{Left: 14, Right: 14, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return background(gtx, mix(a.col.Bg, a.col.ANSI[3], .16), 10, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, oneLine(a.sans(13, a.col.Fg, label)).Layout),
					layout.Rigid(a.button(&a.draftEdit, "Keep editing", false)),
					layout.Rigid(spacer(8, 0)),
					layout.Rigid(a.button(&a.draftSend, "Send", true)),
				)
			})
		})
	})
}

// layoutRecoveryBar is the bar under the header after a reconnect: what came
// back, whether a gap may remain, and a way to see the buffers involved. It
// shows for the network being viewed until dismissed.
func (a *App) layoutRecoveryBar(gtx layout.Context) layout.Dimensions {
	n, _ := a.currentBuffer()
	if n == nil || !n.Ready {
		return layout.Dimensions{}
	}
	text := n.RecoverySummary()
	if text == "" {
		return layout.Dimensions{}
	}
	if a.recoverDetail.Clicked(gtx) {
		a.openNetstatus(0)
	}
	if a.recoverClose.Clicked(gtx) {
		n.DismissRecovery()
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 14, Right: 14, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return background(gtx, mix(a.col.Bg, a.col.Accent, .12), 10, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, oneLine(a.sans(13, a.col.Fg, text)).Layout),
					layout.Rigid(a.button(&a.recoverDetail, "Details", false)),
					layout.Rigid(spacer(8, 0)),
					layout.Rigid(a.button(&a.recoverClose, "Dismiss", false)),
				)
			})
		})
	})
}
