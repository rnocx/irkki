//go:build cgo && !ci

package gioui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestFitSidebar(t *testing.T) {
	for _, c := range []struct {
		total, l, r, asked, need float32
		hasR                     bool
		wl, wr                   float32
	}{
		{total: 1000, l: 216, r: 176, asked: 216, need: 300, hasR: true, wl: 216, wr: 176}, // never past what was asked
		{total: 746, l: 150, r: 124, asked: 216, need: 200, hasR: true, wl: 200, wr: 124},  // the transcript pays
		{total: 600, l: 140, r: 168, asked: 216, need: 200, hasR: true, wl: 188, wr: 120},  // then the nicklist
		{total: 400, l: 114, r: 0, asked: 216, need: 216, hasR: false, wl: 114, wr: 0},     // no room at all
	} {
		l, r := fitSidebar(c.total, c.l, c.r, c.asked, c.need, c.hasR)
		if l != c.wl || r != c.wr {
			t.Errorf("%+v: got %v, %v", c, l, r)
		}
	}
}

// At the largest text size a squeezed sidebar is still as wide as its names
// need, and no wider than asked for.
func TestSidebarHoldsItsNamesAtLargeText(t *testing.T) {
	for _, size := range []int{defaultTextSize, maxTextSize} {
		a := demoApp(t)
		a.mgr.Lock()
		a.textSize = size
		a.sideW, a.nickW = defaultSidebar, defaultNicks
		gtx := layout.Context{Ops: new(op.Ops), Metric: scaleMetric(unit.Metric{}, size), Constraints: layout.Exact(image.Pt(1100, 720))}
		need := a.sidebarNeed(gtx)
		total := 1100 / gtx.Metric.PxPerDp
		l, r := panelWidths(total, a.sideW, a.nickW, true, true)
		l, r = fitSidebar(total, l, r, a.sideW, need, true)
		a.mgr.Unlock()
		if l < min(need, a.sideW)-.5 {
			t.Errorf("size %d: sidebar %v dp, names need %v", size, l, need)
		}
		if total-l-r-2*dividerDp < centerMin-.5 {
			t.Errorf("size %d: transcript left with %v dp", size, total-l-r-2*dividerDp)
		}
		if need > defaultSidebar {
			t.Errorf("size %d: the demo's names should fit the default sidebar, need %v", size, need)
		}
	}
}
