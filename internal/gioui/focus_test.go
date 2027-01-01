//go:build cgo && !ci

package gioui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
)

// tabTo presses Tab until tag has the focus.
func (r *keyRig) tabTo(tag any) {
	r.t.Helper()
	for i := 0; i < 200; i++ {
		if r.focused(tag) {
			return
		}
		r.key(key.NameTab, 0)
	}
	r.t.Fatalf("Tab never reached %T", tag)
}

// press is a key pressed and let go: buttons act on the release.
func (r *keyRig) press(name key.Name) {
	r.router.Queue(key.Event{Name: name, State: key.Press})
	r.frames(2)
	r.router.Queue(key.Event{Name: name, State: key.Release})
	r.frames(3)
}

// walk tabs through want in order, then back again with Shift+Tab.
func (r *keyRig) walk(what string, want []any) {
	r.t.Helper()
	r.tabTo(want[0])
	for i, w := range want[1:] {
		r.key(key.NameTab, 0)
		if !r.focused(w) {
			r.t.Fatalf("%s: Tab %d went to stop %s", what, i+1, r.which())
		}
	}
	for i := len(want) - 2; i >= 0; i-- {
		r.key(key.NameTab, key.ModShift)
		if !r.focused(want[i]) {
			r.t.Fatalf("%s: Shift+Tab to step %d went to stop %s", what, i, r.which())
		}
	}
}

func (r *keyRig) open(f func()) {
	r.a.mgr.Lock()
	f()
	r.a.mgr.Unlock()
	r.frames(4)
}

func TestTabOrderInSettings(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.open(func() { a.openSettings("sidebar") })
	s := &a.settings
	want := []any{}
	for i := range s.tabBtn {
		want = append(want, &s.tabBtn[i])
	}
	for _, k := range []string{"tabs", "flatnets", "numbers", "row-irkki", "row-mentions", "row-catchup", "row-saved", "row-scripts", "merge-irkki"} {
		want = append(want, s.bools[k])
	}
	want = append(want, &s.close)
	r.walk("settings", want)
	r.tabTo(&s.close)
	r.key(key.NameTab, 0)
	if !r.focused(&s.tabBtn[0]) {
		t.Errorf("Tab after Close went to stop %s, not the first tab", r.which())
	}
}

func TestSpaceAndEnterWorkButtonsAndCheckBoxes(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.open(func() { a.openSettings("sidebar") })
	s := &a.settings
	r.tabTo(s.bools["tabs"])
	was := a.sidebarTabs
	r.press(key.NameSpace)
	if a.sidebarTabs == was {
		t.Error("Space did not toggle the check box")
	}
	r.press(key.NameReturn)
	if a.sidebarTabs != was {
		t.Error("Enter did not toggle it back")
	}
	r.tabTo(&s.tabBtn[1])
	r.press(key.NameSpace)
	if s.tab != 1 {
		t.Errorf("Space on a tab left tab %d", s.tab)
	}
	r.tabTo(&s.close)
	r.press(key.NameReturn)
	if s.open {
		t.Error("Enter on Close did not close")
	}
}

// Every control of every page can be reached, scrolled into view, in a window
// too short to show the page at once.
func TestTabScrollsTheSettingsPages(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.size = image.Pt(800, 420)
	a.mgr.Lock()
	a.textSize = 18
	a.mgr.Unlock()
	r.open(func() { a.openSettings("layout") })
	s := &a.settings
	if s.body.Position.Count >= len(a.settingsLayout()) {
		t.Fatal("the page should not fit, for this test to mean anything")
	}
	bools := func() (out []any) {
		for _, k := range []string{"buffers", "nicks", "events", "groupevents", "quiet", "colornicks", "groupnicks",
			"colornicklist", "compactinput", "ircformat", "previews", "typing-show", "typing-send", "stamps", "modes"} {
			if b := s.bools[k]; b != nil {
				out = append(out, b)
			} else {
				out = append(out, k) // not drawn yet
			}
		}
		return out
	}
	r.tabTo(&s.tabBtn[5])
	r.key(key.NameTab, 0)
	for i := 0; i < 15; i++ {
		if !r.focused(bools()[i]) {
			t.Fatalf("check box %d: focus on stop %s", i, r.which())
		}
		r.key(key.NameTab, 0)
	}
	for _, want := range []any{&s.nickPre, &s.nickSuf, &s.scroll, &s.keysBtn, &s.wordsBtn, &s.close, &s.tabBtn[0]} {
		if !r.focused(want) {
			t.Fatalf("after the check boxes: focus on stop %s, want %T", r.which(), want)
		}
		r.key(key.NameTab, 0)
	}
	// And backwards, from the top into the end of a page scrolled to its start.
	a.mgr.Lock()
	s.body.ScrollTo(0)
	a.mgr.Unlock()
	r.frames(3)
	r.tabTo(&s.close)
	for _, want := range []any{&s.wordsBtn, &s.keysBtn, &s.scroll, &s.nickSuf, &s.nickPre, bools()[14], bools()[13]} {
		r.key(key.NameTab, key.ModShift)
		if !r.focused(want) {
			t.Fatalf("Shift+Tab: focus on stop %s, want %T", r.which(), want)
		}
	}
}

func TestTabOrderInTheConnectionsWindow(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.open(func() { a.openConnect("") })
	c := &a.connect
	f := &c.form
	a.mgr.Lock()
	row, _ := a.selRow()
	p, s, e := actionsFor(row.phase, row.paused, row.n == nil)
	tabs := a.visibleTabs()
	a.mgr.Unlock()
	want := []any{&c.filter, &c.relayBtn, &c.newBtn}
	if e != actNone {
		want = append(want, &c.extra)
	}
	if s != actNone {
		want = append(want, &c.secondary)
	}
	if p != actNone {
		want = append(want, &c.primary)
	}
	for _, i := range tabs {
		want = append(want, &c.tabBtns[i])
	}
	for i := range f.kindChips {
		want = append(want, &f.kindChips[i])
	}
	want = append(want, &f.name, &f.nick, &f.server, &f.port, &f.tls, &f.onStart, &f.reconnect, &c.delBtn)
	r.walk("connections", want)

	r.tabTo(&c.tabBtns[tabSSH])
	r.press(key.NameReturn)
	if c.tab != tabSSH {
		t.Fatal("Enter on a tab did not open it")
	}
	r.walk("SSH tab", []any{&c.tabBtns[tabAdvanced], &f.tr.ssh, &f.tr.host, &f.tr.port, &f.tr.modeChips[0]})
}

func TestTabOrderInADialog(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.open(a.openHighlightWords)
	d := a.dlg
	want := []any{d.rows[0].ed, d.rows[1].ed}
	for _, act := range d.actions {
		want = append(want, &act.btn)
	}
	r.walk("dialog", want)
}

// From an empty message box Tab goes round the window's buttons; with text in
// it, Tab completes as before.
func TestTabFromTheMessageBox(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	a.demoOTR = true
	n := a.networks()[0]
	a.selectBuffer(n, "Mira")
	n.Client = &sessionOTR{}
	a.mgr.Unlock()
	r.frames(3)
	otrBtn := func(id string) any { return a.click("otr:" + id) }
	r.walk("window", []any{&a.input, &a.send, &a.plus, &a.disconnectBtn, &a.cog, otrBtn("start"), otrBtn("end"), otrBtn("verify"), &a.attach, &a.input})

	r.tabTo(&a.cog)
	r.press(key.NameSpace)
	if a.menu == nil {
		t.Fatal("Space on the cogwheel opens its menu")
	}
	r.frames(3)
	first := a.click("menu:" + a.menu.items[0].label)
	if !r.focused(first) {
		t.Errorf("a menu opened by keyboard starts on stop %s", r.which())
	}
	r.press(key.NameReturn)
	if !a.settings.open {
		t.Fatal("Enter on the menu item")
	}
	r.frames(3)
	if !r.focused(&a.settings.tabBtn[0]) {
		t.Errorf("Settings opened by keyboard starts on stop %s", r.which())
	}
	r.key(key.NameEscape, 0)
	r.frames(2)

	r.tabTo(&a.cog)
	r.key(key.NameEscape, 0)
	if !r.focused(&a.input) {
		t.Error("Esc on a button goes back to the message box")
	}
	r.typ("Mi")
	a.input.SetCaret(2, 2) // a window driver reports the caret; the rig can't
	r.key(key.NameTab, 0)
	if got := a.input.Text(); got == "Mi" || !r.focused(&a.input) {
		t.Errorf("Tab after a word should complete it: %q", got)
	}
}

// A click doesn't move the keyboard to what was clicked, so no ring is left
// behind by the mouse.
func TestClickingAButtonLeavesTheFocus(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.open(func() { a.openSettings("") })
	pos := f32.Pt(640, 80)
	r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	r.frames(3)
	for i := range a.settings.tabBtn {
		if r.focused(&a.settings.tabBtn[i]) {
			t.Error("a clicked tab took the focus")
		}
	}
}

// The channel browser draws only the rows on screen; Tab walks all of them,
// and Shift+Tab from the top starts at the last.
func TestTabWalksALongList(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.size = image.Pt(900, 420)
	r.open(func() {
		n := a.networks()[0]
		a.browser.net, a.browser.gen, a.browser.open = n, n.Gen, true
		a.browser.list.Axis = layout.Vertical
		a.focusTag = &a.browser.query
	})
	b := &a.browser
	a.mgr.Lock()
	var rows []any
	for _, c := range a.browserResults() {
		rows = append(rows, a.click("list:"+c.Name))
	}
	a.mgr.Unlock()
	if len(rows) < 8 || b.list.Position.Count >= len(rows) {
		t.Fatalf("want more channels than fit: %d, %d shown", len(rows), b.list.Position.Count)
	}
	want := append([]any{&b.closeB, &b.query, &b.min, &b.hideJoin, &b.sortBtn, &b.fetch}, rows...)
	r.walk("browser", append(want, &b.closeB))
	b.list.ScrollTo(0)
	r.tabTo(&b.closeB)
	r.key(key.NameTab, key.ModShift)
	r.frames(10)
	if !r.focused(rows[len(rows)-1]) {
		t.Errorf("Shift+Tab into the list: stop %s", r.which())
	}
}

// A narrow window scrolls the Connections tabs sideways; Tab still reaches
// every one, both ways.
func TestTabWalksScrolledConnectionTabs(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.size = image.Pt(660, 600)
	a.mgr.Lock()
	a.textSize = 24
	a.mgr.Unlock()
	r.open(func() { a.openConnect("") })
	c := &a.connect
	a.mgr.Lock()
	tabs := a.visibleTabs()
	a.mgr.Unlock()
	if c.tabList.Position.Count >= len(tabs) {
		t.Fatal("the tabs should not fit, for this test to mean anything")
	}
	var want []any
	for _, i := range tabs {
		want = append(want, &c.tabBtns[i])
	}
	r.walk("tabs", append(want, &c.form.kindChips[0]))
}

// The same on the Appearance page, with its own list of themes inside it.
func TestTabScrollsAppearance(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.size = image.Pt(800, 420)
	r.open(func() { a.openSettings("appearance") })
	s := &a.settings
	r.tabTo(&s.tabBtn[5])
	r.key(key.NameTab, 0)
	if !r.focused(a.click("theme:" + s.themes[0])) {
		t.Fatalf("first theme: stop %s", r.which())
	}
	for _, name := range s.themes[1:] {
		r.key(key.NameTab, 0)
		if !r.focused(a.click("theme:" + name)) {
			t.Fatalf("theme %s: stop %s", name, r.which())
		}
	}
	var want []any
	want = append(want, &s.themeBtn)
	for _, f := range bundledFonts {
		want = append(want, a.click("font:"+f))
	}
	want = append(want, &s.fontBtn, &s.sizeDown, &s.sizeUp, "adaptive", &s.imageBtn, &s.close)
	for _, w := range want {
		r.key(key.NameTab, 0)
		if w == "adaptive" {
			w = s.bools["adaptive"]
		}
		if !r.focused(w) {
			t.Fatalf("want %T after the themes: stop %s", w, r.which())
		}
	}
}

// Presses that arrive together, as with a held key, each move one stop.
func TestTabsInOneFrameAllCount(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.open(func() { a.openSettings("") })
	for i := 0; i < 3; i++ {
		r.router.Queue(key.Event{Name: key.NameTab, State: key.Press}, key.Event{Name: key.NameTab, State: key.Release})
	}
	r.frames(4)
	if !r.focused(&a.settings.tabBtn[2]) {
		t.Errorf("three Tabs: stop %s", r.which())
	}
}

// Leaving a list whose last rows hold nothing goes on to what follows it, not
// back to the top of the page around it.
func TestTabLeavesAListThatEndsWithoutControls(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.size = image.Pt(700, 420)
	var outer, inner widget.List
	outer.Axis, inner.Axis = layout.Vertical, layout.Vertical
	var btns [4]widget.Clickable
	row := func(i int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return a.clickable(gtx, &btns[i], 4, a.sans(13, a.col.Fg, "row").Layout)
		}
	}
	text := func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(10, 60)}
	}
	router := r.router
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(300, 130)), Source: router.Source()}
		a.stops = a.stops[:0]
		clear(a.stopAt)
		if a.focusTag != nil {
			gtx.Execute(key.FocusCmd{Tag: a.focusTag})
			a.focusTag = nil
		}
		items := []layout.Widget{row(0), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = 70
			in := []layout.Widget{row(1), text, text, text}
			return a.list(gtx, &inner, len(in), func(gtx layout.Context, i int) layout.Dimensions { return in[i](gtx) })
		}, row(2), row(3)}
		a.list(gtx, &outer, len(items), func(gtx layout.Context, i int) layout.Dimensions { return items[i](gtx) })
		a.endStops(gtx)
		router.Frame(gtx.Ops)
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.settings.open = true // any overlay: the walk is not the main window's
	frames := func() {
		for range 20 {
			frame()
		}
	}
	frames()
	for i, want := range []int{0, 1, 2, 3} {
		gtx := layout.Context{Ops: new(op.Ops), Source: router.Source()}
		a.tabStop(gtx, false)
		frames()
		if !r.focused(&btns[want]) {
			t.Fatalf("Tab %d: not on button %d", i+1, want)
		}
	}
}
