package tui

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestPromptTracksSelectedNetworkAndRemoteNick(t *testing.T) {
	a, n := workflowFixture(t)
	a.render()
	if a.input.GetLabel() != tview.Escape("[me] > ") {
		t.Fatal(a.input.GetLabel())
	}
	n.state.Nick = "newnick"
	a.render()
	if a.input.GetLabel() != tview.Escape("[newnick] > ") {
		t.Fatal(a.input.GetLabel())
	}
	n.rememberMetadata(relay.Buffer{Name: "Server", Local: map[string]string{"nick": "upstream"}})
	a.render()
	if a.input.GetLabel() != tview.Escape("[upstream] > ") {
		t.Fatal(a.input.GetLabel())
	}
}
func TestTerminalBackgroundAndExplicitChatColors(t *testing.T) {
	a, _ := workflowFixture(t)
	if a.backgroundColor() != tcell.ColorDefault {
		t.Fatal("terminal background must be default")
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(110, 36)
	a.pages.SetRect(0, 0, 110, 36)
	a.render()
	a.pages.Draw(screen)
	var prompt strings.Builder
	for x := 0; x < 30; x++ {
		r, _, _, _ := screen.GetContent(x, 34)
		prompt.WriteRune(r)
	}
	if !strings.Contains(prompt.String(), "[me] > ") {
		t.Fatal("nickname prompt not rendered literally", prompt.String())
	}
	for _, box := range []*tview.Box{a.chat.Box, a.tree.Box, a.nicks.Box, a.input.Box} {
		x, y, w, h := box.GetInnerRect()
		x += max(0, w-1)
		y += max(0, h-1)
		_, _, s, _ := screen.GetContent(x, y)
		_, bg, _ := s.Decompose()
		if bg != tcell.ColorDefault {
			t.Fatal("pane paints over terminal background", bg)
		}
	}
	formatted := a.formatted("plain \x0304,02explicit\x0f reset")
	if !strings.Contains(formatted, ":default:") {
		t.Fatal(formatted)
	}
	a.visual.ThemeBackground = true
	a.applyVisual()
	if a.backgroundColor() != tc(a.palette.Background) {
		t.Fatal("theme background opt-in failed")
	}
}
func TestChatDragSnapshotCopyAndBufferChange(t *testing.T) {
	a, n := workflowFixture(t)
	a.clipboard = func(context.Context, string) error { return exec.ErrNotFound }
	n.state.Buffer("#go").Add(core.Entry{Text: "<me> hello 世界 e\u0301"})
	a.selected = selection{n, "#go"}
	a.render()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(110, 36)
	a.pages.SetRect(0, 0, 110, 36)
	a.pages.Draw(screen)
	a.drawChatSelection(screen)
	f := a.chatFrame
	a.chatMouse(tcell.NewEventMouse(f.x, f.y, tcell.Button1, 0), tview.MouseLeftDown)
	a.chatMouse(tcell.NewEventMouse(f.x+f.w-1, f.y, 0, 0), tview.MouseLeftUp)
	if a.chatSelection == nil {
		t.Fatal("no selection")
	}
	selected := a.chatSelection.text()
	if !strings.Contains(selected, "hello 世界 e\u0301") || strings.Contains(selected, "Network") || strings.ContainsAny(selected, "\x1b") {
		t.Fatal(selected)
	}
	previous := a.chat.GetText(false)
	n.state.Buffer("#go").Add(core.Entry{Text: "incoming"})
	a.render()
	if a.chat.GetText(false) != previous {
		t.Fatal("incoming message moved selection")
	}
	// Exercise explicit copy without invoking the operating-system clipboard.
	a.copyChat()
	if string(screen.GetClipboardData()) != selected || a.chatSelection != nil || a.view(a.selected).Hold {
		t.Fatal("copy failed or hold not restored")
	}
	a.pages.Draw(screen)
	a.drawChatSelection(screen)
	a.chatMouse(tcell.NewEventMouse(f.x, f.y, tcell.Button1, 0), tview.MouseLeftDown)
	n.state.Buffer("#other")
	a.selectBuffer(selection{n, "#other"})
	if a.chatSelection != nil {
		t.Fatal("selection leaked across buffers")
	}
}

func TestMouseSelectionThroughApplicationDispatch(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go").Add(core.Entry{Text: "hello terminal"})
	a.selected = selection{n, "#go"}
	a.render()
	runSim(t, a)
	var f chatFrame
	var screen tcell.Screen
	a.ui.QueueUpdateDraw(func() { f = a.chatFrame; screen = a.screen })
	screen.PostEvent(tcell.NewEventMouse(f.x, f.y, tcell.Button1, 0))
	waitSim(t, a, func() bool { return a.chatSelection != nil })
	// Mouse move and button-up share one low-level event in many terminals.
	screen.PostEvent(tcell.NewEventMouse(f.x+12, f.y, 0, 0))
	waitSim(t, a, func() bool { return a.chatSelection != nil && !a.chatSelection.dragging })
	a.ui.QueueUpdateDraw(func() {
		if a.chatSelection.start == a.chatSelection.end {
			t.Error("drag endpoint lost")
		}
	})
}

func TestDraggingBorderResizesPanels(t *testing.T) {
	a, _ := workflowFixture(t)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(110, 36)
	a.pages.SetRect(0, 0, 110, 36)
	a.render()
	a.pages.Draw(screen)
	tx, _, tw, _ := a.tree.GetRect()
	edge := tx + tw
	press := tcell.NewEventMouse(edge-1, 5, tcell.Button1, tcell.ModCtrl)
	if e, _ := a.chatMouse(press, tview.MouseLeftDown); e != nil {
		t.Fatal("border press should be consumed")
	}
	a.chatMouse(tcell.NewEventMouse(edge+9, 5, tcell.Button1, tcell.ModCtrl), tview.MouseMove)
	a.chatMouse(tcell.NewEventMouse(edge+9, 5, tcell.ButtonNone, tcell.ModCtrl), tview.MouseLeftUp)
	if a.widths[0] != tw+10 {
		t.Fatalf("buffer width %d, want %d", a.widths[0], tw+10)
	}
	a.pages.Draw(screen)
	// Dragging far past the limits clamps.
	a.chatMouse(tcell.NewEventMouse(a.widths[0]-1, 5, tcell.Button1, tcell.ModCtrl), tview.MouseLeftDown)
	a.chatMouse(tcell.NewEventMouse(2, 5, tcell.Button1, tcell.ModCtrl), tview.MouseMove)
	a.chatMouse(tcell.NewEventMouse(2, 5, tcell.ButtonNone, tcell.ModCtrl), tview.MouseLeftUp)
	if a.widths[0] != 10 {
		t.Fatalf("buffer width %d, want clamp to 10", a.widths[0])
	}
}

func TestOnlyTheGlyphCollapsesANetworkRow(t *testing.T) {
	a, n := workflowFixture(t)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(110, 36)
	a.pages.SetRect(0, 0, 110, 36)
	a.selected = selection{n, "#go"}
	a.render()
	a.pages.Draw(screen)
	a.findGlyphs(screen) // normally run by the app's after-draw hook
	x, y, _, _ := a.tree.GetInnerRect()
	var glyph [2]int
	found := false
	for cell := range a.glyphCells {
		if r, _, _, _ := screen.GetContent(cell[0], cell[1]); r == '▾' {
			glyph, found = cell, true
		}
	}
	if !found {
		t.Fatal("no expanded glyph drawn", x, y)
	}
	node := a.tree.GetRoot().GetChildren()[1]
	// Pressing the name must not collapse the row.
	a.chatMouse(tcell.NewEventMouse(glyph[0]+4, glyph[1], tcell.Button1, 0), tview.MouseLeftDown)
	if !node.IsExpanded() {
		t.Fatal("name press collapsed the row")
	}
	// Pressing the glyph does, and is consumed.
	if e, _ := a.chatMouse(tcell.NewEventMouse(glyph[0], glyph[1], tcell.Button1, 0), tview.MouseLeftDown); e != nil {
		t.Fatal("glyph press should be consumed")
	}
	if a.tree.GetRoot().GetChildren()[1].IsExpanded() {
		t.Fatal("glyph did not collapse the row")
	}
	// Selecting the network row opens its status window.
	a.tree.GetRoot().GetChildren()[1].GetReference()
	a.tree.SetCurrentNode(a.tree.GetRoot().GetChildren()[1])
	a.tree.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(tview.Primitive) {})
	if a.selected.name != "Server" {
		t.Fatalf("network row opened %q, want Server", a.selected.name)
	}
}
