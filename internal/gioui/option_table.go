//go:build cgo && !ci

package gioui

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/rnocx/irkki/internal/relay"
)

type optionControls struct {
	name, reset widget.Clickable
	check       widget.Bool
	value       widget.Editor
}

func (c *optionControls) set(r relay.OptionRow) {
	c.check.Value = r.Draft == "on"
	c.value.SingleLine = true
	c.value.SetText(r.Draft)
}

type optionWindow struct {
	rows         relay.OptionTable
	controls     map[int]*optionControls
	drawn        []int
	filter       *widget.Editor
	modified     widget.Bool
	list         widget.List
	query        string
	onlyModified bool
	selected     int
	busy         bool
	status       string
	apply        *dlgAction
}

func (a *App) optionTable(root *network, query string) {
	if root == nil {
		return
	}
	s, id, gen := root.Relay, root.WeeChatBufferID("Server"), root.Gen
	if id <= 0 && a.sel.net != nil {
		id = a.sel.net.WeeChatBufferID(a.sel.name)
	}
	if s == nil || id <= 0 {
		a.localNotice("Wait for a WeeChat buffer.")
		return
	}
	w, d := a.openOptionWindow(root.Label(), query)
	valid := func() bool {
		if a.dlg != d {
			return false
		}
		if root.Gen != gen || root.Relay != s {
			w.status = "Connection changed. Reopen settings."
			return false
		}
		return true
	}
	w.apply.run = func() {
		if !valid() || w.busy || w.rows.Pending() == 0 {
			return
		}
		w.busy = true
		w.status = "Applying changes…"
		w.apply.disabled = true
		d.actions[0].disabled = true
		rows := w.rows
		go func() {
			updated, err := rows.Apply(s, id)
			a.update(func() {
				w.busy = false
				d.actions[0].disabled = false
				if !valid() {
					return
				}
				for i, r := range updated {
					if r.Draft != w.rows[i].Draft && w.controls[i] != nil {
						w.controls[i].set(r)
					}
				}
				w.rows = updated
				if err != nil {
					w.status = err.Error()
					return
				}
				w.status = "Changes verified in WeeChat."
			})
		}()
	}
	go func() {
		rows, msg := relay.LoadOptionTable(s, id)
		a.update(func() {
			if !valid() {
				return
			}
			w.rows, w.status = rows, msg
		})
	}()
}

func (w *optionWindow) layout(gtx layout.Context, a *App) layout.Dimensions {
	gtx.Constraints.Max.Y = max(0, min(gtx.Dp(520), gtx.Constraints.Max.Y-gtx.Dp(48)))
	if w.busy {
		gtx = gtx.Disabled()
	}
	changed := w.modified.Update(gtx)
	query := w.filter.Text()
	if query != w.query || changed || w.onlyModified != w.modified.Value {
		w.query, w.onlyModified = query, w.modified.Value
		w.list.Position = layout.Position{}
		w.selected = -1
	}
	visible := make([]int, 0, len(w.rows))
	// Only widgets drawn in the last frame can have events.
	for _, i := range w.drawn {
		r, c := &w.rows[i], w.controls[i]
		if c.name.Clicked(gtx) {
			w.selected = i
		}
		if !w.busy && !r.ReadOnly {
			before := r.Draft
			switch {
			case c.reset.Clicked(gtx) && r.HasDefault():
				r.Draft = r.DefaultText()
				c.set(*r)
			case r.Type == "boolean":
				if c.check.Update(gtx) {
					r.Draft = "off"
					if c.check.Value {
						r.Draft = "on"
					}
				}
			default:
				for {
					if _, ok := c.value.Update(gtx); !ok {
						break
					}
				}
				r.Draft = c.value.Text()
			}
			if before != r.Draft {
				w.status = ""
			}
			if gtx.Focused(&c.value) || before != r.Draft {
				w.selected = i
			}
		}
	}
	w.drawn = w.drawn[:0]
	for i, r := range w.rows {
		if r.Matches(query, w.modified.Value) {
			visible = append(visible, i)
		}
	}
	pending := w.rows.Pending()
	w.apply.disabled = w.busy || pending == 0
	if len(visible) > 0 && (w.selected < 0 || !w.rows[w.selected].Matches(query, w.modified.Value)) {
		w.selected = visible[0]
	}
	info := ""
	if len(w.rows) > 0 {
		info = "No matching options."
	}
	if len(visible) > 0 {
		info = w.rows[w.selected].Detail()
	}
	status := w.status
	if status == "" {
		status = fmt.Sprintf("%d options · %d pending · Changes affect all connected clients", len(visible), pending)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.check(&w.modified, "Modified only")),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X -= min(gtx.Constraints.Max.X, gtx.Dp(12))
			return w.row(gtx, a, -1)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return a.list(gtx, &w.list, len(visible), func(gtx layout.Context, j int) layout.Dimensions {
				return w.row(gtx, a, visible[j])
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := a.sans(13, a.col.Fg, info)
			label.MaxLines = 2
			return layout.Inset{Top: 8, Bottom: 6}.Layout(gtx, label.Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 10}.Layout(gtx, oneLine(a.sans(13, a.col.Muted, status)).Layout)
		}),
	)
}

func (w *optionWindow) row(gtx layout.Context, a *App, i int) layout.Dimensions {
	header := func(s string) layout.Widget { return oneLine(a.bold(13, a.col.Muted, s)).Layout }
	name, kind, value, def := header("Option"), header("Type"), header("Value"), header("Default")
	reset := spacer(0, 0)
	bg := a.col.Dialog
	if i >= 0 {
		c, r := w.controls[i], w.rows[i]
		if c == nil {
			c = new(optionControls)
			c.set(r)
			w.controls[i] = c
		}
		w.drawn = append(w.drawn, i)
		if i == w.selected || c.name.Hovered() {
			bg = a.col.Hover
		}
		color := a.col.Fg
		label := r.Name
		if r.Modified() {
			color = a.col.Accent
		}
		if r.Pending() {
			label = "• " + label
			color = a.col.ANSI[3]
		}
		name = func(gtx layout.Context) layout.Dimensions {
			return a.clickable(gtx, &c.name, 4, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, oneLine(a.mono(13, color, label)).Layout)
			})
		}
		kind = oneLine(a.sans(12, a.col.Muted, r.Type)).Layout
		def = oneLine(a.mono(12, a.col.Muted, r.DefaultText())).Layout
		value = a.field(&c.value, "")
		if r.Type == "boolean" {
			value = a.check(&c.check, r.Draft)
		}
		if r.ReadOnly {
			value = oneLine(a.mono(12, a.col.Muted, r.Draft)).Layout
		}
		if !r.ReadOnly && r.HasDefault() && r.Draft != r.DefaultText() {
			reset = func(gtx layout.Context) layout.Dimensions {
				return a.clickable(gtx, &c.reset, 4, oneLine(a.bold(12, a.col.Accent, "Reset")).Layout)
			}
		}
	}
	return background(gtx, bg, 5, func(gtx layout.Context) layout.Dimensions {
		columns := []layout.FlexChild{layout.Flexed(.48, name)}
		if gtx.Constraints.Max.X >= gtx.Dp(560) {
			columns = append(columns, layout.Flexed(.11, kind))
		}
		columns = append(columns, layout.Flexed(.25, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 10}.Layout(gtx, value)
		}))
		if gtx.Constraints.Max.X >= gtx.Dp(660) {
			columns = append(columns, layout.Flexed(.16, def))
		}
		columns = append(columns, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(48))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.W.Layout(gtx, reset)
		}))
		return layout.Inset{Top: 3, Bottom: 3, Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, columns...)
		})
	})
}

func (a *App) openOptionWindow(label, query string) (*optionWindow, *dialogState) {
	search := textRow("Filter", "Filter options…", false, query)
	search.ed.Submit = false
	w := &optionWindow{controls: make(map[int]*optionControls), filter: search.ed, status: "Reading WeeChat options…", selected: -1,
		apply: &dlgAction{label: "Apply changes", primary: true, disabled: true}}
	w.list.Axis = layout.Vertical
	d := &dialogState{title: "WeeChat settings · " + label, width: 960,
		rows: []*dlgRow{search}, actions: []*dlgAction{{label: "Cancel", run: a.closeDialog}, w.apply}}
	d.extra = func(gtx layout.Context) layout.Dimensions { return w.layout(gtx, a) }
	a.openDialog(d)
	return w, d
}
