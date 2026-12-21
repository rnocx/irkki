//go:build cgo && !ci

package gioui

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
)

// keyRig runs whole frames of the app against a Gio input router, so keys go
// through the same filters and focus rules as under a real window.
type keyRig struct {
	t      *testing.T
	a      *App
	router *input.Router
}

func newKeyRig(t *testing.T) *keyRig {
	a := demoApp(t)
	r := &keyRig{t: t, a: a, router: new(input.Router)}
	r.frames(3)
	return r
}

func (r *keyRig) frames(n int) {
	for i := 0; i < n; i++ {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1280, 800)), Source: r.router.Source()}
		r.a.mgr.Lock()
		r.a.frame(gtx)
		r.a.mgr.Unlock()
		r.router.Frame(gtx.Ops)
	}
}

func (r *keyRig) key(name key.Name, mods key.Modifiers) {
	r.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	r.frames(3)
}

// typ types text into the focused editor. A window driver fills in the range
// to replace from the editor's reported selection; the rig does the same.
func (r *keyRig) typ(s string) {
	var rng key.Range
	for _, t := range r.a.lastStops {
		if ed, ok := t.(*widget.Editor); ok && r.focused(ed) {
			lo, hi := ed.Selection()
			rng = key.Range{Start: min(lo, hi), End: max(lo, hi)}
		}
	}
	r.router.Queue(key.EditEvent{Range: rng, Text: s})
	r.frames(3)
}

func (r *keyRig) focused(tag any) bool { return r.router.Source().Focused(tag) }

func TestTabWalksTheFieldsOfTheConnectionsWindow(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	a.openConnect("")
	a.mgr.Unlock()
	r.frames(3)
	f := &a.connect.form
	if !r.focused(&a.connect.filter) {
		t.Fatal("the filter should start focused")
	}
	for i, want := range []any{&f.name, &f.nick, &f.server, &f.port} {
		r.key(key.NameTab, 0)
		if !r.focused(want) {
			t.Fatalf("Tab %d went to stop %s of %d", i+1, r.which(), len(a.lastStops))
		}
	}
	r.key(key.NameTab, key.ModShift)
	if !r.focused(&f.server) {
		t.Error("Shift+Tab should go back to the server")
	}
	r.typ("x")
	if got := f.server.Text(); got != "x" {
		t.Errorf("typing after Tab replaces the selected value: %q", got)
	}
	if a.input.Text() != "" {
		t.Error("the keys leaked into the message box")
	}
}

func (r *keyRig) which() string {
	for i, s := range r.a.lastStops {
		if r.focused(s) {
			return string(rune('0'+i))
		}
	}
	return "none"
}
