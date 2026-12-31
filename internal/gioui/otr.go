//go:build cgo && !ci

package gioui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/scripthost"
)

// OTR in the desktop client: a padlock beside each nick, which is data the
// transports attach to lines (so it only ever appears in builds that can do
// OTR), and, in libotr builds only, start/end/verify controls and a status
// indicator in the header of a private conversation.

// padlockColor is the theme's green, amber or red.
func (a *App) padlockColor(l otr.Lock) color.NRGBA {
	switch l {
	case otr.LockVerified:
		return a.col.ANSI[2]
	case otr.LockUnverified:
		return a.col.ANSI[3]
	}
	return a.col.ANSI[1]
}

// padlockWords says what a lock means, for the header and for copying.
func padlockWords(l otr.Lock) string {
	switch l {
	case otr.LockVerified:
		return "encrypted, verified"
	case otr.LockUnverified:
		return "encrypted, not verified"
	case otr.LockPlain:
		return "not encrypted"
	}
	return ""
}

// padlock draws the lock, by shape as well as colour: a solid lock for
// verified, an outlined one for unverified and an open one for plain text.
func (a *App) padlock(gtx layout.Context, l otr.Lock, size unit.Dp) layout.Dimensions {
	px := gtx.Dp(size)
	c := a.padlockColor(l)
	f := func(x, y float32) f32.Point { return f32.Pt(float32(px)*x/24, float32(px)*y/24) }
	body := image.Rect(px*4/24, px*11/24, px*20/24, px*22/24)
	width := float32(px) * 2.6 / 24
	switch l {
	case otr.LockUnverified:
		in := body.Inset(int(width / 2))
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: clip.UniformRRect(in, px*2/24).Path(gtx.Ops), Width: width}.Op())
	default:
		paint.FillShape(gtx.Ops, c, clip.UniformRRect(body, px*2/24).Op(gtx.Ops))
	}
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f(7.5, 10.5))
	p.LineTo(f(7.5, 7.5))
	p.QuadTo(f(7.5, 3), f(12, 3))
	if l == otr.LockPlain {
		p.QuadTo(f(14, 3), f(15.5, 4.3)) // an open shackle
	} else {
		p.QuadTo(f(16.5, 3), f(16.5, 7.5))
		p.LineTo(f(16.5, 10.5))
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: width}.Op())
	return layout.Dimensions{Size: image.Pt(px, px)}
}

// nativeOTR is true on a WeeChat relay, where WeeChat's own plugin encrypts and
// Irkki only drives it, so it needs no OTR library of its own.
func (n *network) nativeOTR() bool {
	_, ok := n.OTRView().(interface{ TrustOnly() bool })
	return ok
}

// otrControls reports whether the header should offer OTR for this buffer.
func (a *App) otrControls(n *network, name string) bool {
	if n == nil || !(otrBuilt || a.demoOTR || n.nativeOTR()) || n.Client == nil || name == "Server" || isChannel(name) {
		return false
	}
	return n.OTRView() != nil
}

// peerLock is the state of the session with the peer. A session can be up with
// no line in it yet, as when we start one, so the connection is asked first;
// otherwise it is the lock of the latest line.
func (a *App) peerLock(n *network, name string) otr.Lock {
	if lock, known := sessionLock(n, name); known {
		return lock
	}
	b := n.State.Buffer(name)
	for i := len(b.Entries) - 1; i >= 0; i-- {
		if b.Entries[i].Lock != otr.LockNone {
			return b.Entries[i].Lock
		}
	}
	return otr.LockNone
}

// sessionLock is what the connection itself knows about the session with a
// person. It never waits for the engine, so it can be asked while drawing.
func sessionLock(n *network, name string) (otr.Lock, bool) {
	if c, ok := n.OTRView().(interface{ OTRSession(string) (otr.Lock, bool) }); ok {
		return c.OTRSession(name)
	}
	return otr.LockNone, false
}

// bufferLock is the padlock of a conversation in a list of buffers: set only
// for a private one whose session is encrypted right now. Unlike peerLock it
// never falls back to old lines, so a closed session leaves no lock behind.
func (a *App) bufferLock(n *network, name string) otr.Lock {
	if !a.otrControls(n, name) {
		return otr.LockNone
	}
	if l, _ := sessionLock(n, name); l == otr.LockVerified || l == otr.LockUnverified {
		return l
	}
	return otr.LockNone
}

// listPadlock draws bufferLock beside a name in the sidebar or the switcher,
// or takes no room at all.
func (a *App) listPadlock(gtx layout.Context, n *network, name string) layout.Dimensions {
	l := a.bufferLock(n, name)
	if l == otr.LockNone {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 6, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.tipPadlock(gtx, tipKey("list:"+n.ID+"\x00"+name), l, 13)
	})
}

// otrOp runs an OTR operation off the window goroutine (key generation and
// writes can block) and shows the engine's notices in the conversation.
func (a *App) otrOp(n *network, peer, op, arg string) {
	c := n.OTRView()
	if c == nil {
		a.localNotice("OTR runs on connected direct IRC and Injected profiles.")
		return
	}
	gen := n.Gen
	if op == "start" {
		c.OTRRequire(peer)
	}
	go func() {
		notices, err := c.OTRControl(peer, op, arg)
		if err != nil {
			notices = append(notices, err.Error())
		}
		a.update(func() {
			if n.Gen != gen {
				return
			}
			for _, line := range notices {
				n.Notice(peer, "[OTR] "+scripthost.Clean(line))
			}
		})
	}()
}

// otrVerifyDialog asks for the fingerprint compared with the contact.
func (a *App) otrVerifyDialog(n *network, peer string) {
	if n.nativeOTR() {
		a.otrTrustDialog(n, peer)
		return
	}
	fp := textRow("Fingerprint", "40 hex digits, as compared with "+peer, false, "")
	d := &dialogState{title: "Verify " + peer, width: 560, rows: []*dlgRow{fp},
		paras: []string{"Compare the fingerprint with " + peer + " by another route (voice, in person). Use Status to see theirs, then enter it here, or press Trust to verify the one shown."}}
	d.actions = []*dlgAction{
		{label: "Cancel", run: a.closeDialog},
		{label: "Status", run: func() { a.otrOp(n, peer, "status", ""); a.closeDialog() }},
		{label: "Trust shown fingerprint", run: func() { a.otrOp(n, peer, "trust", ""); a.closeDialog() }},
		{label: "Verify", primary: true, run: func() {
			v := strings.ReplaceAll(fp.ed.Text(), " ", "")
			if v == "" {
				d.err = "Enter the fingerprint."
				return
			}
			a.otrOp(n, peer, "verify", v)
			a.closeDialog()
		}},
	}
	a.openDialog(d)
}

// otrTrustDialog is the verify dialog on WeeChat. The plugin has no way to check
// a typed fingerprint, so it shows both, and Trust marks the peer's as verified.
func (a *App) otrTrustDialog(n *network, peer string) {
	d := &dialogState{title: "Verify " + peer, width: 560,
		paras: []string{"Press Status to see both fingerprints in the conversation, compare the peer's with " + peer + " by another route (voice, in person), then press Trust. WeeChat keeps the result."}}
	d.actions = []*dlgAction{
		{label: "Cancel", run: a.closeDialog},
		{label: "Status", run: func() { a.otrOp(n, peer, "status", ""); a.closeDialog() }},
		{label: "Trust", primary: true, run: func() { a.otrOp(n, peer, "trust", ""); a.closeDialog() }},
	}
	a.openDialog(d)
}

// layoutOTRHeader draws the status and the buttons at the right of the header
// of a private conversation, or nothing.
func (a *App) layoutOTRHeader(gtx layout.Context) layout.Dimensions {
	n, _ := a.currentBuffer()
	peer := a.sel.name
	if n != nil && n.Guest() {
		if !n.GuestOTR(peer) {
			return layout.Dimensions{}
		}
		return a.layoutRelayOTRHeader(gtx, n, peer)
	}
	if !a.otrControls(n, peer) {
		return layout.Dimensions{}
	}
	lock := a.peerLock(n, peer)
	words := padlockWords(lock)
	if words == "" {
		words = "OTR available"
	}
	if lock == otr.LockUnverified && !n.nativeOTR() {
		words += ": verify to send"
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
		btn("start", "Start OTR", func() { a.otrOp(n, peer, "start", "") }),
		btn("end", "End", func() { a.otrOp(n, peer, "stop", "") }),
		btn("verify", "Verify…", func() { a.otrVerifyDialog(n, peer) }),
	)
}

// outgoingLock is the lock to show beside a line we send: what the engine says
// about the session with that peer. Channels and non-OTR clients have none.
func outgoingLock(client any, target string) otr.Lock {
	if c, ok := client.(interface{ OTRLock(string) otr.Lock }); ok && target != "" && !isChannel(target) {
		return c.OTRLock(target)
	}
	return otr.LockNone
}
