//go:build cgo && !ci

package gioui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/session"
)

// /netstatus: one overlay with a page per topic (overview with a latency
// graph, capabilities, server log, report) and a picker for the network.

type netstatState struct {
	open  bool
	page  int
	net   *network
	list  widget.List
	close widget.Clickable
}

// netstatus is /netstatus.
func (a *App) netstatus() { a.openNetstatus(0) }

func (a *App) openNetstatus(page int) {
	nets := a.sidebarNetworks()
	if len(nets) == 0 {
		a.localNotice("No networks yet. Press Ctrl+N to connect.")
		return
	}
	current, _ := a.currentBuffer()
	if current == nil {
		current = nets[0]
	}
	a.netstat = netstatState{open: true, page: page, net: current}
	a.netstat.list.Axis = layout.Vertical
}

func (a *App) closeNetstatus() {
	a.netstat.open = false
	a.wantFocus = true
}

// showStatus opens the overlay for one network, from its menu.
func (a *App) showStatus(n *network) {
	if a.flat(n) {
		// It has no buffer to select first.
		a.openNetstatus(0)
		a.netstat.net = n
		return
	}
	a.selectBuffer(n, "Server")
	a.runLine("/netstatus")
}

// netstatNet is the network the overlay shows, falling back to the first
// listed one when it left the sidebar.
func (a *App) netstatNet() *network {
	s := &a.netstat
	for _, n := range a.sidebarNetworks() {
		if n == s.net {
			return n
		}
	}
	if nets := a.sidebarNetworks(); len(nets) > 0 {
		s.net = nets[0]
		return s.net
	}
	return nil
}

func (a *App) layoutNetstatus(gtx layout.Context) {
	s := &a.netstat
	n := a.netstatNet()
	if n == nil || s.close.Clicked(gtx) {
		a.closeNetstatus()
		return
	}
	snap := a.snapshot(n)
	// Latency and uptime change while the overlay is open.
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
	if a.modal(gtx, 700, 40, func(gtx layout.Context) layout.Dimensions {
		// The picker wraps onto as many rows as the networks need, so the
		// scrolling page gets what the head and the buttons leave over.
		gap := gtx.Dp(8)
		m := op.Record(gtx.Ops)
		head := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.bold(17, a.col.Fg, "Network status").Layout),
			layout.Rigid(spacer(0, 8)),
			layout.Rigid(a.netstatPicker),
			layout.Rigid(a.netstatTabs),
		)
		headOps := m.Stop()
		m = op.Record(gtx.Ops)
		foot := a.netstatActions(gtx, n, snap)
		footOps := m.Stop()
		page := a.netstatPage(n, snap)
		if gtx.Constraints.Max.Y-head.Size.Y-foot.Size.Y-3*gap < gtx.Dp(120) {
			// A short window or large text: the picker scrolls with the
			// page, so the buttons under it stay on screen.
			page = append([]layout.Widget{a.netstatPicker, a.netstatTabs}, page...)
			m = op.Record(gtx.Ops)
			head = a.bold(17, a.col.Fg, "Network status").Layout(gtx)
			headOps = m.Stop()
		}
		lgtx := gtx
		lgtx.Constraints.Max.Y = max(gtx.Dp(120), gtx.Constraints.Max.Y-head.Size.Y-foot.Size.Y-3*gap)
		headOps.Add(gtx.Ops)
		st := op.Offset(image.Pt(0, head.Size.Y+gap)).Push(gtx.Ops)
		body := a.scrolled(lgtx, &s.list, page, 0)
		st.Pop()
		st = op.Offset(image.Pt(0, head.Size.Y+body.Size.Y+2*gap)).Push(gtx.Ops)
		footOps.Add(gtx.Ops)
		st.Pop()
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, head.Size.Y+body.Size.Y+foot.Size.Y+2*gap)}
	}) {
		a.closeNetstatus()
	}
}

// netstatPicker is one chip per listed network: number, name, state, latency.
func (a *App) netstatPicker(gtx layout.Context) layout.Dimensions {
	nets := a.sidebarNetworks()
	items := make([]layout.Widget, 0, len(nets))
	for i, n := range nets {
		if i == 12 {
			break
		}
		n, i := n, i
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			s := a.snapshot(n)
			label := fmt.Sprintf("%d  %s · %s", i+1, scripthost.Clean(n.Label()), s.Status)
			if n.Ready {
				label += " · " + s.Latency
			}
			clicked, dims := a.chip(gtx, "netstat:"+n.ID, label, n == a.netstat.net)
			if clicked {
				a.netstat.net = n
				a.netstat.list = widget.List{List: layout.List{Axis: layout.Vertical}}
			}
			return dims
		})
	}
	return flow(gtx, items)
}

func (a *App) netstatTabs(gtx layout.Context) layout.Dimensions {
	items := make([]layout.Widget, len(core.DiagnosticPages))
	for i, name := range core.DiagnosticPages {
		i, name := i, name
		items[i] = func(gtx layout.Context) layout.Dimensions {
			clicked, dims := a.chip(gtx, "netstat-page:"+name, name, a.netstat.page == i)
			if clicked && a.netstat.page != i {
				a.netstat.page = i
				a.netstat.list = widget.List{List: layout.List{Axis: layout.Vertical}}
			}
			return dims
		}
	}
	return flow(gtx, items)
}

// netstatPage builds the widgets of the current page.
func (a *App) netstatPage(n *network, snap core.NetworkSnapshot) []layout.Widget {
	para := func(text string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, a.sans(13, a.col.Fg, text).Layout)
		}
	}
	monoText := func(text string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, a.mono(12, a.col.Fg, text).Layout)
		}
	}
	switch a.netstat.page {
	case 1:
		return []layout.Widget{monoText(snap.CapabilityText())}
	case 2:
		return []layout.Widget{monoText(snap.ServerLog())}
	case 3:
		return []layout.Widget{
			para("Includes the server hostname when available. Excludes chat, account details and raw logs."),
			monoText(snap.Report()),
		}
	}
	var items []layout.Widget
	if n.Ready {
		items = append(items, para(snap.Status+" · "+snap.Latency))
	} else if n.Status != "" {
		items = append(items, para(scripthost.Clean(n.Status)))
	}
	items = append(items, func(gtx layout.Context) layout.Dimensions { return a.netstatFields(gtx, snap) })
	if len(snap.Samples) > 0 {
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.latencyGraph(gtx, snap.Samples)
			})
		})
	}
	items = append(items, para(snap.PingSummary()))
	if n.Ready && n.RecoverySummary() != "" {
		items = append(items, para(n.RecoverySummary()))
		for _, r := range n.Recovered() {
			r := r
			items = append(items, func(gtx layout.Context) layout.Dimensions { return a.recoveredRow(gtx, n, r) })
		}
	}
	return items
}

// netstatFields lays the label/value pairs out in two columns.
func (a *App) netstatFields(gtx layout.Context, snap core.NetworkSnapshot) layout.Dimensions {
	fields := snap.Fields()
	half := gtx.Constraints.Max.X / 2
	var rows []layout.FlexChild
	for i := 0; i < len(fields); i += 2 {
		pair := fields[i:min(i+2, len(fields))]
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cells := make([]layout.FlexChild, len(pair))
			for j, f := range pair {
				f := f
				cells[j] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fixedWidth(gtx, half, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 6, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return fixedWidth(gtx, gtx.Dp(92), a.sans(12, a.col.Muted, f[0]).Layout)
								}),
								layout.Flexed(1, oneLine(a.bold(13, a.col.Fg, f[1])).Layout),
							)
						})
					})
				})
			}
			return layout.Flex{}.Layout(gtx, cells...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// recoveredRow is one buffer that got lines back after a reconnect.
func (a *App) recoveredRow(gtx layout.Context, n *network, r session.RecoveredBuffer) layout.Dimensions {
	desc := fmt.Sprintf("%s · %d recovered", r.Name, r.Count)
	if r.Missing {
		desc += " · history may be incomplete"
	}
	btn := a.click("recovered:" + n.ID + "\x00" + r.Name)
	if btn.Clicked(gtx) && r.Count > 0 {
		a.closeNetstatus()
		a.jumpToLine(n, r.Name, r.First)
	}
	return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, oneLine(a.sans(13, a.col.Fg, desc)).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.Count == 0 {
					return layout.Dimensions{}
				}
				return a.button(btn, "Review", false)(gtx)
			}),
		)
	})
}

// netstatActions are the buttons under the page. Connection controls belong
// to the network that owns the connection, so a relay's child has none.
func (a *App) netstatActions(gtx layout.Context, n *network, snap core.NetworkSnapshot) layout.Dimensions {
	type act struct {
		key, label string
		primary    bool
		run        func()
	}
	var acts []act
	if a.netstat.page == 3 {
		acts = append(acts, act{"copy", "Copy report", true, func() { a.copyText(snap.Report()) }})
	}
	if a.netstat.page == 0 || a.netstat.page == 2 {
		acts = append(acts, act{"server", "Server", false, func() { a.closeNetstatus(); a.selectBuffer(n, "Server") }})
	}
	if a.netstat.page == 0 && !n.relayChild() {
		switch n.Phase() {
		case session.PhaseReconnecting:
			acts = append(acts, act{"cancel", "Cancel retry", false, func() { n.CancelRetry() }},
				act{"disconnect", "Disconnect", false, func() { a.disconnect(n) }})
		case session.PhaseConnected:
			acts = append(acts, act{"disconnect", "Disconnect", false, func() { a.disconnect(n) }})
		}
		if n.RetryPaused() {
			acts = append(acts, act{"resume", "Resume retry", false, func() { n.ResumeRetry() }},
				act{"disconnect", "Disconnect", false, func() { a.disconnect(n) }})
		}
		if n.Phase() != session.PhaseConnecting {
			acts = append(acts, act{"reconnect", "Reconnect", false, func() { a.connectSaved(n) }})
		}
		if n.Ready && n.RecoverySummary() != "" {
			acts = append(acts, act{"dismiss", "Dismiss notice", false, func() { n.DismissRecovery() }})
		}
	}
	children := []layout.FlexChild{}
	for _, x := range acts {
		x := x
		btn := a.click("netstat-act:" + x.key)
		if btn.Clicked(gtx) {
			x.run()
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, a.button(btn, x.label, x.primary))
		}))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	}), layout.Rigid(a.button(&a.netstat.close, "Close", true)))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// relayChild reports whether the network is a relay group's child, whose
// connection the relay itself owns.
func (n *network) relayChild() bool {
	return n.Parent != nil && n.IRC == nil && strings.Contains(n.ID, "/relay/")
}

// latencyGraph draws the keepalive samples: a line through the measured
// replies, a dot per sample, and a red dot at the baseline for each reply that
// never came (the line breaks there). The vertical scale runs from 0 to the
// slowest reply.
func (a *App) latencyGraph(gtx layout.Context, samples []irc.PingSample) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(76))
	fillRound(gtx, mix(a.col.Bg, a.col.Panel, .9), size, gtx.Dp(8))
	strokeRound(gtx, a.col.Border, size, gtx.Dp(8), gtx.Dp(1))
	pad := float32(gtx.Dp(12))
	top, bottom := float32(gtx.Dp(18)), float32(size.Y)-float32(gtx.Dp(8))
	left, right := pad, float32(size.X)-pad
	peak := time.Millisecond
	for _, s := range samples {
		peak = max(peak, s.RTT)
	}
	pts := latencyPoints(samples, peak, left, right, top, bottom)

	// Baseline and the peak label.
	base := clip.Stroke{Path: segment(f32.Pt(left, bottom), f32.Pt(right, bottom)), Width: float32(gtx.Dp(1))}.Op()
	paint.FillShape(gtx.Ops, mix(a.col.Bg, a.col.Muted, .35), base)
	func() {
		defer op.Offset(image.Pt(gtx.Dp(12), gtx.Dp(2))).Push(gtx.Ops).Pop()
		cgtx := gtx
		cgtx.Constraints.Max = image.Pt(size.X-gtx.Dp(24), gtx.Dp(14))
		a.sans(11, a.col.Muted, "peak "+peak.Round(time.Millisecond).String()).Layout(cgtx)
	}()

	// The line breaks at a missed reply.
	var run []f32.Point
	flush := func() {
		if len(run) > 1 {
			var p clip.Path
			p.Begin(gtx.Ops)
			p.MoveTo(run[0])
			for _, pt := range run[1:] {
				p.LineTo(pt)
			}
			paint.FillShape(gtx.Ops, a.col.Accent, clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(2))}.Op())
		}
		run = run[:0]
	}
	for i, s := range samples {
		if s.Missed {
			flush()
			continue
		}
		run = append(run, pts[i])
	}
	flush()
	r := float32(gtx.Dp(3))
	for i, s := range samples {
		c := a.col.Accent
		if s.Missed {
			c = a.col.ANSI[1]
		}
		dot(gtx, pts[i], r, c)
	}
	return layout.Dimensions{Size: size}
}

// latencyPoints places the samples: evenly across, a reply at its latency
// over the peak, a missed one on the baseline.
func latencyPoints(samples []irc.PingSample, peak time.Duration, left, right, top, bottom float32) []f32.Point {
	pts := make([]f32.Point, len(samples))
	for i, s := range samples {
		x := (left + right) / 2
		if len(samples) > 1 {
			x = left + float32(i)*(right-left)/float32(len(samples)-1)
		}
		y := bottom
		if !s.Missed {
			y = bottom - float32(s.RTT)/float32(peak)*(bottom-top)
		}
		pts[i] = f32.Pt(x, y)
	}
	return pts
}

func segment(a, b f32.Point) clip.PathSpec {
	var p clip.Path
	ops := new(op.Ops)
	p.Begin(ops)
	p.MoveTo(a)
	p.LineTo(b)
	return p.End()
}

func dot(gtx layout.Context, c f32.Point, r float32, col color.NRGBA) {
	rect := image.Rect(int(c.X-r), int(c.Y-r), int(c.X+r)+1, int(c.Y+r)+1)
	defer clip.Ellipse(rect).Push(gtx.Ops).Pop()
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
