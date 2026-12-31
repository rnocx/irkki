package tui

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"strings"
	"testing"
	"time"
)

func workflowFixture(t *testing.T) (*app, *network) {
	t.Helper()
	a := newApp()
	a.visual.ThemeBackground = false
	// console_test.go covers the Irkki window. Elsewhere it would only shift
	// the buffer numbers these tests are written against.
	a.visual.HideIrkki = true
	a.setClassic(false)
	t.Cleanup(a.cancel)
	n := &network{profile: core.Profile{ID: "n", Name: "Network"}, state: core.NewState("me"), closed: map[string]bool{}}
	a.networks = []*network{n}
	a.selected = selection{n, "Server"}
	return a, n
}
func TestDraftHistoryCompletionAndUnreadNavigation(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#a")
	n.state.Buffer("#b")
	a.selectBuffer(selection{n, "#a"})
	a.input.SetText("draft a")
	a.selectBuffer(selection{n, "#b"})
	a.input.SetText("draft b")
	a.selectBuffer(selection{n, "#a"})
	if a.input.GetText() != "draft a" {
		t.Fatal("draft lost")
	}
	a.recordInput("first")
	a.recordInput("second")
	a.input.SetText("scratch")
	a.recall(true)
	if a.input.GetText() != "second" {
		t.Fatal("history up")
	}
	a.recall(false)
	if a.input.GetText() != "scratch" {
		t.Fatal("scratch lost")
	}
	joined, _ := irc.Parse(":me JOIN #a")
	n.state.Roster.Apply(joined, "me")
	m, _ := irc.Parse(":s 353 me = #a :@alice me")
	n.state.Roster.Apply(m, "me")
	a.input.SetText("ali")
	a.complete()
	if a.input.GetText() != "alice: " {
		t.Fatal("nick completion", a.input.GetText())
	}
	m, _ = irc.Parse(":alice PRIVMSG #b :me: ping")
	n.state.Apply(m)
	if n.state.Buffer("#b").Highlights != 1 {
		t.Fatal("mention not counted")
	}
	a.nextUnread(true)
	if a.selected.name != "#b" || n.state.Buffer("#b").Unread != 0 {
		t.Fatal("mention navigation/read")
	}
}
func TestScrollHoldHistoryAndClosedBuffer(t *testing.T) {
	a, n := workflowFixture(t)
	a.selectBuffer(selection{n, "#a"})
	v := a.view(a.selected)
	v.Hold = true
	v.Row = 4
	a.rendered = selection{}
	for i := 0; i < 30; i++ {
		n.state.Buffer("#a").Append("a line")
	}
	a.render()
	if n.state.Buffer("#a").Unread != 30 {
		t.Fatal("scrolled buffer marked read")
	}
	if !strings.Contains(a.chat.GetText(false), "unread") {
		t.Fatal("missing divider")
	}
	m, _ := irc.Parse("@time=2020-01-01T00:00:00Z;msgid=old :alice PRIVMSG #a :old history")
	a.historyBatch(n, &irc.HistoryBatch{Target: "#a", Messages: []irc.Message{m, m}})
	if len(n.state.Buffer("#a").Entries) != 31 || n.state.Buffer("#a").Unread != 30 {
		t.Fatal("history duplicated or became unread")
	}
	a.closeBuffer()
	if a.selected.name != "Server" {
		t.Fatal("close did not select fallback")
	}
	a.historyBatch(n, &irc.HistoryBatch{Target: "#a", Messages: []irc.Message{m}})
	for _, b := range n.state.Buffers {
		if b.Name == "#a" {
			t.Fatal("late history reopened closed buffer")
		}
	}
}
func TestOrderingAndRelayReadSnapshots(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#a")
	n.state.Buffer("#b")
	a.selectBuffer(selection{n, "#b"})
	a.workflowCommand("/move 1")
	if n.state.Buffers[0].Name != "#b" || n.profile.BufferOrder[0] != "#b" {
		t.Fatal("move failed")
	}
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	line := relay.Line{ID: 1, Date: "2026-11-10T10:00:00Z", Prefix: "alice", Message: "old", Displayed: true}
	a.relayBuffer(n, relay.Buffer{ID: 3, Name: "remote", Lines: []relay.Line{line}})
	a.relayBuffer(n, relay.Buffer{ID: 3, Name: "remote", Lines: []relay.Line{line}})
	if len(n.state.Buffer("remote").Entries) != 1 {
		t.Fatal("relay replay duplicated")
	}
	data, _ := json.Marshal([]map[string]any{{"buffer_id": 3, "count": []int{0, 0, 2, 1}}})
	a.relayEvent(n, relay.Response{Type: "hotlist", Body: data})
	if n.state.Buffer("remote").Highlights != 1 {
		t.Fatal("relay hotlist missing")
	}
	a.relayBuffer(n, relay.Buffer{ID: 3, Name: "remote", LastRead: 1})
	if n.state.Buffer("remote").Unread != 0 {
		t.Fatal("remote read marker ignored")
	}
}
func TestAuthDoesNotRetryAndDisconnectCancelsRetry(t *testing.T) {
	a, n := workflowFixture(t)
	n.ctx, n.cancel = context.WithCancel(a.ctx)
	n.profile.Reconnect = true
	n.generation = 5
	a.lost(n, 5, &irc.AuthError{Reason: "bad password"})
	if n.retry.Attempts != 0 {
		t.Fatal("auth retried")
	}
	a.lost(n, 5, errors.New("stale failure"))
	if n.retry.Attempts != 0 {
		t.Fatal("stale session scheduled a retry")
	}
	// Simulate a failure from a new active session.
	a.lost(n, n.generation, errors.New("lost"))
	if n.retry.Attempts != 1 {
		t.Fatal("retry not scheduled")
	}
	a.send("/disconnect")
	generation := n.generation
	time.Sleep(1100 * time.Millisecond)
	if n.generation != generation {
		t.Fatal("manual disconnect retried")
	}
}

func TestReadMarkersOnlyForChatSessions(t *testing.T) {
	a, n := workflowFixture(t)
	for _, bouncer := range []string{"", "soju", "znc"} {
		n.profile.Bouncer = bouncer
		n.profile.NetworkID = ""
		if canSyncIRCRead(n, "Server") {
			t.Fatal("server marker allowed", bouncer)
		}
		if canSyncIRCRead(n, "#go") != (bouncer == "") {
			t.Fatal("wrong control-session policy", bouncer)
		}
		if bouncer != "" {
			n.profile.NetworkID = "1"
			for _, target := range []string{"#go", "alice"} {
				if !canSyncIRCRead(n, target) {
					t.Fatal("bound chat marker blocked", target)
				}
			}
		}
	}
	server := n.state.Buffer("Server")
	server.Append("server activity")
	a.markRead(n, server)
	if server.Unread != 0 {
		t.Fatal("server activity was not marked read locally")
	}
}
