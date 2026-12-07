package ui

import (
	"strings"

	"fyne.io/fyne/v2"
)

// Row selection: press on a message and drag across others to select whole
// lines, then copy with the system shortcut or the right-click menu. Nothing
// is swapped under the mouse, so the transcript never shifts while you move.

func (v *view) beginRowSelection(anchor *messageBox) {
	v.clearRowSelection()
	v.selAnchor = anchor
}

func (v *view) clearRowSelection() {
	for _, m := range v.selRows {
		m.setSelected(false)
	}
	v.selRows = nil
	v.selAnchor = nil
}

// extendRowSelection selects every row between the one pressed and the one
// under the pointer, scrolling when the pointer is at the edge.
func (v *view) extendRowSelection(abs fyne.Position) {
	if v.selAnchor == nil || v.feed == nil {
		return
	}
	if v.scroll != nil {
		top := fyne.CurrentApp().Driver().AbsolutePositionForObject(v.scroll).Y
		switch {
		case abs.Y < top+16:
			v.scroll.ScrollToOffset(fyne.NewPos(0, max(0, v.scroll.Offset.Y-24)))
		case abs.Y > top+v.scroll.Size().Height-16:
			v.scroll.ScrollToOffset(fyne.NewPos(0, v.scroll.Offset.Y+24))
		}
	}
	y := abs.Y - fyne.CurrentApp().Driver().AbsolutePositionForObject(v.feed).Y
	var boxes []*messageBox
	anchor, head := -1, -1
	for _, o := range v.feed.Objects {
		box, ok := o.(*messageBox)
		if !ok || !box.Visible() {
			continue
		}
		boxes = append(boxes, box)
		i := len(boxes) - 1
		if box == v.selAnchor {
			anchor = i
		}
		if y >= o.Position().Y {
			head = i
		}
	}
	if anchor < 0 || len(boxes) == 0 {
		return
	}
	head = max(head, 0)
	lo, hi := min(anchor, head), max(anchor, head)
	want := map[*messageBox]bool{}
	for _, b := range boxes[lo : hi+1] {
		want[b] = true
	}
	for _, m := range v.selRows {
		if !want[m] {
			m.setSelected(false)
		}
	}
	v.selRows = boxes[lo : hi+1]
	for _, m := range v.selRows {
		m.setSelected(true)
	}
}

// finishRowSelection takes focus off the input so the copy shortcut reaches
// the selection and not an empty text box.
func (v *view) finishRowSelection() {
	if len(v.selRows) > 0 && v.w != nil {
		v.w.Canvas().Unfocus()
	}
}

// selectedRowsText is the selected lines as they would be pasted.
func (v *view) selectedRowsText() string {
	lines := make([]string, 0, len(v.selRows))
	for _, m := range v.selRows {
		lines = append(lines, m.copyText())
	}
	return strings.Join(lines, "\n")
}

// copySelectedRows copies the selection from whichever network has one.
func (s *workspace) copySelectedRows() {
	for _, n := range s.networks {
		if len(n.view.selRows) > 0 {
			s.w.Clipboard().SetContent(n.view.selectedRowsText())
			return
		}
	}
}
