package ui

import (
	"encoding/json"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"sort"
)

func (s *workspace) reveal(v *view) {
	key := s.groupKey(v)
	if s.collapsed[key] {
		s.collapsed[key] = false
		data, _ := json.Marshal(s.collapsed)
		s.app.Preferences().SetString("collapsedNetworks", string(data))
	}
}
func (s *workspace) allBuffers() []sidebarEntry {
	var rows []sidebarEntry
	for _, network := range s.networks {
		for _, ch := range network.view.visibleBuffers() {
			rows = append(rows, sidebarEntry{view: network.view, buffer: ch, root: ch == "Server"})
		}
	}
	return rows
}
func (s *workspace) nextUnread() {
	rows := s.allBuffers()
	start := -1
	for i, row := range rows {
		if row.view == s.active.view && row.buffer == row.view.target {
			start = i
			break
		}
	}
	for n := 1; n <= len(rows); n++ {
		row := rows[(start+n)%len(rows)]
		if row.buffer != "Server" && row.view.counts.Unread(row.buffer) > 0 {
			row.view.jumpBuffer(row.buffer)
			return
		}
	}
}
func (s *workspace) cycleBuffer(delta int) {
	rows := s.entries()
	if len(rows) == 0 {
		return
	}
	start := 0
	for i, row := range rows {
		if row.view == s.active.view && (row.buffer == row.view.target || row.root) {
			start = i
			if row.buffer == row.view.target {
				break
			}
		}
	}
	row := rows[(start+delta+len(rows))%len(rows)]
	row.view.jumpBuffer(row.buffer)
}
func (s *workspace) quickSwitcher() {
	input := newChatEntry()
	input.SetPlaceHolder("Find a network or buffer…")
	rows := []sidebarEntry{}
	chosen := 0
	var popup dialog.Dialog
	list := widget.NewList(func() int { return len(rows) }, func() fyne.CanvasObject { l := widget.NewLabel(""); l.Truncation = fyne.TextTruncateEllipsis; return l }, func(i widget.ListItemID, o fyne.CanvasObject) {
		row := rows[i]
		name := row.view.profile.Name + " / " + row.buffer
		if n := row.view.counts.Unread(row.buffer); n > 0 {
			name += fmt.Sprintf(" · %d unread", n)
		}
		o.(*widget.Label).SetText(name)
	})
	open := func() {
		if len(rows) == 0 {
			return
		}
		row := rows[chosen]
		popup.Hide()
		row.view.jumpBuffer(row.buffer)
	}
	list.OnSelected = func(i widget.ListItemID) { chosen = i }
	input.history = func(delta int) {
		if len(rows) > 0 {
			chosen = max(0, min(len(rows)-1, chosen+delta))
			list.Select(chosen)
		}
	}
	score := func(q string, row sidebarEntry) (int, bool) {
		return fuzzyMatch(q, row.view.profile.Name+" "+row.buffer)
	}
	input.OnChanged = func(q string) {
		rows = nil
		for _, row := range s.allBuffers() {
			if _, ok := score(q, row); ok {
				rows = append(rows, row)
			}
		}
		sort.SliceStable(rows, func(i, j int) bool { a, _ := score(q, rows[i]); b, _ := score(q, rows[j]); return a > b })
		if len(rows) > 50 {
			rows = rows[:50]
		}
		chosen = 0
		list.UnselectAll()
		list.Refresh()
		if len(rows) > 0 {
			list.Select(0)
		}
	}
	input.OnSubmitted = func(string) { open() }
	popup = dialog.NewCustom("Jump to network / buffer", "Cancel", container.NewBorder(input, flatButton("[open selected]", open), nil, nil, list), s.w)
	popup.Resize(fyne.NewSize(500, 360))
	input.OnChanged("")
	popup.Show()
	s.w.Canvas().Focus(input)
}
