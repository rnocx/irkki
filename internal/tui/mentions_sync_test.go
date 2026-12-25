package tui

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

type weechatReads struct {
	completionSession
	reads chan relay.ID
}

func (s *weechatReads) Read(id relay.ID) error { s.reads <- id; return nil }

// WeeChat can only clear a whole buffer, so viewing Mentions must neither send
// a read that clears unseen lines nor let the hotlist restore the mention.
func TestMentionsPartialReadOnWeeChat(t *testing.T) {
	a, n := workflowFixture(t)
	session := &weechatReads{reads: make(chan relay.ID, 4)}
	n.profile.Backend, n.status, n.relay = "weechat", "connected", session
	n.state.Nick = "irkki"
	n.ids, n.remote, n.groups = map[relay.ID]string{}, map[string]relay.ID{}, map[string]relay.Group{}
	line := func(id int, text string) relay.Line {
		return relay.Line{ID: relay.ID(id), Date: time.Date(2024, 5, 1, 10, id, 0, 0, time.UTC).Format(time.RFC3339), Prefix: "bob", Message: text, Displayed: true, Tags: []string{"irc_privmsg"}}
	}
	a.relayBuffer(n, relay.Buffer{ID: 3, Name: "#go", LastRead: 1, Lines: []relay.Line{line(1, "old"), line(2, "irkki: hi"), line(3, "chatter")}})
	a.selectBuffer(a.mentionsSelection())
	a.render()
	select {
	case <-session.reads:
		t.Error("a partial read cleared the whole WeeChat buffer")
	case <-time.After(200 * time.Millisecond):
	}
	data, _ := json.Marshal([]map[string]any{{"buffer_id": 3, "count": []int{0, 1, 0, 1}}})
	a.relayEvent(n, relay.Response{Type: "hotlist", Body: data})
	b := n.state.Buffer("#go")
	if b.Highlights != 0 || b.Unread != 1 {
		t.Errorf("after the next hotlist: unread %d highlights %d", b.Unread, b.Highlights)
	}
}
