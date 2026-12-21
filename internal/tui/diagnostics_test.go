package tui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestClassicDiagnosticPages(t *testing.T) {
	a, n := workflowFixture(t)
	a.setClassic(true)
	n.profile.Address = "irc.example.org:6697"
	n.status = "connected"
	n.diagnostics.Dial()
	n.connectionError = "sensitive raw error"
	a.input.SetText("draft")
	a.send("/netstatus")
	grid := classicScreen(a, 110)

	if !strings.Contains(grid, "irc.example.org") || !strings.Contains(grid, "Overview") {
		t.Fatal(grid)
	}
	focus := func(p tview.Primitive) { a.ui.SetFocus(p) }
	for _, key := range []tcell.Key{tcell.KeyTab, tcell.KeyEnter, tcell.KeyDown, tcell.KeyEnter} {
		a.pages.InputHandler()(tcell.NewEventKey(key, 0, 0), focus)
	}
	if text := classicScreen(a, 110); !strings.Contains(text, "Capabilities") {
		t.Fatal(text)
	}
	a.dismiss()
	a.diagnosticPage(n, 3)
	grid = classicScreen(a, 110)
	if a.input.GetText() != "draft" {
		t.Fatal("diagnostics modified composer")
	}
	if !strings.Contains(grid, "Copy report") || strings.Contains(grid, n.connectionError) {
		t.Fatal(grid)
	}
}
