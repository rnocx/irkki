package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func TestSearchCommandFindsLoggedLines(t *testing.T) {
	a, n, _ := jumpFixture(t)
	n.attachHistory()
	a.ircMessage(n, tagmsg(t, "@msgid=1;time=2026-11-20T10:00:00.000Z :alice!a@h PRIVMSG #a :the deploy finished"))
	a.ircMessage(n, tagmsg(t, "@msgid=2;time=2026-11-20T10:01:00.000Z :bob!b@h PRIVMSG #a :lunch anyone"))
	a.send("/search deploy")
	if !isWindow(a.selected) || a.selected.name != searchWindow {
		t.Fatalf("selected %v", a.selected)
	}
	b := a.openWindow(searchWindow)
	text := strings.Join(b.Lines, "\n")
	if !strings.Contains(text, "<alice> the deploy finished") || strings.Contains(text, "lunch") {
		t.Fatalf("results:\n%s", text)
	}
	a.send("/search from:bob")
	if text := strings.Join(a.openWindow(searchWindow).Lines, "\n"); !strings.Contains(text, "lunch anyone") || strings.Contains(text, "deploy") {
		t.Fatalf("author filter:\n%s", text)
	}
	a.send("/search")
	if !strings.Contains(a.status.GetText(true), "Usage") {
		t.Fatalf("status %q", a.status.GetText(true))
	}
	_ = core.SearchLimit
}
