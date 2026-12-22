//go:build cgo && !ci

package gioui

import (
	"image"
	"math"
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

func TestTextSizeClampAndScale(t *testing.T) {
	for in, want := range map[int]int{-3: 14, 0: 14, 1: 10, 9: 10, 10: 10, 14: 14, 24: 24, 25: 24, 500: 24} {
		if got := clampTextSize(in); got != want {
			t.Errorf("clampTextSize(%d) = %d, want %d", in, got, want)
		}
	}
	display := unit.Metric{PxPerDp: 2, PxPerSp: 2}
	if got := scaleMetric(display, defaultTextSize); got != display {
		t.Errorf("the default size must not scale: %+v", got)
	}
	for _, size := range []int{10, 17, 24} {
		m := scaleMetric(display, size)
		// The transcript is drawn at defaultTextSize sp: the chosen size
		// on this display.
		if got := m.Sp(unit.Sp(chatSize)); got != 2*size {
			t.Errorf("size %d: transcript %d px, want %d", size, got, 2*size)
		}
		if got, want := m.Dp(defaultSidebar), int(math.Round(2*defaultSidebar*float64(size)/14)); got != want {
			t.Errorf("size %d: sidebar %d px, want %d", size, got, want)
		}
	}
	if m := scaleMetric(unit.Metric{}, 24); m.PxPerDp != m.PxPerSp || m.PxPerDp < 1.7 {
		t.Errorf("a zero metric counts as 1: %+v", m)
	}
}

func TestMinimumWindowGrowsWithTheText(t *testing.T) {
	if w, h := minWindow(10); w != minWindowWidth || h != minWindowHeight {
		t.Errorf("small text: %v x %v", w, h)
	}
	if w, h := minWindow(21); w != 960 || h != 600 {
		t.Errorf("21: %v x %v, want 960 x 600", w, h)
	}
}

// A change of size, from Settings or a reloaded config, takes effect in the
// next frame; saved panel widths stay in dp at the default size.
func TestTextSizeAppliesLive(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	router := new(input.Router)
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1600, 800)), Source: router.Source()}
		a.frame(gtx)
		router.Frame(gtx.Ops)
	}
	at := time.Duration(0)
	// drag moves the sidebar divider, found at its place for the current
	// size, by 60 px and reports how far the width moved in dp.
	drag := func() float32 {
		a.sideW = defaultSidebar
		frame()
		frame()
		x := float32(scaleMetric(unit.Metric{PxPerDp: 1}, a.fontSize()).Dp(defaultSidebar) + 2)
		at += time.Second
		for _, e := range []pointer.Event{{Kind: pointer.Press, Position: f32.Pt(x, 400)}, {Kind: pointer.Move, Position: f32.Pt(x+60, 400)}, {Kind: pointer.Release, Position: f32.Pt(x+60, 400)}} {
			e.Source, e.Time = pointer.Mouse, at
			if e.Kind != pointer.Release {
				e.Buttons = pointer.ButtonPrimary
			}
			router.Queue(e)
			frame()
		}
		return a.sideW - defaultSidebar
	}
	check := func(size int) {
		t.Helper()
		if a.fontSize() != size {
			t.Fatalf("size = %d, want %d", a.fontSize(), size)
		}
		want := 60 * 14 / float32(size)
		if got := drag(); math.Abs(float64(got-want)) > 1.5 {
			t.Errorf("size %d: a 60 px drag moved the sidebar %v dp, want %v", size, got, want)
		}
	}
	check(14)
	a.changeFont(string(monoTypeface), 24)
	check(24)
	a.applyConfig(core.Config{Desktop: &core.DesktopSettings{FontSize: 3}})
	check(minTextSize)
	a.applyConfig(core.Config{Desktop: &core.DesktopSettings{}})
	check(defaultTextSize)
}

// At the largest size in the smallest window allowed for it, the rows that
// used to overflow stay inside their space.
func TestLargestTextDoesNotClip(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.textSize = maxTextSize
	w, h := minWindow(maxTextSize)
	gtxAt := func(width, height int) layout.Context {
		gtx := layout.Context{Ops: new(op.Ops), Metric: scaleMetric(unit.Metric{}, maxTextSize), Constraints: layout.Constraints{Max: image.Pt(width, height)}}
		return gtx
	}

	// Settings: every tab fits the panel, Close included.
	maxH := int(h) - 130
	for tab := range settingTabs {
		a.openSettings("")
		a.settings.tab = tab
		gtx := gtxAt(int(w)-130, maxH)
		if d := a.settingsPanel(gtx); d.Size.Y > maxH || d.Size.X > int(w) {
			t.Errorf("settings tab %q is %v in a panel %d high", settingTabs[tab], d.Size, maxH)
		}
	}

	// A message keeps a readable width: its link chips move under it.
	gtx := gtxAt(700, 600)
	minBody := monoWidth(gtx, chatSize, minBodyCols)
	var body int
	chips := a.linkChips("t", []string{"https://irkki.example.org/docs/desktop-client"}, true)
	d := besideOrBelow(gtx, minBody, func(gtx layout.Context) layout.Dimensions {
		body = gtx.Constraints.Max.X
		return layout.Dimensions{Size: image.Pt(body, 20)}
	}, chips)
	if body < minBody || d.Size.X > 700 || d.Size.Y <= 20 {
		t.Errorf("body %d px (min %d), row %v: chips should be below", body, minBody, d.Size)
	}
	gtx = gtxAt(1400, 600)
	d = besideOrBelow(gtx, minBody, func(gtx layout.Context) layout.Dimensions {
		body = gtx.Constraints.Max.X
		return layout.Dimensions{Size: image.Pt(body, 60)}
	}, chips)
	if body < minBody || body >= 1400 || d.Size.Y != 60 {
		t.Errorf("wide row: body %d, row %v: chips should be beside", body, d.Size)
	}
}
