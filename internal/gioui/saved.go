//go:build cgo && !ci

package gioui

import (
	"sort"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/core"
)

// Saved lines are bookmarks on chat lines, made by clicking a timestamp. Like
// the earlier desktop client they last for the session and refer to the lines
// themselves: a bookmark disappears with its line when scrollback is trimmed
// or the buffer closes, so no second copy of a message is kept. The key is the
// network, the folded buffer name and the line's own key.

const savedView = "saved" // the selection name of the Saved view

func savedKey(n *network, buffer string, e core.Entry) string {
	return n.ID + "\x00" + n.State.Roster.Fold(buffer) + "\x00" + rowKey(e)
}

func (a *App) isSaved(n *network, buffer string, e core.Entry) bool {
	_, ok := a.saved[savedKey(n, buffer, e)]
	return ok
}

// toggleSaved adds or removes a bookmark and says which in the footer.
func (a *App) toggleSaved(n *network, buffer string, e core.Entry) {
	k := savedKey(n, buffer, e)
	if _, ok := a.saved[k]; ok {
		delete(a.saved, k)
		a.setFlash("Removed from Saved")
		return
	}
	if a.saved == nil {
		a.saved = map[string]struct{}{}
	}
	a.saved[k] = struct{}{}
	a.setFlash("Message saved")
}

func (a *App) setFlash(s string) { a.flash, a.flashAt = s, time.Now() }

// savedRow is one bookmarked line.
type savedRow struct {
	net    *network
	buffer string
	entry  core.Entry
}

// savedRows lists the bookmarks that still have their line, newest first.
func (a *App) savedRows() []savedRow {
	if len(a.saved) == 0 {
		return nil
	}
	// Hashing every line of every buffer is too slow at large scrollback, so
	// only lines with the time of some bookmark are hashed.
	stamps := make(map[int64]struct{}, len(a.saved))
	for k := range a.saved {
		stamps[keyStamp(k[strings.LastIndexByte(k, 0)+1:])] = struct{}{}
	}
	var rows []savedRow
	for _, n := range a.networks() {
		for _, b := range n.State.Buffers {
			for _, e := range b.Entries {
				if _, maybe := stamps[stampKey(e)]; !maybe {
					continue
				}
				if a.isSaved(n, b.Name, e) {
					rows = append(rows, savedRow{n, b.Name, e})
				}
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].entry.At.After(rows[j].entry.At) })
	return rows
}

func (r savedRow) label() string {
	return r.net.Label() + " / " + r.buffer + "  ·  " + r.entry.At.Local().Format("Jan 2 15:04")
}

// jumpToLine opens a buffer and scrolls it to one line, selecting the line.
func (a *App) jumpToLine(n *network, buffer string, e core.Entry) {
	a.selectBuffer(n, buffer)
	n.view(buffer).jumpKey = rowKey(e)
}

// applyJump scrolls a buffer to its pending jump target, if it has one.
func (a *App) applyJump(v *bufView, b *core.Buffer, idx []int) {
	if v.jumpKey == "" {
		return
	}
	key := v.jumpKey
	v.jumpKey = ""
	for i, j := range idx {
		if rowKey(b.Entries[j]) != key {
			continue
		}
		v.list.Position.First = max(0, i-2)
		v.list.Position.Offset = 0
		v.list.Position.BeforeEnd = true
		v.list.ScrollToEnd = false
		s := v.rowSelection()
		s.anchor, s.head, s.active = key, key, true
		return
	}
	// The line may sit inside a folded join/part/quit run: open it and retry.
	for _, grp := range v.groups {
		for _, m := range grp.members {
			if rowKey(b.Entries[m]) == key && !v.groupOpen(grp, b) {
				v.toggleGroup(grp, b)
				v.jumpKey = key
				return
			}
		}
	}
	a.setFlash("That line is no longer in scrollback")
}

func (a *App) layoutSaved(gtx layout.Context) layout.Dimensions {
	rows := a.savedRows()
	return inset(18, 6, 12, 6, func(gtx layout.Context) layout.Dimensions {
		if len(rows) == 0 {
			return layout.Center.Layout(gtx, a.sans(14, a.col.Muted, "Click a timestamp in chat to save a line.").Layout)
		}
		a.savedList.Axis = layout.Vertical
		return material.List(a.th, &a.savedList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			return a.savedRowView(gtx, rows[i])
		})
	})(gtx)
}

func (a *App) savedRowView(gtx layout.Context, r savedRow) layout.Dimensions {
	key := "savedrow:" + savedKey(r.net, r.buffer, r.entry)
	btn := a.click(key)
	rm := a.click(key + "\x00rm")
	if rm.Clicked(gtx) {
		a.toggleSaved(r.net, r.buffer, r.entry)
		return layout.Dimensions{}
	}
	if btn.Clicked(gtx) {
		a.jumpToLine(r.net, r.buffer, r.entry)
		return layout.Dimensions{}
	}
	l := splitEntry(r.entry)
	line := stripFormatting(l.Body)
	if l.Kind == lineChat {
		line = "<" + l.Nick + "> " + line
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				bg := a.col.Bg
				bg.A = 0
				if btn.Hovered() {
					bg = a.col.Hover
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return background(gtx, bg, 6, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10, Right: 10, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(oneLine(a.bold(13, a.col.Fg, r.label())).Layout),
							layout.Rigid(oneLine(a.mono(chatSize, a.col.Muted, line)).Layout),
						)
					})
				})
			})
		}),
		layout.Rigid(a.button(rm, "Remove", false)),
	)
}

// savedCommand handles /saved.
func (a *App) savedCommand(fields []string) {
	if len(fields) > 0 {
		a.localNotice("Usage: /saved")
		return
	}
	a.selectBuffer(nil, savedView)
}
