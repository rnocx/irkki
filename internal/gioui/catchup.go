//go:build cgo && !ci

package gioui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
)

// Catch up reviews unread buffers and mentions together, in one list. Which
// channels count is chosen with the filter (/catchup filter); the choice lives
// in the shared [theme] table, so Classic and the desktop client agree.

const catchupView = "catchup" // the selection name of the Catch up view

type catchSettings struct {
	enabled  bool
	mode     string // "", "only" or "exclude"
	channels []core.CatchUpChannel
}

func (a *App) loadCatchUp(t core.ThemeSettings) {
	a.catchUp = catchSettings{t.CatchUp, t.CatchUpMode, t.CatchUpChannels}
}

// catchChannel is how a channel is named in the shared filter: the connection
// and the buffer.
func catchChannel(n *network, target string) core.CatchUpChannel {
	return core.CatchUpChannel{Profile: n.Profile.ID, Buffer: target}
}

// sameCatchChannel reports whether a saved choice is for ch, a channel of n.
func sameCatchChannel(n *network, saved, ch core.CatchUpChannel) bool {
	former := n.FormerID()
	return (saved.Profile == ch.Profile || former != "" && saved.Profile == former) && n.State.Roster.Same(saved.Buffer, ch.Buffer)
}

func (c catchSettings) includes(n *network, target string) bool {
	if target == "Server" {
		return false
	}
	if c.mode != "only" && c.mode != "exclude" {
		return true
	}
	ch := catchChannel(n, target)
	selected := isChannel(target) && slices.ContainsFunc(c.channels, func(o core.CatchUpChannel) bool {
		return sameCatchChannel(n, o, ch)
	})
	return selected == (c.mode == "only")
}

func (c catchSettings) unread(n *network, b *core.Buffer) bool {
	return b.Unread > 0 && c.includes(n, b.Name) && (!n.Muted(b.Name) || b.Highlights > 0)
}

// catchCount is how many buffers have something to catch up on.
func (a *App) catchCount() int {
	total := 0
	for _, n := range a.networks() {
		for _, name := range n.Buffers() {
			if !(a.merged() && n.IsHostWindow(name)) && a.catchUp.unread(n, n.State.Buffer(name)) {
				total++
			}
		}
	}
	return total
}

// catchRow is one line of the Catch up list.
type catchRow struct {
	net      *network
	buffer   string
	entry    core.Entry
	unread   int
	priority bool
	hasLine  bool
}

func (a *App) catchLabel(r catchRow) string {
	text := a.netLabel(r.net) + " / " + r.buffer
	if r.unread > 0 {
		text += fmt.Sprintf("  ·  %d unread", r.unread)
	}
	if r.priority {
		text += "  ·  highlight"
	}
	if r.hasLine {
		text += "  ·  " + r.entry.At.Local().Format("15:04")
	}
	return text
}

func (a *App) catchRows(tab int) []catchRow {
	var rows []catchRow
	for _, n := range a.networks() {
		for _, name := range n.Buffers() {
			b := n.State.Buffer(name)
			if a.merged() && n.IsHostWindow(name) || !a.catchUp.includes(n, name) {
				continue
			}
			switch tab {
			case 0: // unread buffers
				if !a.catchUp.unread(n, b) {
					continue
				}
				row := catchRow{net: n, buffer: name, unread: b.Unread, priority: b.Highlights > 0}
				for _, e := range b.Entries {
					if e.Unread && e.Kind == core.EventNone {
						row.entry, row.hasLine = e, true
						break
					}
				}
				rows = append(rows, row)
			default: // mentions, and private messages from others
				quiet := n.Quiet(name)
				for _, e := range b.Entries {
					if e.Kind != core.EventNone && quiet {
						continue
					}
					l := splitEntry(e)
					private := !isChannel(name) && l.Kind == lineChat && !n.State.Roster.Same(l.Nick, n.State.Nick)
					if e.Highlight || private {
						rows = append(rows, catchRow{net: n, buffer: name, entry: e, hasLine: true, priority: e.Highlight})
					}
				}
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].priority != rows[j].priority {
			return rows[i].priority
		}
		return rows[i].entry.At.After(rows[j].entry.At)
	})
	if len(rows) > 500 {
		rows = rows[:500]
	}
	return rows
}

func (a *App) layoutCatchUp(gtx layout.Context) layout.Dimensions {
	if !a.catchUp.enabled {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.sans(14, a.col.Muted, "Catch up is off. It lists unread buffers and mentions in one place.").Layout),
				layout.Rigid(spacer(0, 12)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if a.catchBtn.enable.Clicked(gtx) {
						a.openCatchFilter(true)
					}
					return a.button(&a.catchBtn.enable, "Turn on Catch up", true)(gtx)
				}),
			)
		})
	}
	tabs := []string{"Unread", "Mentions"}
	rows := a.catchRows(a.catchTab)
	return inset(18, 8, 12, 8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, len(tabs)+3)
				for i, name := range tabs {
					i, name := i, name
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						clicked, dims := a.chip(gtx, "catch:"+name, name, a.catchTab == i)
						if clicked {
							a.catchTab = i
						}
						return dims
					}))
				}
				children = append(children,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						clicked, dims := a.chip(gtx, "catch:saved", "Saved", false)
						if clicked {
							a.selectBuffer(nil, savedView)
						}
						return dims
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						clicked, dims := a.chip(gtx, "catch:filter", "Channels…", false)
						if clicked {
							a.openCatchFilter(false)
						}
						return dims
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }),
					layout.Rigid(a.sans(12, a.col.Muted, fmt.Sprintf("%d shown", len(rows))).Layout),
				)
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if len(rows) == 0 {
					msg := "Nothing unread. You are all caught up."
					if a.catchTab == 1 {
						msg = "No mentions or private messages."
					}
					return layout.Center.Layout(gtx, a.sans(14, a.col.Muted, msg).Layout)
				}
				a.catchList.Axis = layout.Vertical
				return a.list(gtx, &a.catchList, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
					return a.catchRowView(gtx, rows[i])
				})
			}),
		)
	})(gtx)
}

func (a *App) catchRowView(gtx layout.Context, r catchRow) layout.Dimensions {
	key := "catchrow:" + r.net.ID + "\x00" + r.buffer + "\x00" + rowKey(r.entry)
	btn := a.click(key)
	if btn.Clicked(gtx) {
		a.selectBuffer(r.net, r.buffer)
		return layout.Dimensions{}
	}
	line := "Open buffer to review activity"
	if r.hasLine {
		l := splitEntry(r.entry)
		line = stripFormatting(l.Body)
		if l.Kind == lineChat {
			line = "<" + l.Nick + "> " + line
		}
	}
	return a.clickable(gtx, btn, 6, func(gtx layout.Context) layout.Dimensions {
		bg := a.col.Bg
		bg.A = 0
		if btn.Hovered() {
			bg = a.col.Hover
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return background(gtx, bg, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				head := a.bold(13, a.col.Fg, a.catchLabel(r))
				if r.priority {
					head.Color = a.col.Accent
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(oneLine(head).Layout),
					layout.Rigid(oneLine(a.mono(chatSize, a.col.Muted, line)).Layout),
				)
			})
		})
	})
}

// openCatchFilter shows the Catch up settings dialog. enable pre-checks the
// enable box, for the "Turn on" button.
func (a *App) openCatchFilter(enable bool) {
	enabled := &dlgRow{check: new(widget.Bool), text: "Enable Catch up"}
	enabled.check.Value = a.catchUp.enabled || enable
	modes := []string{"", "only", "exclude"}
	mode := &dlgRow{label: "Show", choices: []string{"All conversations", "Only selected channels", "Exclude selected channels"}, sel: max(0, slices.Index(modes, a.catchUp.mode))}
	type option struct {
		ch  core.CatchUpChannel
		box *dlgRow
	}
	var options []option
	d := &dialogState{title: "Catch up channels", width: 560, scrollRows: true}
	d.rows = []*dlgRow{enabled, mode}
	add := func(ch core.CatchUpChannel, label string, on bool) {
		row := &dlgRow{check: new(widget.Bool), text: label}
		row.check.Value = on
		options = append(options, option{ch, row})
		d.rows = append(d.rows, row)
	}
	remaining := slices.Clone(a.catchUp.channels)
	for _, n := range a.networks() {
		for _, name := range n.Buffers() {
			if !isChannel(name) {
				continue
			}
			ch := catchChannel(n, name)
			match := func(o core.CatchUpChannel) bool {
				return sameCatchChannel(n, o, ch)
			}
			add(ch, a.netLabel(n)+" / "+name, slices.ContainsFunc(remaining, match))
			remaining = slices.DeleteFunc(remaining, match)
		}
	}
	for _, ch := range remaining {
		add(ch, ch.Profile+" / "+ch.Buffer+" (closed)", true)
	}
	d.paras = []string{"Only selected channels leaves out private messages. Filters never change Saved lines, alerts or the regular unread badges."}
	d.actions = []*dlgAction{
		{label: "Cancel", run: a.closeDialog},
		{label: "Save", primary: true, run: func() {
			var channels []core.CatchUpChannel
			for _, o := range options {
				if o.box.check.Value {
					channels = append(channels, o.ch)
				}
			}
			on, m := enabled.check.Value, modes[mode.sel]
			a.catchUp = catchSettings{on, m, channels}
			a.saveTheme(func(t *core.ThemeSettings) { t.CatchUp, t.CatchUpMode, t.CatchUpChannels = on, m, channels })
			a.closeDialog()
		}},
	}
	a.openDialog(d)
}

// catchupCommand handles /catchup [filter].
func (a *App) catchupCommand(fields []string) {
	if len(fields) > 0 && strings.EqualFold(fields[0], "filter") {
		a.openCatchFilter(false)
		return
	}
	if len(fields) > 0 {
		a.localNotice("Usage: /catchup [filter]")
		return
	}
	if !a.catchUp.enabled {
		a.openCatchFilter(true)
		return
	}
	a.selectBuffer(nil, catchupView)
}

type catchButtons struct{ enable widget.Clickable }
