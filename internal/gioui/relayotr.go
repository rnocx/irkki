//go:build cgo && !ci

package gioui

import (
	"strings"

	"gioui.org/layout"

	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

// OTR over an Irkki relay runs on the host. A guest can start a session, ask
// its status and verify a fingerprint, and the answers arrive as lines in the
// chat. The host tells us nothing about the session itself, only the lock on
// each line, so nothing here claims that one is up now.

// relayOTR sends /otr typed in a relay buffer to the host. A script's command
// of the same name never takes it.
func (a *App) relayOTR(args string) {
	n, _ := a.currentBuffer()
	peer := a.sel.name
	if !n.GuestOTR(peer) {
		a.localNotice("/otr works over a relay in a private chat with a person, when the host allows OTR.")
		return
	}
	verb, _, _ := strings.Cut(strings.TrimSpace(args), " ")
	switch strings.ToLower(verb) {
	case "", "status", "start", "verify":
	default:
		a.localNotice("Relay guests can use /otr status, start and verify. Run trust, stop and off on the host.")
		return
	}
	a.guestDo(n, func() (func() error, error) {
		return n.GuestCommand(peer, strings.TrimSpace("/otr "+args))
	})
}

// relayVerifyDialog asks for the fingerprint compared with the contact. It is
// bound to the chat it was opened for.
func (a *App) relayVerifyDialog(n *network, peer string) {
	want := n.GuestBinding(peer)
	fp := textRow("Fingerprint", "40 hex digits, as compared with "+peer, false, "")
	d := &dialogState{title: "Verify " + peer, width: 560, rows: []*dlgRow{fp},
		paras: []string{"Compare the fingerprint with " + peer + " by another route (voice, in person). Use Status to see theirs, then enter it here. The host keeps the result."}}
	d.actions = []*dlgAction{
		{label: "Cancel", run: a.closeDialog},
		{label: "Verify", primary: true, run: func() {
			v := strings.ReplaceAll(fp.ed.Text(), " ", "")
			if v == "" {
				d.err = "Enter the fingerprint."
				return
			}
			if !a.verifyRelayPeer(n, peer, want, v) {
				d.err = chatChanged
				return
			}
			a.closeDialog()
		}},
	}
	a.openDialog(d)
}

// verifyRelayPeer refuses once the name stands for another chat or session.
func (a *App) verifyRelayPeer(n *network, peer string, want relay.ID, fingerprint string) bool {
	if n.GuestBinding(peer) != want || !n.GuestOTR(peer) {
		return false
	}
	a.guestDo(n, func() (func() error, error) { return n.GuestCommand(peer, "/otr verify "+fingerprint) })
	return true
}

// layoutRelayOTRHeader is the header of a relay chat the host can encrypt.
func (a *App) layoutRelayOTRHeader(gtx layout.Context, n *network, peer string) layout.Dimensions {
	lock := lastRelayLock(n, peer)
	words := "OTR runs on the host"
	if w := padlockWords(lock); w != "" {
		words = "Last message: " + w
	}
	btn := func(id, label string, run func()) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			clicked, dims := a.chip(gtx, "otr:"+id, label, false)
			if clicked {
				run()
			}
			return dims
		})
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if lock == otr.LockNone {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.padlock(gtx, lock, 14) })
		}),
		layout.Rigid(a.sans(12, a.col.Muted, words).Layout),
		layout.Rigid(spacer(12, 0)),
		btn("start", "Start OTR", func() { a.relayOTR("start") }),
		btn("status", "Status", func() { a.relayOTR("status") }),
		btn("verify", "Verify…", func() { a.relayVerifyDialog(n, peer) }),
	)
}

// lastRelayLock is the lock of the newest message the host sent for this chat.
// An older one says nothing once a plain line has followed it.
func lastRelayLock(n *network, peer string) otr.Lock {
	entries := n.State.Buffer(peer).Entries
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.RelayCursor != 0 && e.Kind == 0 && (strings.HasPrefix(e.Text, "<") || strings.HasPrefix(e.Text, "* ")) {
			return e.Lock
		}
	}
	return otr.LockNone
}
