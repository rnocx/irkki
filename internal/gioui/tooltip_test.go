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

	"github.com/rnocx/irkki/internal/otr"
)

func TestTooltipTiming(t *testing.T) {
	var tip tipState
	at := time.Unix(1000, 0)
	frame := func(tag any, after time.Duration) (string, time.Time) {
		now := at.Add(after)
		if tag != nil {
			tip.offer(tag, "words for "+tag.(string), now)
		}
		return tip.end(now)
	}
	if show, wake := frame("cog", 0); show != "" || !wake.Equal(at.Add(tipDelay)) {
		t.Fatalf("on arrival: %q, wake %v", show, wake)
	}
	if show, _ := frame("cog", tipDelay-time.Millisecond); show != "" {
		t.Fatalf("shown early: %q", show)
	}
	if show, _ := frame("cog", tipDelay); show != "words for cog" {
		t.Fatalf("due: %q", show)
	}
	// Another control starts its own wait.
	if show, _ := frame("send", tipDelay+time.Millisecond); show != "" {
		t.Fatalf("the next control at once: %q", show)
	}
	if show, wake := frame(nil, 3*tipDelay); show != "" || !wake.IsZero() {
		t.Fatalf("after leaving: %q %v", show, wake)
	}
	// A press puts it away until the pointer has left.
	frame("cog", 4*tipDelay)
	tip.dismiss()
	if show, _ := frame("cog", 6*tipDelay); show != "" {
		t.Fatalf("after a press: %q", show)
	}
	frame(nil, 7*tipDelay)
	frame("cog", 8*tipDelay)
	if show, _ := frame("cog", 10*tipDelay); show == "" {
		t.Fatal("not shown on coming back")
	}
}

func TestTooltipStaysInTheWindow(t *testing.T) {
	size, bounds := image.Pt(120, 24), image.Pt(400, 300)
	for _, mouse := range []image.Point{{0, 0}, {399, 0}, {0, 299}, {399, 299}, {200, 150}} {
		at := tipAt(mouse, size, bounds, 22, 4)
		r := image.Rectangle{Min: at, Max: at.Add(size)}
		if !r.In(image.Rect(4, 4, 396, 296)) {
			t.Errorf("pointer %v: tooltip at %v leaves the window", mouse, r)
		}
		if mouse.In(r) {
			t.Errorf("pointer %v: tooltip %v is under the pointer", mouse, r)
		}
	}
}

// Every picture-only control names itself when the pointer rests on it. The
// pointer is swept over the whole window, so this needs no positions.
func TestPictureControlsHaveTooltips(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	a.demoOTR = true
	n := a.networks()[0]
	a.selectBuffer(n, "Jonas")
	n.Client = demoOTRClient{}
	a.mgr.Unlock()
	router := new(input.Router)
	now := time.Unix(1000, 0)
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1100, 700)), Source: router.Source(), Now: now}
		a.mgr.Lock()
		a.frame(gtx)
		a.mgr.Unlock()
		router.Frame(gtx.Ops)
	}
	frame()
	frame()
	seen := map[string]bool{}
	for y := 6; y < 700; y += 12 {
		for x := 6; x < 1100; x += 12 {
			router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(x), float32(y))})
			frame()
			if a.tip.tag == nil || seen[a.tip.text] {
				continue
			}
			frame()
			seen[a.tip.text] = true
		}
	}
	for _, want := range []string{"Connections", "Disconnect", "Settings", "Share a file", "Send",
		padlockTip(otr.LockVerified), padlockTip(otr.LockUnverified)} {
		if !seen[want] {
			t.Errorf("no tooltip %q (saw %v)", want, seen)
		}
	}
}

func TestWeeChatNotifyIndicator(t *testing.T) {
	a := testApp(t)
	for _, tc := range []struct{ name, level, tip string }{
		{"muted", "none", "WeeChat · Muted"},
		{"highlights", "highlight", "WeeChat · Highlights and private messages"},
		{"messages", "message", "WeeChat · Messages and highlights"},
		{"all", "all", ""},
		{"older relay", "", ""},
		{"unknown", "other", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := new(input.Router)
			a.tip = tipState{}
			frame := func() image.Point {
				gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(100, 30)}, Source: router.Source(), Now: time.Now()}
				d := a.notifyIndicator(gtx, sbRow{key: tc.name, notify: tc.level})
				router.Frame(gtx.Ops)
				return d.Size
			}
			size := frame()
			if tc.tip == "" {
				if size != (image.Point{}) {
					t.Fatalf("unexpected indicator size %v", size)
				}
				return
			}
			router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(10, 8)})
			frame()
			if a.tip.text != tc.tip {
				t.Fatalf("got %q, want %q", a.tip.text, tc.tip)
			}
		})
	}
}
