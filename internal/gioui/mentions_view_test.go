//go:build cgo && !ci

package gioui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/core"
)

// frameOnce runs one pass over the window; the caller holds the manager.
func frameOnce(a *App) {
	a.frame(layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1000, 700)), Source: new(input.Router).Source(), Now: time.Now()})
}

func mention(a *App, buffer, text string, after time.Duration) *core.Buffer {
	b := a.netOf(a.mgr.Network("demo-libera")).State.Buffer(buffer)
	b.Add(core.Entry{Text: "<bob> " + text, At: time.Now().Add(after), Unread: true, Highlight: true})
	return b
}

func TestViewingMentionsClearsTheBadge(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	b := mention(a, "#golang", "me: one", time.Hour)
	b.Add(core.Entry{Text: "<bob> chatter", At: time.Now().Add(2 * time.Hour), Unread: true})
	if a.totalMentions() == 0 {
		t.Fatal("no mention to read")
	}
	a.selectBuffer(nil, "")
	frameOnce(a)
	if got := a.totalMentions(); got != 0 {
		t.Errorf("badge after viewing Mentions: %d", got)
	}
	if b.Unread != 1 {
		t.Errorf("the line after the mention should stay unread: %d", b.Unread)
	}
	if len(a.mentions) == 0 {
		t.Error("the list lost the lines that were read")
	}
}

func TestMentionArrivingWhileViewingIsListedAndRead(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(nil, "")
	frameOnce(a)
	before := len(a.mentions)
	mention(a, "#golang", "me: late", time.Hour)
	frameOnce(a)
	if len(a.mentions) != before+1 {
		t.Errorf("the new mention is not listed: %d, had %d", len(a.mentions), before)
	}
	if got := a.totalMentions(); got != 0 {
		t.Errorf("badge while looking at Mentions: %d", got)
	}
	if !a.mentionList.ScrollToEnd {
		t.Error("the newest mention can be below the fold")
	}
}

func TestMentionsStayUnreadWhileUnseen(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mgr.SetFocused(false)
	mention(a, "#golang", "me: one", time.Hour)
	want := a.totalMentions()
	a.selectBuffer(nil, "")
	frameOnce(a)
	if got := a.totalMentions(); got != want {
		t.Errorf("unfocused window read mentions: %d, want %d", got, want)
	}
	a.mgr.SetFocused(true)
	frameOnce(a)
	if got := a.totalMentions(); got != 0 {
		t.Errorf("focus did not read them: %d", got)
	}
	// The other list views share the network-less selection; they read nothing.
	mention(a, "#golang", "me: two", 2*time.Hour)
	for _, pane := range []string{catchupView, savedView} {
		a.selectBuffer(nil, pane)
		frameOnce(a)
		if got := a.totalMentions(); got != 1 {
			t.Errorf("%s changed the mention count: %d", pane, got)
		}
	}
}
