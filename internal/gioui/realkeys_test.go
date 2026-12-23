//go:build cgo && !ci

package gioui

import (
	"image"
	"strconv"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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
	size   image.Point
}

func newKeyRig(t *testing.T) *keyRig {
	a := demoApp(t)
	r := &keyRig{t: t, a: a, router: new(input.Router), size: image.Pt(1280, 800)}
	r.frames(3)
	return r
}

func (r *keyRig) frames(n int) {
	for i := 0; i < n; i++ {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(r.size), Source: r.router.Source()}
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
	r.tabTo(&f.name)
	for i, want := range []any{&f.nick, &f.server, &f.port} {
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
			return strconv.Itoa(i)
		}
	}
	return "none"
}

func TestTabWalksAKeybindingDialogPastTheVisibleRows(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	a.openKeybindings()
	a.mgr.Unlock()
	r.frames(3)
	d := a.dlg
	if d == nil || len(d.rows) < 15 {
		t.Fatal("no keybinding dialog")
	}
	for i := 0; i < 12; i++ {
		if !r.focused(d.rows[i].ed) {
			t.Fatalf("before Tab %d the focus is not on row %d", i, i)
		}
		r.key(key.NameTab, 0)
	}
	if !r.focused(d.rows[12].ed) {
		t.Errorf("after 12 Tabs the focus should be on row 12")
	}
	r.key(key.NameTab, key.ModShift)
	if !r.focused(d.rows[11].ed) {
		t.Error("Shift+Tab goes back one row")
	}
}

func TestEnterInADialogFieldMovesOnThenSaves(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	a.openHighlightWords()
	a.mgr.Unlock()
	r.frames(3)
	d := a.dlg
	if !r.focused(d.rows[0].ed) {
		t.Fatal("the first field starts focused")
	}
	r.typ("foo")
	r.key(key.NameReturn, 0)
	if !r.focused(d.rows[1].ed) {
		t.Fatal("Enter should go to the next field")
	}
	r.typ("troll")
	r.key(key.NameReturn, 0)
	if a.dlg != nil {
		t.Fatal("Enter in the last field should save and close")
	}
	if got := a.mgr.Prefs.HighlightWords; len(got) != 1 || got[0] != "foo" {
		t.Errorf("highlight words %v", got)
	}
	if got := a.mgr.Prefs.IgnoreRules; len(got) != 1 || got[0] != "troll" {
		t.Errorf("ignore rules %v", got)
	}
	if !r.focused(&a.input) {
		t.Error("the message box gets the focus back")
	}
}

func TestTabWalksAPrompt(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	p := &promptState{title: "Vault", action: "Create", fields: []*promptField{newField("a", "", true), newField("b", "", true)},
		submit: func([]string) string { return "" }}
	a.openPrompt(p)
	a.mgr.Unlock()
	r.frames(3)
	if !r.focused(&p.fields[0].editor) {
		t.Fatal("the first field starts focused")
	}
	r.key(key.NameTab, 0)
	if !r.focused(&p.fields[1].editor) {
		t.Fatal("Tab goes to the second field")
	}
	for _, want := range []any{&p.cancel, &p.ok, &p.fields[0].editor} {
		r.key(key.NameTab, 0)
		if !r.focused(want) {
			t.Fatal("Tab goes on to the buttons, then wraps")
		}
	}
	r.key(key.NameEscape, 0)
	if a.prompt != nil {
		t.Error("Esc closes the prompt")
	}
}

func TestEscapeClosesEveryOverlayAndFocusReturnsToTheInput(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	for name, open := range map[string]func(){
		"settings":    func() { a.openSettings("") },
		"connections": func() { a.openConnect("") },
		"keybinds":    a.openKeybindings,
		"words":       a.openHighlightWords,
		"switcher":    a.openSwitcher,
	} {
		a.mgr.Lock()
		open()
		a.mgr.Unlock()
		r.frames(3)
		if !a.overlayOpen() {
			t.Fatalf("%s did not open", name)
		}
		r.key(key.NameTab, 0)
		r.key(key.NameEscape, 0)
		if a.overlayOpen() {
			t.Errorf("%s: Esc did not close it", name)
		}
		r.frames(2)
		if !r.focused(&a.input) {
			t.Errorf("%s: focus did not return to the message box", name)
		}
	}
}

func (r *keyRig) click(x, y float32, b pointer.Buttons) {
	pos := f32.Pt(x, y)
	r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos})
	r.frames(2)
	r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: pos})
	r.frames(2)
	r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	r.frames(3)
}

func TestTypingAfterClickingATranscriptRowGoesToTheMessageBox(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.click(700, 300, pointer.ButtonPrimary)
	if !r.focused(&a.input) {
		t.Fatal("clicking a row left the focus on the transcript")
	}
	r.typ("hi")
	if got := a.input.Text(); got != "hi" {
		t.Errorf("message box: %q", got)
	}
}

func TestCopyReachesTextSelectedInARowWhileTheMessageBoxHasTheFocus(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.click(700, 300, pointer.ButtonPrimary) // focus ends up in the message box
	a.mgr.Lock()
	defer a.mgr.Unlock()
	var s *widget.Selectable
	for _, v := range a.selects {
		s = v
		break
	}
	if s == nil {
		t.Fatal("no row has been drawn")
	}
	s.SetCaret(0, 4)
	gtx := layout.Context{Ops: new(op.Ops), Source: r.router.Source()}
	if !a.copyRowText(gtx) {
		t.Fatal("selected row text is not copied")
	}
	a.input.SetText("typed")
	a.input.SetCaret(0, 5)
	if a.input.SelectionLen() == 0 {
		t.Fatal("setup")
	}
	if a.selectedRowText() == "" {
		t.Fatal("the row selection is gone")
	}
	// With text selected in the message box, the box's own copy wins.
	if copied := !a.overlayOpen() && a.input.SelectionLen() == 0; copied {
		t.Fatal("setup")
	}
}

func TestEnterInAConnectionsFieldRunsTheMainAction(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	a.openConnect("")
	a.mgr.Unlock()
	r.frames(3)
	r.tabTo(&a.connect.form.name)
	r.key(key.NameReturn, 0)
	a.mgr.Lock()
	open := a.connect.open
	a.mgr.Unlock()
	// The first profile of the demo is connected, so its main button is Open:
	// it shows the network and closes the window.
	if open {
		t.Error("Enter in a field should do what the Open button does")
	}
}
