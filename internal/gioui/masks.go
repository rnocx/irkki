//go:build cgo && !ci

package gioui

import (
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/rnocx/irkki/internal/core"
)

func (a *App) openMasks(n *network, channel string) {
	if n == nil || !n.Ready || n.Client == nil || !isChannel(channel) {
		a.localNotice("Select a connected channel first.")
		return
	}
	if n.InjectedReadOnly() {
		a.localNotice("Injected requires send access for MODE queries.")
		return
	}
	gen := n.Gen
	kind := &dlgRow{label: "List", choices: core.MaskKinds}
	filter := textRow("Search", "Mask or setter", false, "")
	mask := textRow("Mask", "Select a row or enter a mask", false, "")
	d := &dialogState{title: "Channel management · " + channel + " · " + n.Label(), width: 700, rows: []*dlgRow{kind, filter, mask}}
	var list *core.MaskList
	var rows widget.List
	rows.Axis = layout.Vertical
	load := func(op string) {
		if !n.Ready || n.Gen != gen || n.Client == nil {
			d.err = "Connection changed. Reopen channel management."
			return
		}
		current := core.NewMaskList(channel, kind.sel)
		request, err := current.Request(op, mask.ed.Text())
		if err != nil {
			d.err = err.Error()
			return
		}
		d.err = ""
		list, n.Masks = current, current
		rows.Position = layout.Position{}
		mask.ed.SetText("")
		client := n.Client
		go func() {
			if err := request(client.Tool); err != nil {
				a.update(func() {
					if n.Masks == current {
						current.Finish(err.Error())
					}
				})
			}
		}()
		a.mgr.After(30*time.Second, func() {
			if n.Masks == current && current.Loading {
				current.Finish("No list reply. Check channel permissions and refresh.")
			}
		})
	}
	kind.onPick = func(int) { filter.ed.SetText(""); load("") }
	close := func() {
		if n.Masks == list {
			n.Masks = nil
		}
	}
	d.onClose = close
	refresh := &dlgAction{label: "Refresh", run: func() { load("") }}
	add := &dlgAction{label: "Add", run: func() { load("+") }}
	remove := &dlgAction{label: "Remove", run: func() { load("-") }}
	d.actions = []*dlgAction{{label: "Close", run: func() { close(); a.closeDialog() }}, refresh, add, remove}
	d.refresh = func() {
		offline := n.Gen != gen || !n.Ready || n.Client == nil
		if offline {
			d.err = "Connection changed. Reopen channel management."
		}
		refresh.disabled = offline || list == nil || list.Loading
		add.disabled = refresh.disabled || strings.TrimSpace(mask.ed.Text()) == ""
		remove.disabled = add.disabled
		if list != nil {
			d.paras = []string{list.Status()}
		}
	}
	last := ""
	d.extra = func(gtx layout.Context) layout.Dimensions {
		if list == nil {
			return layout.Dimensions{}
		}
		query := filter.ed.Text()
		if last != query {
			last = query
			rows.Position = layout.Position{}
		}
		entries := list.Filter(query)
		if len(entries) == 0 && query != "" {
			return a.note("No matching masks")(gtx)
		}
		gtx.Constraints.Max.Y = min(gtx.Dp(190), max(0, gtx.Constraints.Max.Y-gtx.Dp(76)))
		return a.list(gtx, &rows, len(entries), func(gtx layout.Context, i int) layout.Dimensions {
			e := entries[i]
			btn := a.click("mask:" + list.Mode + ":" + e.Mask)
			if btn.Clicked(gtx) {
				mask.ed.SetText(e.Mask)
			}
			return a.clickable(gtx, btn, 4, func(gtx layout.Context) layout.Dimensions {
				color := a.col.Fg
				if btn.Hovered() || mask.ed.Text() == e.Mask {
					color = a.col.Accent
				}
				return layout.UniformInset(5).Layout(gtx, a.mono(13, color, e.String()).Layout)
			})
		})
	}
	a.openDialog(d)
	load("")
}
