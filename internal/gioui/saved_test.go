//go:build cgo && !ci

package gioui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestSavedLinesBookmarkListAndJump(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	var n *network
	var buffer string
	for _, cand := range a.networks() {
		for _, name := range cand.Buffers() {
			if name != "Server" && len(cand.State.Buffer(name).Entries) > 3 {
				n, buffer = cand, name
			}
		}
	}
	if n == nil {
		t.Fatal("demo has no busy buffer")
	}
	a.saved = nil
	e := n.State.Buffer(buffer).Entries[2]
	if a.isSaved(n, buffer, e) || len(a.savedRows()) != 0 {
		t.Fatal("nothing should start saved")
	}
	a.toggleSaved(n, buffer, e)
	rows := a.savedRows()
	if !a.isSaved(n, buffer, e) || len(rows) != 1 || rows[0].buffer != buffer || a.flash != "Message saved" {
		t.Fatalf("rows %+v flash %q", rows, a.flash)
	}
	a.submit("/saved")
	if a.sel.net != nil || a.sel.name != savedView {
		t.Fatalf("selection %+v", a.sel)
	}
	a.jumpToLine(rows[0].net, rows[0].buffer, rows[0].entry)
	if a.sel.net != n || n.view(buffer).jumpKey != rowKey(e) {
		t.Fatalf("no jump pending: %+v", a.sel)
	}
	b := n.State.Buffer(buffer)
	idx := a.visibleEntries(n.view(buffer), b, false)
	a.applyJump(n.view(buffer), b, idx)
	if n.view(buffer).jumpKey != "" || !n.view(buffer).rowSelection().active {
		t.Error("jump not applied")
	}
	a.toggleSaved(n, buffer, e)
	if len(a.savedRows()) != 0 || a.flash != "Removed from Saved" {
		t.Error("not removed")
	}
}

// Opening a list view from the sidebar changes the selection in the middle of
// a frame; the member list, laid out afterwards, must cope.
func TestNicklistSurvivesSelectionLeavingTheChannelMidFrame(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.showNicks = true
	for _, name := range []string{savedView, catchupView, ""} {
		n, _ := a.currentBuffer()
		if n == nil {
			a.selectBuffer(a.networks()[0], "#irkki")
		}
		a.sel = selection{nil, name} // what a sidebar click does before the nicklist is drawn
		a.layoutNicklist(layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(200, 300))}, 200)
	}
}
