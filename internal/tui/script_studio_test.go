package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/irc"
)

func TestStudioDockEditAndEvents(t *testing.T) {
	a, n := scriptFixture(t, map[string]string{"demo.lua": `irkki.status("Ready")`}, "demo")
	a.scripts.Trace = a.traceScript
	a.setClassic(true)
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "alice"}, {Nick: "me"}})
	a.input.SetText("draft")
	a.scriptCommand("/script")
	grid := classicScreen(a, 120)
	if a.selected.name != "#go" || !strings.Contains(grid, "alice") || !strings.Contains(grid, "[Local]") || !strings.Contains(grid, "Ready") || strings.Contains(grid, "Catch up") || strings.Contains(grid, "Ctrl+N") {
		t.Fatal(grid)
	}
	a.scriptCommand("/script edit demo")
	drainScriptJobs(a)
	if a.studio.editor == nil || a.ui.GetFocus() != a.studio.editor {
		t.Fatal("no editor focus")
	}
	code := `irkki.command("/example",{},function() irkki.status("Ran") end)
 local w=irkki.window("Links")
 w:button("Run","/example")
 irkki.status("Loaded")`
	a.studio.editor.SetText(code, false)
	if a.ui.GetInputCapture()(tcell.NewEventKey(tcell.KeyCtrlS, 0, tcell.ModCtrl)) != nil {
		t.Fatal("apply key")
	}
	drainScriptJobs(a)
	grid = classicScreen(a, 120)
	if !strings.Contains(grid, "Loaded") || !strings.Contains(grid, "Apply & reload") || a.studio.source.Text != code {
		t.Fatal(grid)
	}
	a.hideStudio()
	if a.input.GetText() != "draft" {
		t.Fatal("draft lost")
	}
	a.selectBuffer(selection{a.windowsNet, "demo/Links"})
	grid = classicScreen(a, 120)
	if !strings.Contains(grid, "Run") {
		t.Fatal(grid)
	}
	for _, hit := range a.chrome.hits {
		_, y, _, _ := a.chrome.info.GetRect()
		if hit.end-hit.start == 3 {
			a.classicClick(hit.start, y)
			break
		}
	}
	drainScriptJobs(a)
	if a.scripts.Scripts()[0].Status() != "Ran" {
		t.Fatal("button did not invoke command")
	}
	a.scriptCommand("/script events")
	grid = classicScreen(a, 120)
	if !strings.Contains(grid, "/example") {
		t.Fatal(grid)
	}

	a.hideStudio()
	if !a.studioKey(tcell.NewEventKey(tcell.KeyF8, 0, 0)) || !a.studio.open {
		t.Fatal("binding")
	}
	a.studioMouse(0, 0, tview.MouseScrollUp)
	if a.studio.index != 0 {
		t.Fatal("scroll")
	}
}

func TestStudioEditorRetainsDraftOnFailure(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"demo.lua": "-- original"})
	a.setClassic(true)
	a.scriptCommand("/script edit demo")
	drainScriptJobs(a)
	a.studio.editor.SetText("function (", false)
	a.applyScript()
	drainScriptJobs(a)
	if a.studio.note == "" || a.studio.source.Text != "-- original" {
		t.Fatal("expected syntax error")
	}
	a.hideStudio()
	a.scriptCommand("/script edit demo")
	if a.studio.editor.GetText() != "function (" {
		t.Fatal("unsaved code lost")
	}
	for _, key := range []tcell.Key{tcell.KeyCtrlSpace, tcell.KeyRight, tcell.KeyEnter} {
		if !a.studioKey(tcell.NewEventKey(key, 0, 0)) {
			t.Fatal("editor action key", key)
		}
	}
	if a.studio.editor.GetText() != "-- original" {
		t.Fatal("revert")
	}
	for _, width := range []int{44, 60, 80, 120} {
		classicScreen(a, width)
	}
}

func TestStudioIRCNotifications(t *testing.T) {
	a, n := scriptFixture(t, map[string]string{"hooks.lua": `
 irkki.on("away_changed",function(ev) assert(ev.nick=="iris" and ev.away) end)
 irkki.on("history_restored",function(ev) assert(ev.buffer=="#go" and ev.count==1) end)
 irkki.on("layout_changed",function(ev) assert(ev.buffer=="#go" and ev.split=="") end)
 irkki.on("reconnected",function(ev) assert(ev.network=="Network") end)
 `}, "hooks")
	delivered := make(chan string, 4)
	a.scripts.Trace = func(name, event string, err error) {
		if err != nil {
			event = err.Error()
		}
		delivered <- event
	}
	a.ircMessage(n, irc.Message{Command: "AWAY", Prefix: "iris!i@host", Params: []string{"busy"}})
	a.historyBatch(n, &irc.HistoryBatch{Target: "#go", Messages: []irc.Message{live("iris", "#go", "old")}})
	a.applyBufferLayout(a.selected, selection{}, false, false, 50)
	n.retry.Attempts = 1
	a.ircMessage(n, irc.Message{Command: "001", Params: []string{"me", "Welcome"}})
	for _, want := range []string{"away_changed", "history_restored", "layout_changed", "reconnected"} {
		select {
		case got := <-delivered:
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missing", want)
		}
	}
}

func TestStudioApprovalBeforeWrite(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"demo.lua": "-- original"})
	a.setClassic(true)
	a.scriptCommand("/script edit demo")
	drainScriptJobs(a)
	a.studio.editor.SetText("--[[irkki\npermissions=['log']\n]]", false)
	a.applyScript()
	drainScriptJobs(a)
	if !a.pages.HasPage("dialog") {
		t.Fatal("approval missing")
	}
	src, err := a.scripts.LocalSource("demo")
	if err != nil || src.Text != "-- original" {
		t.Fatal("wrote before approval", err)
	}
	a.dismiss()
	if a.ui.GetFocus() != a.studio.editor {
		t.Fatal("editor focus lost")
	}
}

func TestStudioTabsFromTheKeyboard(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"demo.lua": "-- original"})
	a.setClassic(true)
	a.scriptCommand("/script")
	press := func(k tcell.Key) bool {
		return a.ui.GetInputCapture()(tcell.NewEventKey(k, 0, 0)) == nil
	}
	walk := func(k tcell.Key, tabs ...string) {
		t.Helper()
		for _, want := range tabs {
			if !press(k) || a.studio.tab != want {
				t.Fatalf("on %s, want %s", a.studio.tab, want)
			}
			if grid := classicScreen(a, 120); !strings.Contains(grid, "["+want+"]") {
				t.Fatal(grid)
			}
		}
	}
	walk(tcell.KeyTab, "Browse", "Editor", "Events", "Settings", "Local")
	walk(tcell.KeyBacktab, "Settings", "Events", "Editor", "Browse", "Local")

	// With a script open the editor has the keyboard and Tab indents.
	a.scriptCommand("/script edit demo")
	drainScriptJobs(a)
	if press(tcell.KeyTab) || a.studio.tab != "Editor" {
		t.Fatal("Tab should reach the editor")
	}
	walk(tcell.KeyBacktab, "Browse")
	walk(tcell.KeyTab, "Editor")
	press(tcell.KeyCtrlSpace)
	walk(tcell.KeyTab, "Events")

	// Nick completion keeps Tab while there is a draft.
	a.input.SetText("ali")
	press(tcell.KeyTab)
	if a.studio.tab != "Events" {
		t.Fatal("Tab switched tabs with a draft in the composer")
	}
}
