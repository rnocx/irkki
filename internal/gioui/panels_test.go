//go:build cgo && !ci

package gioui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/core"
)

func TestPanelWidthsClampNarrowWindows(t *testing.T) {
	// Plenty of room: asked-for widths stand.
	if l, r := panelWidths(1280, 216, 176, true, true); l != 216 || r != 176 {
		t.Errorf("wide window changed the widths: %v %v", l, r)
	}
	// A missing panel takes no width.
	if l, r := panelWidths(1280, 216, 176, true, false); l != 216 || r != 0 {
		t.Errorf("no nicklist: %v %v", l, r)
	}
	// Squeezed: the transcript keeps its comfortable width as long as the
	// panels can give it, never below the panel minimum.
	l, r := panelWidths(800, 300, 300, true, true)
	center := 800 - l - r - 2*dividerDp
	if l < panelMin || r < panelMin || center < centerMin {
		t.Errorf("800dp: left %v right %v center %v", l, r, center)
	}
	if center < centerComfort-1 {
		t.Errorf("the transcript should get %d dp before panels shrink below their ask: center %v", centerComfort, center)
	}
	// Very narrow: both shrink together under the minimum instead of
	// overlapping the transcript.
	l, r = panelWidths(500, 216, 176, true, true)
	if l+r+2*dividerDp+centerMin > 500+0.01 || l <= 0 || r <= 0 {
		t.Errorf("500dp: left %v right %v", l, r)
	}
	// Clamping never writes back: the asked-for widths are only inputs.
	if got := clampPanel(10); got != panelMin {
		t.Errorf("clamp low: %v", got)
	}
	if got := clampPanel(5000); got != panelMax {
		t.Errorf("clamp high: %v", got)
	}
}

func TestSavedPanelWidthsLoadAndSave(t *testing.T) {
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	a.applyConfig(core.Config{Theme: core.ThemeSettings{Name: "Irkki"}, Desktop: &core.DesktopSettings{SidebarWidth: 300, NicklistWidth: 20}})
	if a.sideW != 300 || a.nickW != panelMin {
		t.Errorf("loaded widths %v %v, want 300 and the %d minimum", a.sideW, a.nickW, panelMin)
	}
}

// Dragging the divider moves the width by the pointer's travel, a double
// click restores the default, and both report that the width should be saved.
func TestDividerDragAndReset(t *testing.T) {
	a := demoApp(t)
	var d divider
	width := float32(216)
	router := new(input.Router)
	frame := func() (bool, layout.Context) {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(600, 400)), Source: router.Source()}
		_, done := a.layoutDivider(gtx, &d, &width, 1, 216)
		router.Frame(gtx.Ops)
		return done, gtx
	}
	frame() // registers the handler
	at := func(kind pointer.Kind, x float32, t time.Duration) {
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 50), Time: t})
	}
	at(pointer.Press, 3, 0)
	at(pointer.Move, 43, 10*time.Millisecond)
	if done, _ := frame(); done {
		t.Error("a drag in progress is not finished")
	}
	if width != 256 {
		t.Errorf("40px drag right should widen to 256, got %v", width)
	}
	at(pointer.Release, 43, 20*time.Millisecond)
	if done, _ := frame(); !done {
		t.Error("release should report the drag as finished")
	}
	// A drag far left clamps at the minimum.
	at(pointer.Press, 3, time.Second)
	at(pointer.Move, -900, time.Second+time.Millisecond)
	frame()
	if width != panelMin {
		t.Errorf("clamp: %v", width)
	}
	at(pointer.Release, -900, 2*time.Second)
	frame()
	// Double click resets.
	at(pointer.Press, 3, 3*time.Second)
	at(pointer.Release, 3, 3*time.Second+50*time.Millisecond)
	at(pointer.Press, 3, 3*time.Second+150*time.Millisecond)
	if done, _ := frame(); !done || width != 216 {
		t.Errorf("double click: done=%v width=%v", done, width)
	}
}
