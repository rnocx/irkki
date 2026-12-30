package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
)

func classicScreen(a *app, w int) string {
	s := renderTo(a, w, 24)
	defer s.Fini()
	return screenGrid(s)
}

func TestClassicAdaptivePanels(t *testing.T) {
	a := renderFixture(t)
	for _, w := range []int{120, 100, 99, 80, 79, 60, 59, 48, 90, 112} {
		grid := classicScreen(a, w)
		if strings.Contains(grid, "~founder") != (w >= 80) || strings.Contains(grid, "#linux") != (w >= 60) {
			t.Fatalf("unexpected panels at %d\n%s", w, grid)
		}
		if w < 80 {
			a.toggleNicks()
			if !strings.Contains(classicScreen(a, w), "~founder") {
				t.Fatal("temporary reveal failed")
			}
		}
		if !a.showNicks || !a.showBuffers {
			t.Fatal("resize changed preferences")
		}
	}
	a.toggleNicks()
	classicScreen(a, 70)
	if strings.Contains(classicScreen(a, 120), "~founder") {
		t.Fatal("resize lost explicit hide")
	}
}

func TestClassicFindAndQuote(t *testing.T) {
	a := renderFixture(t)
	classicScreen(a, 112)
	a.input.SetText("draft")
	capture := a.ui.GetInputCapture()
	capture(tcell.NewEventKey(tcell.KeyCtrlF, 0, tcell.ModCtrl))
	field, ok := a.ui.GetFocus().(*tview.InputField)
	if !ok {
		t.Fatal("find field missing")
	}
	field.SetText("MORNING")
	if grid := classicScreen(a, 112); !strings.Contains(grid, "Find #go (1)") {
		t.Fatal(grid)
	}
	field.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { a.ui.SetFocus(p) })
	if a.chrome.cursor != "3" || !a.view(a.selected).Hold {
		t.Fatal("result not selected")
	}
	if grid := classicScreen(a, 112); !strings.Contains(grid, "Quote Live") {
		t.Fatal(grid)
	}
	for _, r := range "jkq" {
		capture(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	if a.input.GetText() != "> founder morning everyone draft" || a.view(a.selected).Hold || !a.input.HasFocus() {
		t.Fatal(a.input.GetText())
	}
	capture(tcell.NewEventKey(tcell.KeyPgUp, 0, 0))
	if a.chrome.cursor == "" {
		t.Fatal("PageUp should select a message")
	}
	capture(tcell.NewEventKey(tcell.KeyEscape, 0, 0))
	if a.view(a.selected).Hold {
		t.Fatal("escape did not resume live")
	}
}

func TestClassicClickWrappedLineAndBurst(t *testing.T) {
	a := renderFixture(t)
	b := a.selected.n.state.Buffer(a.selected.name)
	for _, id := range []string{"a", "b", "c"} {
		b.Add(core.Entry{ID: id, At: time.Now(), Text: "* " + id + " joined #go", Kind: core.EventJoin})
	}
	grid := classicScreen(a, 112)
	click := func(label string) {
		for y, line := range strings.Split(grid, "\n") {
			if strings.Contains(line, label) {
				for _, action := range []tview.MouseAction{tview.MouseLeftDown, tview.MouseLeftUp} {
					a.chatMouse(tcell.NewEventMouse(46, y, tcell.Button1, 0), action)
				}
				return
			}
		}
		t.Fatal(label, grid)
	}
	click("+ 3 joins")
	grid = classicScreen(a, 112)
	click("a joined")
	if !strings.Contains(classicScreen(a, 112), "+ 3 joins") {
		t.Fatal("group did not close")
	}
	a.jumpResult(a.selected, "b")
	if a.chrome.cursor != "b" || !strings.Contains(classicScreen(a, 112), "b joined") {
		t.Fatal("folded match was not revealed")
	}
	a.live()
	grid = classicScreen(a, 112)
	click("hanging indent")
	if a.chrome.cursor != "5" {
		t.Fatal("wrapped row selected", a.chrome.cursor)
	}
}

func TestClassicPickerAndStatus(t *testing.T) {
	a := renderFixture(t)
	classicScreen(a, 112)
	a.switcher()
	field := a.ui.GetFocus().(*tview.InputField)
	field.SetText("7")
	field.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { a.ui.SetFocus(p) })
	if a.selected.name != "#debian" {
		t.Fatal(a.selected.name)
	}
	a.dispatch("/status")
	if grid := classicScreen(a, 112); !strings.Contains(grid, "Classic status bar") {
		t.Fatal(grid)
	}
	a.dismiss()
	a.visual.StatusFields = "destination,activity"
	if slices.Contains(a.infoFields(), "09:10") {
		t.Fatal("minimal still shows clock")
	}
}

func TestStatusBarSwitcherClickCanBeDisabled(t *testing.T) {
	a := renderFixture(t)
	status := func() string { return strings.Split(classicScreen(a, 112), "\n")[22] }
	click := func(x, y int) bool {
		e, _ := a.chatMouse(tcell.NewEventMouse(x, y, tcell.Button1, 0), tview.MouseLeftDown)
		return e == nil
	}
	destination := strings.Index(status(), "3:libera")
	if destination < 0 {
		t.Fatal("no destination on the status bar")
	}
	click(destination, 22)
	if !a.pages.HasPage("dialog") {
		t.Fatal("the switcher should open by default")
	}
	a.dismiss()

	box := func() *tview.Checkbox {
		form := a.settingsScreen("layout").form
		for i := 0; i < form.GetFormItemCount(); i++ {
			if c, ok := form.GetFormItem(i).(*tview.Checkbox); ok && strings.HasPrefix(c.GetLabel(), "Click status bar") {
				return c
			}
		}
		t.Fatal("setting is missing")
		return nil
	}
	if c := box(); !c.IsChecked() {
		t.Fatal("setting should start on")
	} else {
		c.SetChecked(false)
	}
	a.dismiss()
	status()
	if !click(destination, 22) || a.pages.HasPage("dialog") {
		t.Fatal("a disabled click should be swallowed without opening the switcher")
	}
	click(2, 22)
	if !a.pages.HasPage("dialog") {
		t.Fatal("the clock should still open its dialog")
	}
	a.dismiss()
	status()
	left, top, _, _ := a.chrome.topic.GetRect()
	click(left+1, top)
	if !a.pages.HasPage("dialog") {
		t.Fatal("the topic should still open the switcher")
	}
	a.dismiss()
	click(strings.Index(status(), "5!alice"), 22)
	if a.selected.name != "alice" {
		t.Fatal("activity numbers should still jump")
	}
}

func TestStatusBarItemsAreBracketedAndKeepTheirClicks(t *testing.T) {
	a := renderFixture(t)
	row := func(w int) string { return strings.TrimSpace(strings.Split(classicScreen(a, w), "\n")[22]) }
	bar := row(112)
	if !strings.HasPrefix(bar, "[09:10] [3:libera/#go] [Act: 5!alice,4,7]") || !strings.HasSuffix(bar, "[2/2 online]") {
		t.Fatalf("status bar = %q", bar)
	}
	hitAt := func(label string) bool {
		x := strings.Index(strings.Split(classicScreen(a, 112), "\n")[22], label)
		for _, hit := range a.chrome.hits {
			if x >= 0 && x >= hit.start && x < hit.end {
				return true
			}
		}
		return false
	}
	for _, label := range []string{"09:10", "5!alice", "4,7", "7]", "2/2"} {
		if !hitAt(label) {
			t.Errorf("%q is not clickable", label)
		}
	}
	a.visual.CatchUp = true
	for _, w := range []int{120, 80, 60, 50, 40, 30, 20, 12} {
		bar := row(w)
		if strings.Count(bar, "[") != strings.Count(bar, "]") {
			t.Errorf("unbalanced status bar at %d columns: %q", w, bar)
		}
	}
}

func TestStatusBarSwitcherSettingSurvivesARestart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	a := newApp()
	t.Cleanup(a.cancel)
	a.persist = true
	a.visual.DisableStatusSwitcher = true
	a.saveVisual()
	b := newApp()
	t.Cleanup(b.cancel)
	b.loadVisual()
	if !b.visual.DisableStatusSwitcher {
		t.Fatal("setting was lost")
	}
}

func TestClassicClickableStatusAndNicks(t *testing.T) {
	a := renderFixture(t)
	grid := classicScreen(a, 112)
	click := func(x, y int) { a.chatMouse(tcell.NewEventMouse(x, y, tcell.Button1, 0), tview.MouseLeftDown) }
	a.input.SetText("draft")
	x, y, _, _ := a.nicks.GetInnerRect()
	click(x+2, y)
	if !strings.Contains(classicScreen(a, 112), "Address") {
		t.Fatal("missing nick menu")
	}
	a.ui.GetInputCapture()(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if got := a.input.GetText(); got != "founder: draft" {
		t.Fatal(got)
	}
	click(a.chrome.findX, 0)
	if !a.pages.HasPage("dialog") {
		t.Fatal("header Find")
	}
	a.dismiss()
	a.view(a.selected).Hold = true
	grid = classicScreen(a, 112)
	status := strings.Split(grid, "\n")[22]
	col := strings.Index(status, "↓ Back to live")
	if col < 0 {
		t.Fatal(grid)
	}
	click(col+2, 22)
	if a.view(a.selected).Hold {
		t.Fatal("still held")
	}
	status = strings.Split(classicScreen(a, 112), "\n")[22]
	click(strings.Index(status, "5!alice"), 22)
	if a.selected.name != "alice" {
		t.Fatal(status)
	}
}
