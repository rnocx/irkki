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
		_, done := a.layoutDivider(gtx, &d, &width, 0, 1, 216)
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

// A drag in the real layout, where the divider moves under the pointer as the
// width changes, must keep the width in step with the pointer on every frame,
// not overshoot and snap back.
func TestDividersFollowThePointerWhileTheyMove(t *testing.T) {
	const winW = 1400
	a := demoApp(t)
	a.mgr.Lock()
	a.selectBuffer(a.networks()[0], "#irkki")
	a.mgr.Unlock()
	router := new(input.Router)
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(winW, 800)), Source: router.Source()}
		a.mgr.Lock()
		a.layoutRoot(gtx)
		a.mgr.Unlock()
		router.Frame(gtx.Ops)
	}
	send := func(kind pointer.Kind, x float32, at time.Duration) {
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 300), Time: at})
		frame()
	}
	frame()
	frame()
	drag := func(name string, x0 float32, grow float32, width *float32) {
		start := *width
		send(pointer.Move, x0, 0)
		send(pointer.Press, x0, time.Second)
		for i := 1; i <= 12; i++ {
			x := x0 + grow*float32(i*10)
			send(pointer.Move, x, time.Second+time.Duration(i)*16*time.Millisecond)
			if want := start + float32(i*10); *width != want {
				t.Fatalf("%s, step %d: pointer at %v, width %v, want %v", name, i, x, *width, want)
			}
		}
		send(pointer.Release, x0+grow*120, 2*time.Second)
	}
	drag("sidebar", defaultSidebar+dividerDp/2, 1, &a.sideW)
	drag("nicklist", winW-defaultNicks-dividerDp/2, -1, &a.nickW)
}

// A left click on a member only selects the row; the nickname menu stays with
// the right click.
func TestNicklistClickSelectsWithoutMenu(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	a.mgr.Unlock()
	router := new(input.Router)
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1400, 800)), Source: router.Source()}
		a.mgr.Lock()
		a.layoutRoot(gtx)
		a.mgr.Unlock()
		router.Frame(gtx.Ops)
	}
	frame()
	frame()
	// The first member row sits under the "Members" title, 14 dp in from the
	// nicklist's left edge.
	x, y := float32(1400-defaultNicks+60), float32(0)
	var clicked bool
	for y = 60; y < 400 && !clicked; y += 6 {
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)})
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x, y)})
		frame()
		clicked = a.nickSel.nick != ""
	}
	if !clicked {
		t.Fatal("no member row was selected by a click")
	}
	if a.menu != nil || a.prompt != nil {
		t.Errorf("a left click opened a menu: %+v", a.menu)
	}
	if a.nickSel.channel != "#irkki" {
		t.Errorf("selection %+v", a.nickSel)
	}
}

func TestCompactInputIsShorterAndKeepsTheStatusLine(t *testing.T) {
	a := demoApp(t)
	measure := func() int {
		gtx := testGtx(900, 600)
		gtx.Constraints.Min = image.Point{}
		a.mgr.Lock()
		defer a.mgr.Unlock()
		return a.layoutInput(gtx).Size.Y
	}
	pill := measure()
	a.compactInput = true
	compact := measure()
	if compact >= pill {
		t.Fatalf("compact input is %dpx, the pill is %dpx", compact, pill)
	}
	if compact < 30 {
		t.Fatalf("compact input is %dpx, too short for a prompt and a status line", compact)
	}
}
