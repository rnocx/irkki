package tui

import (
	"encoding/json"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rivo/tview"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

func TestLiveMessageUpdatesUnreadAndMentionBadges(t *testing.T) {
	a, n := workflowFixture(t)
	a.selected = selection{n, "Server"}
	n.state.Buffer("#go")
	a.ircMessage(n, irc.Message{Prefix: "bob!u@h", Command: "PRIVMSG", Params: []string{"#go", "hello there"}})
	a.ircMessage(n, irc.Message{Prefix: "bob!u@h", Command: "PRIVMSG", Params: []string{"#go", "me: ping"}})
	b := n.state.Buffer("#go")
	if b.Unread != 2 || b.Highlights != 1 {
		t.Fatal("counts", b.Unread, b.Highlights)
	}
	a.render()
	root := a.tree.GetRoot()
	var labels []string
	root.Walk(func(node, parent *tview.TreeNode) bool { labels = append(labels, node.GetText()); return true })
	all := strings.Join(labels, "|")
	if !strings.Contains(all, "#go (2) !") || !strings.Contains(all, "Mentions (1) !") {
		t.Fatal(all)
	}
}

func TestRelayLiveLineAndHotlistCounts(t *testing.T) {
	a, n := workflowFixture(t)
	n.ids = map[relay.ID]string{3: "#go"}
	n.remote = map[string]relay.ID{}
	a.selected = selection{n, "Server"}
	b := n.state.Buffer("#go")
	// A live line from someone else, flagged as a highlight by the backend.
	body, _ := json.Marshal(relay.Line{ID: 10, Date: time.Now().Format(time.RFC3339Nano), Prefix: "bob", Message: "me: hi", Displayed: true, Highlight: true, Tags: []string{"nick_bob"}})
	a.relayEvent(n, relay.Response{Type: "line", BufferID: 3, Body: body})
	if b.Unread != 1 || b.Highlights != 1 {
		t.Fatal("live relay line not counted", b.Unread, b.Highlights)
	}
	// The backend hotlist reports three unread lines plus two mentions (WeeChat counts mentions separately).
	hot, _ := json.Marshal([]map[string]any{{"buffer_id": 3, "count": []int{0, 0, 3, 2}}})
	a.relayEvent(n, relay.Response{Type: "hotlist", Body: hot})
	if b.Unread != 5 || b.Highlights != 2 {
		t.Fatal("hotlist counts dropped", b.Unread, b.Highlights)
	}
	// Another live line must add to, not replace, the hotlist totals.
	body, _ = json.Marshal(relay.Line{ID: 11, Date: time.Now().Add(time.Second).Format(time.RFC3339Nano), Prefix: "bob", Message: "again", Displayed: true, Tags: []string{"nick_bob"}})
	a.relayEvent(n, relay.Response{Type: "line", BufferID: 3, Body: body})
	if b.Unread != 6 || b.Highlights != 2 {
		t.Fatal("live line replaced hotlist totals", b.Unread, b.Highlights)
	}
}

func TestInjectedMentionShowsOnCollapsedGroupAndNetwork(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "injected-api"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	for i, target := range []string{"@status", "#dev"} {
		kind := "channel"
		if i == 0 {
			kind = "server"
		}
		a.relayBuffer(n, relay.Buffer{ID: relay.ID(i + 1), Name: "injected.s1." + target, Local: map[string]string{"server": "Libera", "server_id": "s1", "channel": target, "type": kind}})
	}
	a.selected = selection{n, "Server"}
	body, _ := json.Marshal(relay.Line{ID: 10, Date: time.Now().Format(time.RFC3339Nano), Prefix: "bob", Message: "hey me", Displayed: true, Highlight: true, Tags: []string{"nick_bob"}})
	a.relayEvent(n, relay.Response{Type: "line", BufferID: 2, Body: body})
	a.render()
	var labels []string
	a.tree.GetRoot().Walk(func(node, _ *tview.TreeNode) bool { labels = append(labels, node.GetText()); return true })
	all := strings.Join(labels, "|")
	if !strings.Contains(all, "Libera (1) !") || !strings.Contains(all, "· ") || !strings.Contains(all, " (1) !") {
		t.Fatal(all)
	}
	if !strings.Contains(labels[1], "(1) !") {
		t.Fatal("network row lacks badge", labels)
	}
}

func TestLiveLineIsUnreadEvenIfReadMarkerRunsAhead(t *testing.T) {
	a, n := workflowFixture(t)
	n.ids = map[relay.ID]string{3: "#go"}
	b := n.state.Buffer("#go")
	b.MarkRead(time.Now().Add(10 * time.Minute)) // marker set from a clock that runs ahead
	body, _ := json.Marshal(relay.Line{ID: 10, Date: time.Now().Format(time.RFC3339Nano), Prefix: "bob", Message: "me: hi", Displayed: true, Highlight: true, Tags: []string{"nick_bob"}})
	a.relayEvent(n, relay.Response{Type: "line", BufferID: 3, Body: body})
	if b.Unread != 1 || b.Highlights != 1 {
		t.Fatal("skewed read marker hid a live mention", b.Unread, b.Highlights)
	}
}

func TestDebugTraceRecordsUnreadDecisionsWithoutText(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	a, n := workflowFixture(t)
	a.send("/debug on")
	defer core.DebugDisable()
	n.ids = map[relay.ID]string{3: "#weechatRS"}
	body, _ := json.Marshal(relay.Line{ID: 10, Date: time.Now().Format(time.RFC3339Nano), Prefix: "bob", Message: "SECRET-TEXT me: hi", Displayed: true, Highlight: true, Tags: []string{"nick_bob"}})
	a.relayEvent(n, relay.Response{Type: "line", BufferID: 3, Body: body})
	a.send("/debug state")
	path, _ := core.DebugPath()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	log := string(data)
	if strings.Contains(log, "SECRET-TEXT") {
		t.Fatal("message text leaked into the trace")
	}
	for _, want := range []string{"relay line/", "add #weechatRS", "unread:true->true", "#weechatRS | unread=1 hl=1", "badgeShown=true"} {
		if !strings.Contains(log, want) {
			t.Fatalf("trace lacks %q:\n%s", want, log)
		}
	}
}

func TestRelayEntryUnderstandsColoredPrefixes(t *testing.T) {
	colored := relay.Line{ID: 1, Date: "2026-11-11T11:00:00Z", Prefix: "\x1b[95m\x1b[39m@me", Message: "hello", Displayed: true, Tags: []string{"irc_privmsg", "nick_me"}}
	if e := relayEntry(colored, true, "me"); e.Unread {
		t.Fatal("own line with a colored, mode-prefixed nick counted as unread")
	}
	action := relay.Line{ID: 2, Date: "2026-11-11T11:00:01Z", Prefix: "\x1b[35m *", Message: "bob waves", Displayed: true, Tags: []string{"irc_action", "nick_bob"}}
	if e := relayEntry(action, true, "me"); strings.Contains(e.Text, "<bob>") {
		t.Fatalf("action rendered as a chat line: %q", e.Text)
	}
}

func TestRelayEntryFlagsMentionsWithoutRelayHelp(t *testing.T) {
	line := relay.Line{ID: 1, Prefix: "\x1b[95mbob", Message: "hey alice, ping", Tags: []string{"irc_privmsg", "nick_bob"}}
	if !relayEntry(line, true, "alice").Highlight {
		t.Fatal("a line naming our nick must be a highlight")
	}
	line.Tags = []string{"irc_privmsg", "nick_bob", "notify_highlight"}
	line.Message = "no name here"
	if !relayEntry(line, true, "alice").Highlight {
		t.Fatal("notify_highlight must be a highlight")
	}
	line.Prefix, line.Tags = "alice", []string{"irc_privmsg", "self_msg", "notify_highlight"}
	if relayEntry(line, true, "alice").Highlight {
		t.Fatal("our own line is never a highlight")
	}
}
