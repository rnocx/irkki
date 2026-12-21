package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
)

func panelPress(a *app, k tcell.Key) {
	a.ui.GetInputCapture()(tcell.NewEventKey(k, 0, 0))
}

func TestClassicCatchUpNavigation(t *testing.T) {
	a := renderFixture(t)
	a.visual.CatchUp = true
	grid := classicScreen(a, 112)
	a.input.SetText("draft")
	col := strings.Index(strings.Split(grid, "\n")[22], "Catch up 3")
	if col < 0 {
		t.Fatal(grid)
	}
	a.chatMouse(tcell.NewEventMouse(col, 22, tcell.Button1, 0), tview.MouseLeftDown)
	grid = classicScreen(a, 112)
	p := &a.chrome.panel
	if !strings.Contains(grid, "Unread 3") || !strings.Contains(grid, "~founder") || len(p.rows) != 3 || p.rows[0].ref.target.name != "alice" {
		t.Fatal(grid)
	}
	panelPress(a, tcell.KeyRight)
	if p.kind != panelMentions || len(p.rows) != 2 || p.rows[0].ref.key != "9" {
		t.Fatal(p.rows)
	}
	panelPress(a, tcell.KeyLeft)
	panelPress(a, tcell.KeyEnter)
	if a.selected.name != "alice" || a.chrome.cursor != "q1" || p.kind != panelClosed {
		t.Fatal(a.selected, a.chrome.cursor)
	}
	a.jumpLast()
	if a.input.GetText() != "draft" {
		t.Fatal("lost draft")
	}
}

func TestClassicSavedAcrossNetworks(t *testing.T) {
	a := renderFixture(t)
	classicScreen(a, 112)
	original := a.selected
	other := selection{a.networks[1], "#go"}
	other.n.state.Buffer("#go").Add(core.Entry{ID: "3", At: time.Now(), Text: "<other> other project"})
	r := a.chatCache.rows[2]
	x, y, _, _ := a.chat.GetInnerRect()
	for _, action := range []tview.MouseAction{tview.MouseLeftDown, tview.MouseLeftUp} {
		a.chatMouse(tcell.NewEventMouse(x+2, y+r.start, tcell.Button1, 0), action)
	}
	if len(a.chrome.saved) != 1 || a.chrome.saved[0].key != "3" {
		t.Fatal(a.chrome.saved)
	}
	a.selectBuffer(other)
	classicScreen(a, 112)
	a.selectRow(0)
	a.ui.GetInputCapture()(tcell.NewEventKey(tcell.KeyRune, 's', 0))
	a.live()
	a.dispatch("/saved")
	grid := classicScreen(a, 112)
	if !strings.Contains(grid, "Saved 2") || !strings.Contains(grid, "libera/#go") || !strings.Contains(grid, "oftc/#go") {
		t.Fatal(grid)
	}
	panelPress(a, tcell.KeyDown)
	panelPress(a, tcell.KeyEnter)
	if a.selected != original || a.chrome.cursor != "3" {
		t.Fatal("wrong network or message")
	}
	a.dispatch("/saved")
	panelPress(a, tcell.KeyDelete)
	if len(a.chrome.saved) != 1 || a.chrome.saved[0].target != original {
		t.Fatal("delete removed wrong bookmark")
	}
	panelPress(a, tcell.KeyEscape)
	original.n.state.Buffer("#go").Entries = nil
	a.render()
	if len(a.chrome.saved) != 0 {
		t.Fatal("stale bookmark")
	}
}

func TestClassicAuthorMenuAndSearch(t *testing.T) {
	a := renderFixture(t)
	classicScreen(a, 112)
	a.input.SetText("keep this")
	if !a.clickRow(13, a.chatCache.rows[2].start) || a.chrome.panel.nick != "founder" {
		t.Fatal("author click")
	}
	grid := classicScreen(a, 112)
	if !strings.Contains(grid, "Query") || !strings.Contains(grid, "WHOIS") {
		t.Fatal(grid)
	}
	panelPress(a, tcell.KeyLeft)
	panelPress(a, tcell.KeyEnter)
	grid = classicScreen(a, 112)
	if !strings.Contains(grid, "from founder (1)") || !strings.Contains(grid, "morning everyone") {
		t.Fatal(grid)
	}
	a.dismiss()
	a.showPanel(panelNick, "founder")
	panelPress(a, tcell.KeyRight)
	panelPress(a, tcell.KeyEnter)
	if a.selected.name != "founder" {
		t.Fatal(a.selected)
	}
	a.jumpLast()
	if a.input.GetText() != "keep this" {
		t.Fatal("lost draft")
	}
}

func TestClassicPanelResizesAndCloses(t *testing.T) {
	a := renderFixture(t)
	a.visual.CatchUp = true
	classicScreen(a, 112)
	for _, width := range []int{120, 80, 64, 48, 32, 112} {
		a.dispatch("/catchup")
		grid := classicScreen(a, width)
		if !strings.Contains(grid, "Mentions") || !strings.Contains(grid, "Saved") {
			t.Fatal(grid)
		}
		panelPress(a, tcell.KeyEscape)
		if a.chrome.panel.kind != panelClosed || !a.input.HasFocus() {
			t.Fatal("escape did not restore input")
		}
	}
}

func TestClassicCatchUpOptIn(t *testing.T) {
	a := renderFixture(t)
	grid := classicScreen(a, 112)
	if strings.Contains(grid, "Catch up") || strings.Contains(grid, "★ 0") || !strings.Contains(grid, "Act:") {
		t.Fatal(grid)
	}
	a.dispatch("/catchup")
	if a.chrome.panel.kind != panelClosed || !strings.Contains(a.statusBase, "/settings layout") {
		t.Fatal(a.statusBase)
	}
	toggle := func(on bool) {
		s := a.settingsScreen("layout")
		s.form.GetFormItemByLabel("Enable Catch up ").(*tview.Checkbox).SetChecked(on)
		s.close()
	}
	toggle(true)
	if grid = classicScreen(a, 112); !strings.Contains(grid, "Catch up 3") {
		t.Fatal(grid)
	}
	a.dispatch("/catchup")
	toggle(false)
	if a.chrome.panel.kind != panelClosed {
		t.Fatal("panel stayed open")
	}
	a.toggleSaved(2)
	a.dispatch("/saved")
	panelPress(a, tcell.KeyRight)
	if a.chrome.panel.kind != panelSaved || len(a.chrome.panel.rows) != 1 {
		t.Fatal("saved lines should work independently")
	}
}
