package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/help"
)

// helpScreen draws the app twice, since the first frame may only size the panes.
func helpScreen(t *testing.T, a *app, w, h int) string {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(w, h)
	a.pages.SetRect(0, 0, w, h)
	for range 2 {
		a.pages.Draw(screen)
		a.drawChatSelection(screen)
		a.render()
	}
	a.pages.Draw(screen)
	var b strings.Builder
	for y := range h {
		for x := 0; x < w; {
			ch, _, _, cw := screen.GetContent(x, y)
			b.WriteRune(ch)
			x += max(1, cw)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// typeKey sends a key the way the event loop does.
func typeKey(a *app, key tcell.Key, r rune) {
	if e := a.ui.GetInputCapture()(tcell.NewEventKey(key, r, 0)); e != nil {
		a.pages.InputHandler()(e, func(p tview.Primitive) { a.ui.SetFocus(p) })
	}
}

func typeText(a *app, text string) {
	for _, r := range text {
		typeKey(a, tcell.KeyRune, r)
	}
}

func helpCommand(a *app) string { i, _ := a.help.view.Selected(); return i.Name }

func TestHelpBufferFiltersAndHandsTheCommandToChat(t *testing.T) {
	for _, classic := range []bool{true, false} {
		t.Run(fmt.Sprintf("classic=%v", classic), func(t *testing.T) {
			a := renderFixture(t)
			a.setClassic(classic)
			chat, before := a.selected, len(a.jumpList())
			a.send("/help")
			if !isHelp(a.selected) || len(a.jumpList()) != before+1 || a.jumpList()[before] != a.helpSelection() {
				t.Fatalf("selected %v in %v", a.selected, a.jumpList())
			}
			screen := helpScreen(t, a, 112, 30)
			for _, want := range []string{"Help  commands and shortcuts", "/query nick", "Moderation", "Filter", "Tab section", "Esc back"} {
				if !strings.Contains(screen, want) {
					t.Fatalf("no %q on screen:\n%s", want, screen)
				}
			}
			typeText(a, "ban")
			if helpCommand(a) != "/ban" || !strings.Contains(helpScreen(t, a, 112, 30), "Esc clear") {
				t.Fatalf("filtering selected %q", helpCommand(a))
			}
			typeKey(a, tcell.KeyEnter, 0)
			if a.selected != chat || a.input.GetText() != "/ban " {
				t.Fatalf("Enter left %q in %v", a.input.GetText(), a.selected)
			}
			// Going back finds the filter as it was. Escape clears it, then leaves.
			a.setComposer("")
			a.jumpTo(a.helpSelection())
			if a.input.GetText() != "ban" {
				t.Fatalf("filter = %q", a.input.GetText())
			}
			typeKey(a, tcell.KeyEscape, 0)
			if !isHelp(a.selected) || a.input.GetText() != "" {
				t.Fatal("the first Escape should clear the filter")
			}
			typeKey(a, tcell.KeyEscape, 0)
			if a.selected != chat {
				t.Fatal("the second Escape should go back to chat")
			}
			a.jumpTo(a.helpSelection())
			press(a, tcell.KeyCtrlW, 0, tcell.ModCtrl)
			if a.selected != chat || len(a.jumpList()) != before {
				t.Fatal("Ctrl+W should close Help")
			}
		})
	}
}

func TestHelpKeepsTheDraftItReplaces(t *testing.T) {
	a := renderFixture(t)
	a.setComposer("half a thought")
	a.openHelp("topic")
	typeKey(a, tcell.KeyEnter, 0)
	if a.input.GetText() != "/topic " {
		t.Fatalf("composer = %q", a.input.GetText())
	}
	typeKey(a, tcell.KeyUp, 0)
	if a.input.GetText() != "half a thought" {
		t.Fatalf("draft lost: %q", a.input.GetText())
	}
}

func TestHelpKeysMoveAndSwitchSections(t *testing.T) {
	a := renderFixture(t)
	a.openHelp("")
	helpScreen(t, a, 100, 24)
	first := helpCommand(a)
	typeKey(a, tcell.KeyDown, 0)
	second := helpCommand(a)
	typeKey(a, tcell.KeyUp, 0)
	if first == second || helpCommand(a) != first {
		t.Fatalf("%s then %s", first, second)
	}
	typeKey(a, tcell.KeyTab, 0)
	if a.help.view.Section() != "Chat" {
		t.Fatalf("Tab opened %s", a.help.view.Section())
	}
	typeKey(a, tcell.KeyBacktab, 0)
	typeKey(a, tcell.KeyBacktab, 0)
	if a.help.view.Section() != help.Keys {
		t.Fatalf("Shift+Tab opened %s", a.help.view.Section())
	}
	typeKey(a, tcell.KeyEnter, 0)
	if !isHelp(a.selected) {
		t.Fatal("a shortcut has nothing to put in the composer")
	}
	// Every item stays on screen while the selection passes over it.
	a.openHelp("")
	for range a.help.view.Matches() {
		if screen := helpScreen(t, a, 100, 24); !strings.Contains(screen, "› "+helpCommand(a)) {
			t.Fatalf("%s is off screen:\n%s", helpCommand(a), screen)
		}
		typeKey(a, tcell.KeyDown, 0)
	}
}

func TestHelpNamesOneCommand(t *testing.T) {
	a := renderFixture(t)
	chat := a.selected
	a.send("/help nonsense")
	if a.selected != chat || !strings.Contains(a.statusBase, "No such command") {
		t.Fatalf("%v %q", a.selected, a.statusBase)
	}
	a.send("/help width")
	if !isHelp(a.selected) || helpCommand(a) != "/width" {
		t.Fatalf("selected %q", helpCommand(a))
	}
	if d := a.helpDetail(80, 5); len(d) < 2 || !strings.Contains(d[1], "Resize a sidebar") {
		t.Fatalf("the description should follow the command: %q", d)
	}
}

func TestHelpMouse(t *testing.T) {
	a := renderFixture(t)
	chat := a.selected
	a.openHelp("")
	helpScreen(t, a, 112, 30)
	click := func(x, y int) {
		for _, action := range []tview.MouseAction{tview.MouseLeftDown, tview.MouseLeftUp, tview.MouseLeftClick} {
			a.chatMouse(tcell.NewEventMouse(x, y, tcell.Button1, 0), action)
		}
		helpScreen(t, a, 112, 30)
	}
	x, y, _, _ := a.nicks.GetInnerRect()
	click(x+1, y+3)
	if a.help.view.Section() != "Buffers" {
		t.Fatalf("clicked %s", a.help.view.Section())
	}
	x, y, _, _ = a.chat.GetInnerRect()
	click(x+4, y+1)
	want := a.help.view.Matches()[1].Name
	if helpCommand(a) != want || a.ui.GetFocus() != a.input {
		t.Fatalf("clicked %s, want %s", helpCommand(a), want)
	}
	click(x+4, y+1)
	if a.selected != chat || !strings.HasPrefix(a.input.GetText(), want) {
		t.Fatalf("a second click left %q", a.input.GetText())
	}
}

func TestHelpFitsSmallScreensAndNoNetworks(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	a.openHelp("")
	for _, size := range [][2]int{{40, 10}, {59, 16}, {70, 8}, {20, 5}} {
		helpScreen(t, a, size[0], size[1])
	}
	b := newApp()
	defer b.cancel()
	b.openHelp("connect")
	typeKey(b, tcell.KeyEnter, 0)
	if isHelp(b.selected) || b.input.GetText() != "/connect " {
		t.Fatalf("composer = %q", b.input.GetText())
	}
}
