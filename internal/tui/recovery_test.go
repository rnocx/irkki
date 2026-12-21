package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func TestClassicRecoveryKeepsSplitAndReviewsDraft(t *testing.T) {
	a, n := workflowFixture(t)
	a.setClassic(true)
	n.ctx, n.cancel = context.WithCancel(a.ctx)
	n.status = "connected"
	n.state.Buffer("#go").Append("cached line")
	n.state.Buffer("#irc")
	main, other := selection{n, "#go"}, selection{n, "#irc"}
	a.applyBufferLayout(main, other, false, false, 50)
	a.input.SetText("first")
	a.lost(n, n.generation, errors.New("timeout"))
	if a.selected != main || a.splitSelection != other || !strings.Contains(classicScreen(a, 120), "cached line") {
		t.Fatal("lost conversations")
	}
	a.input.SetText("offline edit")
	a.input.done(tcell.KeyEnter)
	if a.input.GetText() != "offline edit" || a.pages.HasPage("dialog") {
		t.Fatal("lost draft")
	}
	a.selectBuffer(other)
	a.selectBuffer(main)
	a.ircMessage(n, irc.Message{Command: "001", Params: []string{"me", "welcome"}})
	a.render()
	if !strings.Contains(a.connectionBanner.GetText(false), "possible gaps") {
		t.Fatal("missing gap warning")
	}
	a.input.done(tcell.KeyEnter)
	if !a.pages.HasPage("dialog") {
		t.Fatal("no review")
	}
	grid := classicScreen(a, 120)
	if !strings.Contains(grid, "Send now") || !strings.Contains(grid, "Keep editing") {
		t.Fatal(grid)
	}
	n.generation++
	focus := func(p tview.Primitive) { a.ui.SetFocus(p) }
	for _, key := range []tcell.Key{tcell.KeyTab, tcell.KeyEnter} {
		a.pages.InputHandler()(tcell.NewEventKey(key, 0, 0), focus)
	}
	if a.input.GetText() != "offline edit" || !strings.Contains(a.statusBase, "changed") {
		t.Fatal("stale confirmation", a.statusBase)
	}
	a.send("/netstatus")
	if !strings.Contains(classicScreen(a, 120), "Network status") {
		t.Fatal("no network dialog")
	}
}

func TestClassicRecoveredBatch(t *testing.T) {
	a, n := workflowFixture(t)
	a.setClassic(true)
	b := n.state.Buffer("#go")
	now := time.Now().UTC().Truncate(time.Second)
	b.Add(core.Entry{ID: "first", At: now, Text: "first"})
	a.selectBuffer(selection{n, "#go"})
	n.recovery.Begin(now)
	n.recovery.Track("#go", b)
	n.recovery.Active = false
	n.recovery.Targets["#go"].Waiting = true
	batch := &irc.HistoryBatch{Target: "#go"}
	for i, id := range []string{"older", "first", "second", "second"} {
		m := live("alice", "#go", "hello")
		m.Tags = map[string]string{"msgid": id, "time": now.Add(time.Duration(i-1) * time.Second).Format(time.RFC3339)}
		batch.Messages = append(batch.Messages, m)
	}
	a.historyBatch(n, batch)
	if got := n.recovery.Targets["#go"]; got.Count != 1 || got.First.ID != "second" || got.Waiting {
		t.Fatal(got)
	}
	if !strings.Contains(classicScreen(a, 120), "Recovered history") {
		t.Fatal("no divider")
	}
}
