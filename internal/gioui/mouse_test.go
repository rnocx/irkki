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

func TestMouseTrackedOverTheWholeWindow(t *testing.T) {
	a := demoApp(t)
	router := new(input.Router)
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 700)), Source: router.Source()}
		a.mgr.Lock()
		a.layoutRoot(gtx)
		a.mgr.Unlock()
		router.Frame(gtx.Ops)
	}
	frame()
	for _, p := range []image.Point{{60, 300}, {600, 300}, {980, 100}} {
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
		frame()
		if a.mouse != p {
			t.Errorf("pointer at %v, tracked %v", p, a.mouse)
		}
	}
}
