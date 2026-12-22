//go:build cgo && !ci

package gioui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func ctxFrame(a *App, router *input.Router, w layout.Widget, tag any, onRight func()) {
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(300, 200)), Source: router.Source()}
	a.ctxTaken = false
	a.withContext(gtx, tag, w, onRight)
	router.Frame(gtx.Ops)
}

func TestRightClickFiresOnlyForTheSecondaryButton(t *testing.T) {
	a := demoApp(t)
	router := new(input.Router)
	fired := 0
	box := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(100, 40)} }
	tag := a.contextKey("test")
	ctxFrame(a, router, box, tag, func() { fired++ })
	press := func(b pointer.Buttons) {
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: f32.Pt(10, 10)})
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(10, 10)})
		ctxFrame(a, router, box, tag, func() { fired++ })
	}
	press(pointer.ButtonPrimary)
	if fired != 0 {
		t.Fatal("a left click must not open the context menu")
	}
	press(pointer.ButtonSecondary)
	if fired != 1 {
		t.Fatalf("a right click should fire once, fired %d", fired)
	}
}

func TestInnermostContextWins(t *testing.T) {
	a := demoApp(t)
	router := new(input.Router)
	var got []string
	nested := func(gtx layout.Context) layout.Dimensions {
		return a.withContext(gtx, a.contextKey("inner"), func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(100, 40)}
		}, func() { got = append(got, "inner") })
	}
	outer := a.contextKey("outer")
	ctxFrame(a, router, nested, outer, func() { got = append(got, "outer") })
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: f32.Pt(10, 10)})
	ctxFrame(a, router, nested, outer, func() { got = append(got, "outer") })
	if strings.Join(got, ",") != "inner" {
		t.Errorf("handlers fired: %v, want only the inner one", got)
	}
}

func menuLabels(a *App) string {
	var out []string
	for _, it := range a.menu.items {
		out = append(out, it.label)
	}
	return strings.Join(out, "|")
}

func TestBufferContextMenuActions(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	a.mouse = image.Pt(40, 60)
	a.openBufferContext(n, "#irkki")
	if a.menu == nil || !a.menu.popup || a.menu.at != image.Pt(40, 60) {
		t.Fatalf("expected a popup at the pointer: %+v", a.menu)
	}
	labels := menuLabels(a)
	for _, want := range []string{"Mark as read", "Mute", "Hide join/part lines", "Move up", "Hide from the list", "Leave channel"} {
		if !strings.Contains(labels, want) {
			t.Errorf("channel menu lacks %q: %s", want, labels)
		}
	}
	run := func(label string) {
		for _, it := range a.menu.items {
			if it.label == label {
				it.run()
				return
			}
		}
		t.Fatalf("no item %q in %s", label, menuLabels(a))
	}
	run("Mute")
	if !n.Muted("#irkki") {
		t.Error("Mute did not mute")
	}
	a.openBufferContext(n, "#irkki")
	if !strings.Contains(menuLabels(a), "Unmute") {
		t.Error("a muted buffer offers Unmute")
	}
	run("Unmute")
	a.openBufferContext(n, "#irkki")
	run("Hide from the list")
	if !n.IsHidden("#irkki") {
		t.Error("Hide did not hide the buffer")
	}
	// Server offers Disconnect, not buffer management.
	a.openBufferContext(n, "Server")
	if l := menuLabels(a); !strings.Contains(l, "Disconnect") || strings.Contains(l, "Move up") {
		t.Errorf("server menu: %s", l)
	}
}

func TestNetworkAndLineContextMenus(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	a.openNetworkContext(n)
	if l := menuLabels(a); !strings.Contains(l, "Reconnect") || !strings.Contains(l, "Disconnect") || !strings.Contains(l, "Connection settings…") {
		t.Errorf("network menu: %s", l)
	}
	b := n.State.Buffer("#irkki")
	var e = b.Entries[0]
	for _, c := range b.Entries {
		if strings.Contains(c.Text, "https://") {
			e = c
		}
	}
	a.openLineContext(n, "#irkki", e)
	l := menuLabels(a)
	for _, want := range []string{"Copy line", "Copy message text", "Save line", "Search messages from", "Open irkki.example.org"} {
		if !strings.Contains(l, want) {
			t.Errorf("line menu lacks %q: %s", want, l)
		}
	}
	a.menu.items[0].run()
	if !strings.Contains(a.clipOut, "<") && a.clipOut == "" {
		t.Error("Copy line should fill the clipboard")
	}
	a.openNickPopup(n, "Emma")
	if !a.menu.popup || !strings.Contains(menuLabels(a), "Whois") {
		t.Errorf("nick popup: %+v", a.menu)
	}
	// Drawing a popup must not panic, with the pointer near the corner.
	a.mouse = image.Pt(299, 199)
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(300, 200))}
	a.layoutMenu(gtx)
}
