package tui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

func TestWeeChatBufferLifecycle(t *testing.T) {
	a, n := workflowFixture(t)
	n.ids = map[relay.ID]string{7: "#go"}
	n.remote = map[string]relay.ID{"#go": 7}
	a.selected = selection{n, "#go"}
	buf := n.state.Buffer("#go")
	send := func(event, msg string, visible bool) {
		body, _ := json.Marshal(relay.Line{ID: 0, Prefix: "alice", Message: msg, Displayed: visible})
		a.relayEvent(n, relay.Response{Type: "line", Event: event, BufferID: 7, Body: body})
	}
	send("buffer_line_added", "before", true)
	send("buffer_line_data_changed", "after", true)
	if len(buf.Lines) != 1 || buf.Lines[0] != "alice after" {
		t.Fatal(buf.Lines)
	}
	send("buffer_line_data_changed", "after", false)
	if len(buf.Lines) != 0 || buf.Unread != 0 {
		t.Fatal(buf)
	}
	send("buffer_line_added", "again", true)
	send("buffer_line_removed", "again", true)
	if len(buf.Lines) != 0 {
		t.Fatal(buf.Lines)
	}
	n.typingTracker().Set("#go", "alice", "active", time.Now())
	a.relayEvent(n, relay.Response{Event: "typing_buffer_reset", BufferID: 7})
	if n.typingTracker().Any("#go", time.Now()) {
		t.Fatal("typing not reset")
	}
	a.relayEvent(n, relay.Response{Event: "buffer_closed", BufferID: 7})
	if a.selected.name != "Server" || n.remote["#go"] != 0 || n.ids[7] != "" {
		t.Fatal("closed buffer still selected or bound")
	}
}

func TestWeeChatTerminalPreferences(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "weechat"
	if !a.settingsCommand("/settings weechat") || !a.pages.HasPage("dialog") {
		t.Fatal("missing settings")
	}
	a.dismiss()
	n.relay = &helpSession{sent: make(chan string, 1)}
	n.remote = map[string]relay.ID{"core.weechat": 1}
	n.metadata = map[string]relay.Buffer{"one": {Name: "one", Number: 1}, "two": {Name: "two", Number: 1}}
	b := n.state.Buffer("one")
	b.Append("a")
	n.state.Buffer("two").Append("b")
	if len(n.weeChatTranscript(b).Entries) != 2 || len(b.Entries) != 1 {
		t.Fatal("merged transcript changed original")
	}
	a.weeChatNetworks(n)
	if !a.pages.HasPage("dialog") {
		t.Fatal("missing network list")
	}
	a.dismiss()
}

func TestWeeChatSidebarOrder(t *testing.T) {
	_, n := workflowFixture(t)
	n.profile.Backend = "weechat"
	n.profile.WeeChat.FollowOrder = true
	n.profile.WeeChat.FollowHidden = true
	n.metadata = map[string]relay.Buffer{"one": {Number: 3, Hidden: true}, "two": {Number: 2}}
	n.state.Buffer("one")
	n.state.Buffer("two")
	if n.sidebarBuffers()[1].Name != "two" || !n.skipWeeChatBuffer("one") || n.state.Buffers[1].Name != "one" {
		t.Fatal("view must follow WeeChat without rewriting local order")
	}
}

type hotlistSession struct {
	*helpSession
	fetched chan relay.ID
}

func (s *hotlistSession) Fetch(id relay.ID, count int) (relay.Response, error) {
	s.fetched <- id
	return relay.Response{Type: "lines", BufferID: id, Body: json.RawMessage(`[{"id":11,"prefix":"bob","date":"2026-01-02T10:00:00Z","message":"recovered message","displayed":true}]`)}, nil
}

func TestWeeChatHotlistSelectionLoadsEmptyTranscript(t *testing.T) {
	a, n := workflowFixture(t)
	target := selection{n, "irc.net.#go"}
	n.profile.Backend = "weechat"
	s := &hotlistSession{helpSession: &helpSession{}, fetched: make(chan relay.ID, 1)}
	n.status, n.relay = "connected", s
	n.remote = map[string]relay.ID{target.name: 7}
	n.ids = map[relay.ID]string{7: target.name}
	b := n.state.Buffer(target.name)
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() {
		a.relayEvent(n, relay.Response{Type: "hotlist", Body: json.RawMessage(`[{"buffer_id":7,"count":[0,1,0,0]}]`)})
		a.selectBuffer(target)
	})
	select {
	case id := <-s.fetched:
		if id != 7 {
			t.Fatal(id)
		}
	case <-time.After(time.Second):
		t.Fatal("history not requested")
	}
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		ok := false
		a.ui.QueueUpdateDraw(func() {
			ok = len(b.Entries) == 1 && b.Entries[0].Text == "bob recovered message" && b.Unread == 0 && strings.Contains(a.chat.GetText(true), "recovered message")
		})
		if ok {
			return
		}
		time.Sleep(time.Millisecond * 10)
	}
	t.Fatal("message not rendered")
}

func TestWeeChatRenamePreservesSelectionAndDraft(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "weechat"
	n.ids = map[relay.ID]string{7: "old"}
	n.remote = map[string]relay.ID{"old": 7}
	a.selected = selection{n, "old"}
	a.view(a.selected).Draft = "text"
	b := n.state.Buffer("old")
	a.relayBuffer(n, relay.Buffer{ID: 7, Name: "new", LastRead: -1})
	if n.state.Buffer("new") != b || a.selected.name != "new" || a.view(a.selected).Draft != "text" || n.remote["old"] != 0 || n.remote["new"] != 7 {
		t.Fatal(a.selected, n.remote)
	}
}
