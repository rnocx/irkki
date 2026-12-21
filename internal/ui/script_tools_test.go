package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/irc"
)

func TestDesktopScriptEditorAndActions(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"demo.lua": "-- original"})
	sc := &s.scripting
	sc.mgr.Trace = s.traceScript
	sc.keys = map[string]string{"events": "F8", "demo /example": "F7"}
	v.installShortcuts()
	v.input.setTextAtEnd("chat draft")
	v.send("/script")
	d := sc.dialog
	d.list.Select(0)
	test.Tap(d.edit)
	runIn(t, s)
	if d.tab != "Editor" || d.editor.Text != "-- original" {
		t.Fatal(d.tab, d.editor.Text)
	}
	d.editor.SetText("function (")
	s.applyDraft()
	runIn(t, s)
	if sc.source.Text != "-- original" || !strings.Contains(sc.events[0].title, "! apply") {
		t.Fatal("broken edit was saved")
	}
	s.closePane()
	s.scriptCommand("/script edit demo")
	d = sc.dialog
	if d.editor.Text != "function (" {
		t.Fatal("editor lost draft")
	}
	d.editor.SetText(`irkki.command("/example",{},function() irkki.status("Ran") end)
 local w=irkki.window("Links")
 w:button("Run","/example")
 irkki.status("Ready")`)
	s.applyDraft()
	runIn(t, s)
	if v.scriptButton.Text != "Ready" || !v.scriptButton.Visible() {
		t.Fatal("status missing", d.status.Text)
	}
	test.Tap(v.scriptButton)
	if d.tab != "Events" {
		t.Fatal("status did not open events")
	}
	s.openPane(windowPrefix + "demo/Links")
	if !v.windowAction.Visible() || v.windowAction.Text != "Run" {
		t.Fatal("window action missing")
	}
	test.Tap(v.windowAction)
	runIn(t, s)
	if v.scriptButton.Text != "Ran" {
		t.Fatal("window command did not run")
	}
	s.closePane()
	v.input.TypedKey(&fyne.KeyEvent{Name: fyne.KeyF7})
	runIn(t, s)
	v.input.TypedKey(&fyne.KeyEvent{Name: fyne.KeyF8})
	if sc.dialog == nil || sc.dialog.tab != "Events" || !strings.Contains(sc.dialog.detail.Text, "Completed") {
		t.Fatal("event shortcut")
	}
	test.Tap(sc.dialog.tabs["Settings"])
	if sc.dialog.tab != "Settings" {
		t.Fatal("settings unavailable")
	}
	s.closePane()
	if v.input.Text != "chat draft" {
		t.Fatal("command or editor lost chat draft")
	}
}

func TestDesktopScriptCancelPermissionChange(t *testing.T) {
	s, _, _, _ := scriptFixture(t, map[string]string{"demo.lua": "-- original"})
	s.scriptCommand("/script edit demo")
	runIn(t, s)
	sc := &s.scripting
	sc.dialog.editor.SetText(`--[[irkki
permissions = ["log"]
]]
`)
	s.applyDraft()
	runIn(t, s)
	cancel, ok := s.w.Canvas().Focused().(*widget.Button)
	if !ok || cancel.Text != "Cancel" {
		t.Fatal("permission change should focus Cancel")
	}
	test.Tap(cancel)
	src, err := sc.mgr.LocalSource("demo")
	if err != nil || src.Text != "-- original" || sc.draft == src.Text {
		t.Fatal("cancel should preserve the original file and edited draft", err)
	}
}

func TestDesktopOfflineDraftReview(t *testing.T) {
	_, v, _, chat := scriptFixture(t, nil)
	v.connectionLost(errors.New("temporary outage"))
	v.input.SetText("offline draft")
	v.send(v.input.Text)
	if v.input.Text != "offline draft" || v.draftReview.Visible() {
		t.Fatal("draft not kept offline")
	}
	v.client = chat
	v.event(irc.Event{Message: irc.Message{Command: "001", Params: []string{"me", "welcome"}}})
	if v.sendButton.Text == "Keep draft" || v.recoveryAction.Visible() {
		t.Fatal("offline controls remained after registration")
	}
	if !v.draftReview.Visible() || !strings.Contains(v.draftDestination.Text, "#go") {
		t.Fatal("draft review missing")
	}
	v.send(v.input.Text)
	if len(chat.writes()) != 0 || v.input.Text != "offline draft" {
		t.Fatal("sent before confirmation")
	}
	v.ensureBuffer("iris", true)
	v.sendReviewed()
	if v.draftReview.Visible() || len(chat.writes()) != 0 {
		t.Fatal("review crossed buffers")
	}
	v.selectBuffer("#go")
	v.roster.Apply(irc.Message{Prefix: "me!u@h", Command: "JOIN", Params: []string{"#go"}}, "me")
	v.sendReviewed()
	for deadline := time.Now().Add(time.Second); len(chat.writes()) == 0 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if got := chat.writes(); len(got) != 1 || got[0] != "#go offline draft" {
		t.Fatal(got)
	}
}

func TestDesktopRecoveryCountsOnlyNewHistory(t *testing.T) {
	v := featureView(t)
	v.selectBuffer("#go")
	serverLine(t, v, "@time=2026-11-09T10:00:00Z;msgid=known :mira PRIVMSG #go :known")
	v.beginRecovery()
	v.recovery.Active = false
	rec := v.recovery.Targets["#go"]
	rec.Waiting = true
	v.receiveHistory(&irc.HistoryBatch{Target: "#go", Messages: []irc.Message{
		historyMessage(t, "@time=2026-11-09T09:00:00Z;msgid=old :mira PRIVMSG #go :old"),
		historyMessage(t, "@time=2026-11-09T10:00:00Z;msgid=known :mira PRIVMSG #go :known"),
		historyMessage(t, "@time=2026-11-09T10:01:00Z;msgid=new :mira PRIVMSG #go :new"),
	}})
	if rec.Count != 1 || rec.Waiting || v.recoveredID("#go") == 0 {
		t.Fatal(rec)
	}
	v.reviewHistory("#go")
	v.send("/netstatus")
	if v.w.Canvas().Overlays().Top() == nil {
		t.Fatal("missing network status")
	}
}
