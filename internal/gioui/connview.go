//go:build cgo && !ci

package gioui

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"strings"
	"time"
	"unicode"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/session"
)

// layoutConnect draws the Connections window.
func (a *App) layoutConnect(gtx layout.Context) {
	c := &a.connect
	a.connectEvents(gtx)
	if !c.open {
		return
	}
	a.autosaveTick(gtx)
	for _, n := range a.networks() {
		if n.Parent == nil && n.Phase() == session.PhaseReconnecting {
			gtx.Execute(op.InvalidateCmd{At: time.Now().Add(time.Second)}) // the countdown
			break
		}
	}
	if a.panel(gtx, 1120, 28, 0, 720, a.connectPanel) {
		a.closeConnect()
	}
}

// connectEvents handles the clicks and keys of the window.
func (a *App) connectEvents(gtx layout.Context) {
	c := &a.connect
	for {
		ev, ok := c.filter.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			a.primaryAction()
		case widget.ChangeEvent:
			rows := a.connVisible()
			found := false
			for _, r := range rows {
				found = found || r.id == c.sel
			}
			if !found && len(rows) > 0 {
				a.selectConn(rows[0].id)
			}
		}
	}
	submitted := false
	for _, e := range c.form.lineEditors() {
		for {
			ev, ok := e.Update(gtx)
			if !ok {
				break
			}
			if _, is := ev.(widget.SubmitEvent); is {
				submitted = true
			}
		}
	}
	if submitted {
		a.primaryAction() // Enter in a field does what the main button does
	}
	for _, r := range a.connVisible() {
		if c.rowBtn(r.id).Clicked(gtx) {
			a.selectConn(r.id)
			a.focusTag = &c.filter
		}
	}
	for i := range c.tabBtns {
		if c.tabBtns[i].Clicked(gtx) {
			c.tab = i
			c.body.ScrollTo(0)
		}
	}
	for i := range c.form.kindChips {
		if c.form.kindChips[i].Clicked(gtx) {
			c.form.kind = i
		}
	}
	if c.newBtn.Clicked(gtx) {
		a.newConn()
	}
	r, have := a.selRow()
	if have {
		p, s, e := actionsFor(r.phase, r.paused, r.n == nil)
		for _, b := range []struct {
			btn *widget.Clickable
			act connAction
		}{{&c.primary, p}, {&c.secondary, s}, {&c.extra, e}} {
			if b.btn.Clicked(gtx) {
				a.runAction(b.act)
			}
		}
	}
	if c.delBtn.Clicked(gtx) || c.advDel.Clicked(gtx) {
		if have && r.n == nil {
			a.deleteConn()
		} else {
			c.confirmDelete = true
		}
	}
	if c.delYes.Clicked(gtx) {
		a.deleteConn()
	}
	if c.delNo.Clicked(gtx) {
		c.confirmDelete = false
	}
	if c.unlockBtn.Clicked(gtx) {
		a.unlockSaved()
	}
}

func (a *App) connectPanel(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.connTitle),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			leftW := gtx.Dp(300)
			a.connect.narrow = gtx.Constraints.Max.X < gtx.Dp(940)
			if a.connect.narrow {
				leftW = gtx.Dp(250)
			}
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = leftW, leftW
					return a.connList(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return vline(gtx, a.col.Border) }),
				layout.Flexed(1, a.connEditor),
			)
		}),
	)
}

func (a *App) connTitle(gtx layout.Context) layout.Dimensions {
	connected, saved := a.connCounts()
	key := "Ctrl+N"
	if runtime.GOOS == "darwin" {
		key = "⌘N"
	}
	return layout.Inset{Left: 20, Right: 20, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(a.bold(16, a.col.Fg, "Connections").Layout),
			layout.Rigid(spacer(12, 0)),
			layout.Rigid(a.sans(12, a.col.Muted, fmt.Sprintf("%d connected · %d saved", connected, saved)).Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}),
			layout.Rigid(a.mono(12, a.col.Muted, key).Layout),
		)
	})
}

// ---- list ------------------------------------------------------------------

func (a *App) connList(gtx layout.Context) layout.Dimensions {
	c := &a.connect
	size := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	fill(gtx, mix(a.col.Bg, a.col.Panel, .6), size)
	active, saved := a.connRows()
	var items []layout.Widget
	selIdx := -1
	section := func(title string, rows []connRow) {
		if len(rows) == 0 {
			return
		}
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 18, Top: 12, Bottom: 6}.Layout(gtx, a.bold(11, a.col.Muted, strings.ToUpper(title)).Layout)
		})
		for _, r := range rows {
			r := r
			if r.id == c.sel {
				selIdx = len(items)
			}
			items = append(items, func(gtx layout.Context) layout.Dimensions { return a.connRowView(gtx, r) })
		}
	}
	section("Active", active)
	section("Saved", saved)
	if len(items) == 0 {
		msg := "No saved connections yet."
		if q := strings.TrimSpace(c.filter.Text()); q != "" {
			msg = "No connection matches “" + q + "”."
		}
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 18, Right: 18, Top: 16}.Layout(gtx, a.sans(13, a.col.Muted, msg).Layout)
		})
	}
	if c.scrollToSel && selIdx >= 0 {
		pos := c.list.Position
		if selIdx < pos.First || selIdx >= pos.First+max(pos.Count, 1) {
			c.list.ScrollTo(max(selIdx-1, 0))
		}
		c.scrollToSel = false
	}
	c.list.Axis, c.tabList.Axis = layout.Vertical, layout.Horizontal
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 14, Bottom: 6}.Layout(gtx, a.field(&c.filter, "Filter connections"))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(a.th, &c.list).Layout(gtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
				return items[i](gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return c.newBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					bg := mix(a.col.Bg, a.col.Fg, .04)
					if c.newBtn.Hovered() {
						bg = a.col.Hover
					}
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return background(gtx, bg, 8, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Inset{Top: 9, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Center.Layout(gtx, a.bold(13, a.col.Accent, "+ New connection").Layout)
						})
					})
				})
			})
		}),
	)
}

// connLit is the background of the selected row and the chosen chip: the
// accent over the window colour, which reads in light and dark themes alike
// (a theme's own selection colour can be dark on a light background).
func (a *App) connLit() color.NRGBA { return a.col.Lit }

// ellipsize makes a label stay on one line and end in … when it is cut.
func ellipsize(l material.LabelStyle) material.LabelStyle {
	l = oneLine(l)
	l.Truncator = "…"
	return l
}

// avatar is the coloured initial in front of a profile.
func (a *App) avatar(gtx layout.Context, name string, size unit.Dp) layout.Dimensions {
	px := gtx.Dp(size)
	tint := a.col.nick(name)
	letter := "?"
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letter = strings.ToUpper(string(r))
			break
		}
	}
	fillRound(gtx, mix(a.col.Bg, tint, .16), image.Pt(px, px), px*9/34)
	fs := float32(size) * 0.38
	m := op.Record(gtx.Ops)
	d := a.bold(fs, tint, letter).Layout(layout.Context{Ops: gtx.Ops, Metric: gtx.Metric, Constraints: layout.Constraints{Max: image.Pt(px, px)}, Source: gtx.Source, Now: gtx.Now, Locale: gtx.Locale})
	call := m.Stop()
	st := op.Offset(image.Pt((px-d.Size.X)/2, (px-d.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(px, px)}
}

// stateLabel is a dot and a word in the colour of the state.
func (a *App) stateLabel(gtx layout.Context, text string, t tone, size float32) layout.Dimensions {
	col := a.toneColor(t)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := gtx.Dp(8)
			fillRound(gtx, col, image.Pt(d, d), d/2)
			return layout.Dimensions{Size: image.Pt(d, d)}
		}),
		layout.Rigid(spacer(6, 0)),
		layout.Rigid(oneLine(a.sans(size, col, text)).Layout),
	)
}

func (a *App) connRowView(gtx layout.Context, r connRow) layout.Dimensions {
	c := &a.connect
	btn := c.rowBtn(r.id)
	selected := r.id == c.sel
	label, t := connState(r.phase, r.paused)
	if r.n == nil {
		label, t = "New", toneIdle
	}
	k := connKinds[kindOf(r.p)]
	sub := r.p.Nick + " @ " + profileHost(r.p)
	if profileHost(r.p) == "" {
		sub = "no server yet"
	}
	return layout.Inset{Left: 8, Right: 8, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.connRowBody(gtx, r, selected, btn.Hovered(), k.tag, sub, label, t)
		})
	})
}

// kindTag is the small bordered word after a profile's name.
func (a *App) kindTag(gtx layout.Context, tag string) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := layout.Inset{Left: 6, Right: 6, Top: 1, Bottom: 1}.Layout(gtx, oneLine(a.sans(10, a.col.Muted, tag)).Layout)
	call := m.Stop()
	strokeRound(gtx, mix(a.col.Bg, a.col.Fg, .22), d.Size, gtx.Dp(6), gtx.Dp(1))
	call.Add(gtx.Ops)
	return d
}

func (a *App) connRowBody(gtx layout.Context, r connRow, selected, hovered bool, tag, sub, label string, t tone) layout.Dimensions {
	content := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.avatar(gtx, r.p.Name, 34) }),
				layout.Rigid(spacer(10, 0)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, ellipsize(a.bold(14, a.col.Fg, r.p.Name)).Layout),
								layout.Rigid(spacer(6, 0)),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if a.connect.narrow {
										return layout.Dimensions{}
									}
									return a.kindTag(gtx, tag)
								}),
							)
						}),
						layout.Rigid(spacer(0, 2)),
						layout.Rigid(ellipsize(a.mono(11, a.col.Muted, sub)).Layout),
					)
				}),
				layout.Rigid(spacer(8, 0)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.stateLabel(gtx, label, t, 12) }),
			)
		})
	}
	switch {
	case selected:
		m := op.Record(gtx.Ops)
		d := content(gtx)
		call := m.Stop()
		fillRound(gtx, a.connLit(), d.Size, gtx.Dp(10))
		strokeRound(gtx, mix(a.col.Bg, a.col.Accent, .45), d.Size, gtx.Dp(10), gtx.Dp(1))
		call.Add(gtx.Ops)
		return d
	case hovered:
		return background(gtx, a.col.Hover, 10, content)
	}
	return content(gtx)
}

// ---- editor ----------------------------------------------------------------

// agoText says how long ago something was, roughly.
func agoText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// connStatus is the line under the profile's name.
func (a *App) connStatus(r connRow) (string, tone) {
	n := r.n
	if n == nil {
		return "Not saved yet · enter a name and a server", toneIdle
	}
	switch {
	case r.phase == session.PhaseConnected:
		parts := []string{"Connected"}
		if k := kindOf(n.edited()); k == 1 || k == 2 || k == 3 {
			if kids := len(a.mgr.Children(n.Network)); kids > 0 {
				parts = append(parts, plural(kids, "network", "networks"))
			}
		} else {
			snap := a.snapshot(n)
			parts = append(parts, plural(snap.Channels, "channel", "channels"))
			if snap.Latency != "" && snap.Latency != "—" {
				parts = append(parts, snap.Latency)
			}
		}
		return strings.Join(parts, " · "), toneOK
	case r.phase == session.PhaseConnecting:
		return "Connecting…", toneWarn
	case r.phase == session.PhaseReconnecting:
		text := "Reconnecting"
		if left := time.Until(n.RetryAt); left > 0 {
			text = fmt.Sprintf("Reconnecting in %d s", int((left + time.Second - 1).Seconds()))
		}
		if at := n.Retry.Attempts; at > 0 {
			text += fmt.Sprintf(" · attempt %d", at)
		}
		return text, toneWarn
	case r.paused:
		text := "Retry paused"
		if at := n.Retry.Attempts; at > 0 {
			text += fmt.Sprintf(" · attempt %d", at)
		}
		return text, toneWarn
	}
	if at := n.Diag.OfflineSince(); !at.IsZero() {
		return "Offline · disconnected " + agoText(time.Since(at)), toneIdle
	}
	return "Offline", toneIdle
}

func (a *App) connEditor(gtx layout.Context) layout.Dimensions {
	c := &a.connect
	r, ok := a.selRow()
	if !ok {
		return layout.Center.Layout(gtx, a.sans(14, a.col.Muted, "Select a connection, or create one.").Layout)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.connHeader(gtx, r) }),
		layout.Rigid(a.connTabs),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			items := a.tabItems(r)
			c.body.Axis = layout.Vertical
			return material.List(a.th, &c.body).Layout(gtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
				in := layout.Inset{Left: 28, Right: 28, Bottom: 16}
				if i == 0 {
					in.Top = 22
				}
				if i == len(items)-1 {
					in.Bottom = 24
				}
				return in.Layout(gtx, items[i])
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.connFooter(gtx, r) }),
	)
}

func (a *App) connHeader(gtx layout.Context, r connRow) layout.Dimensions {
	c := &a.connect
	name := r.p.Name
	if name == "" {
		name = "New connection"
	}
	status, t := a.connStatus(r)
	prim, sec, extra := actionsFor(r.phase, r.paused, r.n == nil)
	btn := func(b *widget.Clickable, act connAction, primary bool) layout.FlexChild {
		if act == actNone {
			return layout.Rigid(spacer(0, 0))
		}
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, a.button(b, act.label(), primary))
		})
	}
	title := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.avatar(gtx, name, 48) }),
		layout.Rigid(spacer(14, 0)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(ellipsize(a.bold(20, a.col.Fg, name)).Layout),
				layout.Rigid(spacer(0, 4)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.stateLabel(gtx, status, t, 13) }),
			)
		}),
	}
	actions := []layout.FlexChild{btn(&c.extra, extra, false), btn(&c.secondary, sec, false), btn(&c.primary, prim, true)}
	return layout.Inset{Left: 28, Right: 28, Top: 22}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		row := layout.Flex{Alignment: layout.Middle}
		if gtx.Constraints.Max.X >= gtx.Dp(440) {
			return row.Layout(gtx, append(title, actions...)...)
		}
		// Too narrow for the name and the buttons side by side.
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.Layout(gtx, title...) }),
			layout.Rigid(spacer(0, 10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return rightAlign(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx, actions...)
				})
			}),
		)
	})
}

// connTabs is the row of tabs, which scrolls sideways in a narrow window.
func (a *App) connTabs(gtx layout.Context) layout.Dimensions {
	c := &a.connect
	bad := map[int]bool{}
	for _, e := range c.errList {
		if r, ok := a.selRow(); ok {
			for _, s := range shownErrs([]formErr{e}, r.n == nil) {
				bad[s.tab] = true
			}
		}
	}
	return layout.Inset{Left: 28, Right: 28, Top: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := c.tabList.List.Layout(gtx, tabCount, func(gtx layout.Context, i int) layout.Dimensions {
			return c.tabBtns[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				fg := a.col.Muted
				if c.tab == i {
					fg = a.col.Fg
				} else if c.tabBtns[i].Hovered() {
					fg = mix(a.col.Muted, a.col.Fg, .5)
				}
				label := tabNames[i]
				m2 := op.Record(gtx.Ops)
				td := layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(oneLine(a.sans(13, fg, label)).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !bad[i] {
								return layout.Dimensions{}
							}
							d := gtx.Dp(7)
							return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								fillRound(gtx, a.col.ANSI[1], image.Pt(d, d), d/2)
								return layout.Dimensions{Size: image.Pt(d, d)}
							})
						}),
					)
				})
				call := m2.Stop()
				call.Add(gtx.Ops)
				if c.tab == i {
					off := op.Offset(image.Pt(0, td.Size.Y-gtx.Dp(2))).Push(gtx.Ops)
					fill(gtx, a.col.Accent, image.Pt(td.Size.X, gtx.Dp(2)))
					off.Pop()
				}
				return td
			})
		})
		call := m.Stop()
		call.Add(gtx.Ops)
		off := op.Offset(image.Pt(0, d.Size.Y-1)).Push(gtx.Ops)
		// the rule under the tabs, behind the active tab's underline
		fill(gtx, a.col.Border, image.Pt(gtx.Constraints.Max.X, 1))
		off.Pop()
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}
	})
}

// connFooter is the strip under the editor: delete on the left, the save
// state on the right.
func (a *App) connFooter(gtx layout.Context, r connRow) layout.Dimensions {
	c := &a.connect
	danger := a.col.ANSI[1]
	text, col := a.saveStatus(r)
	return layout.Inset{Left: 28, Right: 28, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if c.confirmDelete {
					name := r.p.Name
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(a.sans(13, danger, "Delete “"+name+"”?").Layout),
						layout.Rigid(spacer(10, 0)),
						layout.Rigid(a.dangerButton(&c.delYes, "Delete", true)),
						layout.Rigid(spacer(8, 0)),
						layout.Rigid(a.button(&c.delNo, "Keep", false)),
					)
				}
				label := "Delete profile"
				if r.n == nil {
					label = "Discard"
				}
				return a.dangerButton(&c.delBtn, label, false)(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, ellipsize(a.sans(12, col, text)).Layout)
			}),
		)
	})
}

// saveStatus is the text on the right of the footer and its colour.
func (a *App) saveStatus(r connRow) (string, color.NRGBA) {
	c := &a.connect
	switch {
	case c.saveErr != "":
		return c.saveErr, a.col.ANSI[1]
	case c.unlock != nil:
		return "Saved passwords are locked. Unlock them in the Login tab to save.", a.col.ANSI[3]
	}
	if len(shownErrs(c.errList, r.n == nil)) > 0 {
		return "Not saved. Fix the marked fields.", a.col.ANSI[1]
	}
	if r.n == nil {
		return "Enter a name and a server to save this connection.", a.col.Muted
	}
	if c.dirty {
		return "Saving…", a.col.Muted
	}
	return "Changes save as you type", a.col.Muted
}

func (a *App) dangerButton(c *widget.Clickable, label string, filled bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			col := a.col.ANSI[1]
			bg, fg := color.NRGBA{}, col
			if filled {
				bg, fg = col, a.col.Bg
			} else if c.Hovered() {
				bg = mix(a.col.Bg, col, .14)
			}
			return background(gtx, bg, 16, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 7, Bottom: 7}.Layout(gtx, a.bold(13, fg, label).Layout)
			})
		})
	}
}

// ---- form pieces -------------------------------------------------------------

// errText is the message under a field, if it has one.
func (a *App) errText(key string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		msg := a.connect.errs[key]
		if msg == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 5}.Layout(gtx, a.sans(12, a.col.ANSI[1], msg).Layout)
	}
}

// lf is a field with its label above and its error below.
func (a *App) lf(label, key string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.sans(12, a.col.Muted, label).Layout),
			layout.Rigid(spacer(0, 6)),
			layout.Rigid(w),
			layout.Rigid(a.errText(key)),
		)
	}
}

// cols puts two widgets side by side, or one above the other when narrow.
func (a *App) cols(l, r layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X < gtx.Dp(440) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(l), layout.Rigid(spacer(0, 14)), layout.Rigid(r))
		}
		return layout.Flex{}.Layout(gtx,
			layout.Flexed(1, l), layout.Rigid(spacer(18, 0)), layout.Flexed(1, r))
	}
}

// card draws its rows on a raised, bordered background.
func (a *App) card(rows ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		d := layout.Inset{Left: 16, Right: 16, Top: 14, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(rows)*2)
			for i, r := range rows {
				if i > 0 {
					children = append(children, layout.Rigid(spacer(0, 10)))
				}
				children = append(children, layout.Rigid(r))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
		call := m.Stop()
		fillRound(gtx, mix(a.col.Bg, a.col.Panel, 1), d.Size, gtx.Dp(10))
		call.Add(gtx.Ops)
		strokeRound(gtx, a.col.Border, d.Size, gtx.Dp(10), gtx.Dp(1))
		return d
	}
}

func (a *App) note(text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return a.sans(12, a.col.Muted, text).Layout(gtx) }
}

// chips is a row of choices; the chosen one is lit.
func (a *App) chips(btns []widget.Clickable, labels []string, sel int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		items := make([]layout.Widget, len(labels))
		for i, l := range labels {
			i, l := i, l
			items[i] = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return btns[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						fg := a.col.Muted
						inner := func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12, Right: 12, Top: 7, Bottom: 7}.Layout(gtx, a.sans(13, fg, l).Layout)
						}
						if sel == i {
							fg = a.col.Accent
							return background(gtx, a.connLit(), 8, inner)
						}
						m := op.Record(gtx.Ops)
						d := inner(gtx)
						call := m.Stop()
						if btns[i].Hovered() {
							fillRound(gtx, a.col.Hover, d.Size, gtx.Dp(8))
						}
						strokeRound(gtx, mix(a.col.Bg, a.col.Fg, .22), d.Size, gtx.Dp(8), gtx.Dp(1))
						call.Add(gtx.Ops)
						return d
					})
				})
			}
		}
		return flow(gtx, items)
	}
}

// area is a multi-line field of a fixed height.
func (a *App) area(e *widget.Editor, hint string, h unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		a.stop(e)
		return background(gtx, mix(a.col.Bg, a.col.Fg, .07), 8, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(h)
			return layout.Inset{Left: 10, Right: 10, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(h) - gtx.Dp(14)
				ed := material.Editor(a.th, e, hint)
				ed.Font.Typeface = monoTypeface
				ed.TextSize = 13
				ed.Color, ed.HintColor, ed.SelectionColor = a.col.Fg, a.col.Muted, a.col.Lit
				return ed.Layout(gtx)
			})
		})
	}
}

// ---- tabs ----------------------------------------------------------------------

func (a *App) tabItems(r connRow) []layout.Widget {
	switch a.connect.tab {
	case tabLogin:
		return a.loginItems(r)
	case tabChannels:
		return a.channelItems(r)
	case tabSSH:
		return a.sshItems(r)
	case tabAdvanced:
		return a.advancedItems(r)
	}
	return a.generalItems(r)
}

// liveNote says why an edit does not show yet, for a connection in use.
func (a *App) liveNote(r connRow) layout.Widget {
	if !r.active() {
		return nil
	}
	return a.note("This connection is running. Changes here are saved now and apply the next time it connects.")
}

func (a *App) generalItems(r connRow) []layout.Widget {
	f := &a.connect.form
	labels := make([]string, len(connKinds))
	for i, k := range connKinds {
		labels[i] = k.label
	}
	serverLabel, serverHint := "Server", "irc.libera.chat"
	if f.relay() {
		serverLabel, serverHint = "Relay URL", "wss://host:9001/api"
	}
	server := a.lf(serverLabel, "server", a.field(&f.server, serverHint))
	tlsBox := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 22, Left: 14}.Layout(gtx, a.check(&f.tls, "TLS"))
	}
	var serverRow layout.Widget
	if f.relay() {
		serverRow = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx, layout.Flexed(1, server), layout.Rigid(tlsBox))
		}
	} else {
		serverRow = func(gtx layout.Context) layout.Dimensions {
			a.stop(&f.server) // the port is drawn first, Tab goes server, then port
			a.stop(&f.port)
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, server),
				layout.Rigid(spacer(14, 0)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fixedWidth(gtx, gtx.Dp(104), a.lf("Port", "port", a.field(&f.port, defaultPort(f.tls.Value))))
				}),
				layout.Rigid(tlsBox),
			)
		}
	}
	items := []layout.Widget{
		a.lf("Type", "", a.chips(f.kindChips[:], labels, f.kind)),
		a.cols(a.lf("Name", "name", a.field(&f.name, "Network name")), a.lf("Nickname", "nick", a.field(&f.nick, "nickname"))),
		serverRow,
		a.card(a.check(&f.onStart, "Connect when Irkki starts"), a.check(&f.reconnect, "Reconnect after the connection drops")),
	}
	if n := a.liveNote(r); n != nil {
		items = append(items, n)
	}
	return items
}

func (a *App) loginItems(r connRow) []layout.Widget {
	c := &a.connect
	f := &c.form
	store := a.storeName()
	hint := "optional"
	if r.p.RememberPassword {
		hint = "saved · leave blank to reuse"
	}
	var items []layout.Widget
	switch {
	case f.kind == 3:
		items = append(items,
			a.note("A WeeChat relay is reached with its relay password. If the relay asks for a one-time code (TOTP), Irkki asks for it each time you connect."),
			a.lf("Relay password", "pass", a.field(&f.pass, hintIf(r.p.RememberPassword, hint, "required"))),
		)
	case f.kind == 4:
		items = append(items,
			a.note("Create an API token in your Injected account settings."),
			a.lf("API token", "pass", a.field(&f.pass, hintIf(r.p.RememberPassword, hint, "required"))),
		)
	case f.kind == 1 || f.kind == 2:
		items = append(items,
			a.note("Use your bouncer account. Leave /network off the username; Irkki lists the bouncer's networks itself."),
			a.cols(a.lf("Bouncer username", "sasl", a.field(&f.sasl, "username")), a.lf("Bouncer password", "pass", a.field(&f.pass, hintIf(r.p.RememberPassword, hint, "required")))),
		)
	default:
		items = append(items,
			a.note("With an account, Irkki signs in over SASL before it joins anything. If the login fails the connection stops."),
			a.cols(a.lf("Account username", "sasl", a.field(&f.sasl, "SASL account (optional)")), a.lf("Account password", "pass", a.field(&f.pass, hint))),
		)
	}
	items = append(items, a.check(&f.remember, "Save the password in the "+store))
	if c.unlock != nil {
		items = append(items, a.card(
			a.sans(13, a.col.ANSI[3], "Your saved passwords are locked, so this change is not saved yet.").Layout,
			a.button(&c.unlockBtn, "Unlock saved passwords", true),
		))
	}
	if n := a.liveNote(r); n != nil {
		items = append(items, n)
	}
	return items
}

func hintIf(cond bool, yes, no string) string {
	if cond {
		return yes
	}
	return no
}

func (a *App) channelItems(r connRow) []layout.Widget {
	f := &a.connect.form
	var items []layout.Widget
	if !f.relay() {
		items = append(items,
			a.lf("Autojoin channels", "channels", a.area(&f.channels, "#channel\n#another", 120)),
			a.note(hintIf(f.kind == 0, "One channel per line, up to 20. They are joined each time this connection registers.",
				"One channel per line, up to 20. These are joined on the bouncer's own connection; each network keeps its channels on the bouncer.")),
		)
	} else {
		items = append(items, a.note("A relay joins and lists its own channels, so there is nothing to autojoin here."))
	}
	if k := f.kind; k == 1 || k == 2 || k == 3 {
		items = append(items, a.networksList(r))
	}
	return items
}

// networksList shows the networks a bouncer or relay serves, with the state
// of each.
func (a *App) networksList(r connRow) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var kids []*network
		if r.n != nil {
			for _, k := range a.mgr.Children(r.n.Network) {
				kids = append(kids, a.netOf(k))
			}
		}
		rows := []layout.FlexChild{layout.Rigid(a.bold(13, a.col.Fg, "Networks").Layout), layout.Rigid(spacer(0, 8))}
		if len(kids) == 0 {
			msg := "Connect to list the networks this account serves."
			if r.phase == session.PhaseConnected {
				msg = "No networks yet. They appear here as the server reports them."
			}
			rows = append(rows, layout.Rigid(a.note(msg)))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}
		for _, k := range kids {
			k := k
			state, t := connState(k.Phase(), false)
			if k.Parent != nil && !k.Ready {
				state, t = "Offline", toneIdle
				if k.UpstreamState != "" && !strings.EqualFold(k.UpstreamState, "disconnected") {
					state, t = strings.ToUpper(k.UpstreamState[:1])+k.UpstreamState[1:], toneWarn
				}
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, a.card(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.avatar(gtx, k.Label(), 26) }),
						layout.Rigid(spacer(10, 0)),
						layout.Flexed(1, ellipsize(a.sans(13, a.col.Fg, k.Label())).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.stateLabel(gtx, state, t, 12) }),
					)
				}))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}

func (a *App) sshItems(r connRow) []layout.Widget {
	c := &a.connect
	f := &c.form.tr
	mode := func() []string {
		out := make([]string, len(sshModes))
		for i, m := range sshModes {
			out[i] = m.label
		}
		return out
	}()
	secretHint := "password or key passphrase, optional"
	if r.p.RememberSSH {
		secretHint = "saved · leave blank to reuse"
	}
	items := []layout.Widget{
		a.check(&f.ssh, "Connect through SSH"),
		a.cols(a.lf("SSH host / alias", "ssh", a.field(&f.host, "user@host or SSH config alias")), a.lf("SSH port", "", a.field(&f.port, "SSH config or 22"))),
		a.lf("Authentication", "", a.chips(f.modeChips[:], mode, f.mode)),
		a.cols(a.lf("Private key file", "", a.field(&f.key, "~/.ssh/id_ed25519")), a.lf("SSH secret", "", a.field(&f.secret, secretHint))),
		a.check(&f.remember, "Save the SSH secret in the "+a.storeName()),
		a.lf("Known hosts file", "", a.field(&f.known, "optional")),
		func(gtx layout.Context) layout.Dimensions {
			if f.testBtn.Clicked(gtx) {
				a.testTunnel()
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.button(&f.testBtn, "Test tunnel", false)),
				layout.Rigid(spacer(12, 0)),
				layout.Flexed(1, a.sans(12, a.col.Muted, f.testMsg).Layout),
			)
		},
		a.note("OpenSSH must already trust the server's host key. Turn on TLS in the General tab to encrypt and verify the destination."),
		func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) },
		a.cols(a.lf("Trusted CA file", "", a.field(&f.ca, "PEM file, optional")), a.lf("TLS server name", "", a.field(&f.tlsName, "optional, when it differs from the host"))),
	}
	if n := a.liveNote(r); n != nil {
		items = append(items, n)
	}
	return items
}

func (a *App) advancedItems(r connRow) []layout.Widget {
	c := &a.connect
	f := &c.form.tr
	label := "Delete profile"
	if r.n == nil {
		label = "Discard"
	}
	return []layout.Widget{
		a.lf("Connect from", "bind", a.field(&f.bind, "local IP or interface, blank = system choice")),
		a.note("Pick the local address Irkki connects from, such as 203.0.113.5 or eth1. Through an SSH tunnel it is the address used to reach the SSH host."),
		a.lf("Profile ID", "", func(gtx layout.Context) layout.Dimensions {
			return a.mono(12, a.col.Muted, r.id).Layout(gtx)
		}),
		a.card(
			a.bold(13, a.col.Fg, label).Layout,
			a.note("Removes the saved profile from config.toml. Saved passwords for it stay in the credential store. A connection that is in use has to be disconnected first."),
			a.dangerButton(&c.advDel, label, false),
		),
	}
}
