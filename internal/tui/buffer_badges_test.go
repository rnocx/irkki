package tui

import (
	"encoding/json"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"testing"
	"time"
)

func TestUnreadBadgesOnlyOnConversations(t *testing.T) {
	a, n := workflowFixture(t)
	n.rememberMetadata(relay.Buffer{Name: "irc.network", Local: map[string]string{"type": "server"}})
	for _, name := range []string{"Server", "irc.network", "#channel", "friend"} {
		b := n.state.Buffer(name)
		b.Unread, b.Highlights = 12, 2
		got := a.bufferNode(n, b).GetText()
		want := name
		if name == "#channel" || name == "friend" {
			want += " (12) !"
		}
		if got != want {
			t.Fatalf("%s: got %q, want %q", name, got, want)
		}
		if b.Unread != 12 {
			t.Fatal("display changed read state")
		}
	}
}

func TestLateHotlistCannotRestoreLocallyReadBadge(t *testing.T) {
	a, n := workflowFixture(t)
	b := n.state.Buffer("#channel")
	at := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	b.Add(core.Entry{ID: "old", Text: "already read", At: at, Unread: true})
	n.ids = map[relay.ID]string{3: b.Name}
	a.markRead(n, b)
	data := json.RawMessage(`[{"buffer_id":3,"count":[0,0,1,0]}]`)
	a.relayEvent(n, relay.Response{Type: "hotlist", Body: data})
	if b.Unread != 0 {
		t.Fatal("read badge restored", b.Unread)
	}
	b.Add(core.Entry{ID: "new", Text: "actually new", At: at.Add(time.Second), Unread: true})
	a.relayEvent(n, relay.Response{Type: "hotlist", Body: data})
	if b.Unread != 1 {
		t.Fatal("new message not counted", b.Unread)
	}
}

func TestWeeChatNotificationLabels(t *testing.T) {
	for _, tc := range []struct{ name, backend, level, suffix string }{
		{"muted", "weechat", "none", " · WC muted"},
		{"highlights", "weechat", "highlight", " · WC @"},
		{"messages", "weechat", "message", " · WC messages"},
		{"all", "weechat", "all", ""},
		{"unknown", "weechat", "", ""},
		{"other backend", "injected", "none", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, n := workflowFixture(t)
			n.profile.Backend = tc.backend
			b := n.state.Buffer("#channel")
			b.Unread, b.Highlights = 3, 1
			n.rememberMetadata(relay.Buffer{Name: b.Name, Notify: tc.level, Local: map[string]string{"type": "channel"}})
			if got, want := a.bufferNode(n, b).GetText(), b.Name+tc.suffix+" (3) !"; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}
