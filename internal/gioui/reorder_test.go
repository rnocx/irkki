//go:build cgo && !ci

package gioui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestDragReordersBuffersWithinANetwork(t *testing.T) {
	a := demoApp(t)
	router := new(input.Router)
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1100, 900)), Source: router.Source()}
		a.mgr.Lock()
		a.layoutRoot(gtx)
		a.mgr.Unlock()
		router.Frame(gtx.Ops)
	}
	pointerAt := func(kind pointer.Kind, y float32, buttons pointer.Buttons) {
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: buttons, Position: f32.Pt(60, y)})
		frame()
	}
	a.mgr.Lock()
	libera := a.netOf(a.mgr.Network("demo-libera"))
	before := append([]string(nil), libera.Buffers()...)
	a.mgr.Unlock()
	frame()
	frame()

	// Find the row of the first buffer after Server by pressing down the list.
	first := before[1]
	var y, rowH float32
	// Start below Libera's own row: a click on a network header folds it.
	for p := float32(185); p < 800; p += 2 {
		pointerAt(pointer.Press, p, pointer.ButtonPrimary)
		a.mgr.Lock()
		d := a.drag
		hit := d != nil && d.net == libera && d.name == first
		if hit {
			y, rowH = p, d.rowH
		}
		a.mgr.Unlock()
		pointerAt(pointer.Release, p, 0)
		if hit {
			break
		}
	}
	if rowH == 0 {
		t.Fatalf("no sidebar row for %s", first)
	}
	// Drag it two rows down, through a few moves, and let go.
	pointerAt(pointer.Press, y, pointer.ButtonPrimary)
	for _, dy := range []float32{4, 20, rowH + 4, 2*rowH + 4} {
		pointerAt(pointer.Move, y+dy, pointer.ButtonPrimary) // the router turns a move with a button down into a drag
	}
	a.mgr.Lock()
	if a.drag == nil || !a.drag.active || a.drag.target() != 2 {
		t.Errorf("drag state: %+v", a.drag)
	}
	a.mgr.Unlock()
	pointerAt(pointer.Release, y+2*rowH+4, 0)
	a.mgr.Lock()
	after := libera.Buffers()
	moved := a.drag
	a.mgr.Unlock()
	if moved != nil {
		t.Error("drag state left behind after the drop")
	}
	if len(after) != len(before) || after[0] != "Server" || after[1] != before[2] || after[2] != before[3] || after[3] != before[1] {
		t.Errorf("order %v -> %v", before, after)
	}
	if len(libera.Profile.BufferOrder) == 0 {
		t.Error("the new order was not kept in the profile")
	}
}
