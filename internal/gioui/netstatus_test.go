//go:build cgo && !ci

package gioui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/irc"
)

func drawFrame(a *App, w, h int) {
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(w, h)), Source: new(input.Router).Source(), Now: time.Now()}
	a.mgr.Lock()
	a.layoutRoot(gtx)
	a.mgr.Unlock()
}

func TestNetstatusPagesAndPicker(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	libera := a.netOf(a.mgr.Network("demo-libera"))
	oftc := a.netOf(a.mgr.Network("demo-oftc"))
	a.selectBuffer(libera, "#irkki")
	a.submit("/netstatus")
	if !a.netstat.open || a.netstat.net != libera || a.netstat.page != 0 {
		t.Fatalf("overlay state: %+v", a.netstat)
	}
	if !a.overlayOpen() {
		t.Error("the overlay must take the keyboard")
	}
	a.mgr.Unlock()
	for page := 0; page < 4; page++ { // every page draws without panicking
		a.netstat.page = page
		drawFrame(a, 1100, 800)
	}
	drawFrame(a, 420, 300) // and in a small window
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if got := a.snapshot(libera); len(got.Samples) == 0 || got.Latency == "—" {
		t.Errorf("demo latency samples not used: %+v", got)
	}
	a.netstat.net = oftc
	if a.netstatNet() != oftc {
		t.Error("picker did not switch")
	}
	// A network that leaves the sidebar drops out of the picker.
	a.submit("/disconnect")
	oftc.UserDisconnect()
	if n := a.netstatNet(); n == oftc || n == nil {
		t.Errorf("fell back to %v", n)
	}
	a.closeNetstatus()
	if a.overlayOpen() {
		t.Error("overlay still open")
	}
}

func TestLatencyPointsBreakOnMissedReplies(t *testing.T) {
	ms := time.Millisecond
	samples := []irc.PingSample{{RTT: 50 * ms}, {Missed: true}, {RTT: 100 * ms}}
	pts := latencyPoints(samples, 100*ms, 10, 110, 0, 50)
	if pts[0].X != 10 || pts[2].X != 110 || pts[1].X != 60 {
		t.Errorf("x positions: %v", pts)
	}
	if pts[1].Y != 50 || pts[2].Y != 0 || pts[0].Y != 25 {
		t.Errorf("y positions: %v", pts)
	}
	if one := latencyPoints(samples[:1], 100*ms, 10, 110, 0, 50); one[0].X != 60 {
		t.Errorf("a single sample sits in the middle: %v", one)
	}
}

func TestRecoveryBarShowsAndDismisses(t *testing.T) {
	t.Setenv("IRKKI_GIO_DEMO_RECOVERY", "1")
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	libera := a.netOf(a.mgr.Network("demo-libera"))
	if !strings.Contains(libera.RecoverySummary(), "16 recovered across 2 buffers") {
		t.Fatalf("summary: %q", libera.RecoverySummary())
	}
	a.mgr.Unlock()
	drawFrame(a, 1100, 800)
	a.mgr.Lock()
	libera.DismissRecovery()
	if libera.RecoverySummary() != "" {
		t.Error("dismiss kept the summary")
	}
}
