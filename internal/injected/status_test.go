package injected

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
)

func statusClient() *Client {
	return &Client{
		ctx: context.Background(), events: make(chan relay.Event, 64), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{},
		servers: map[string]json.RawMessage{"net": json.RawMessage(`{"name":"Libera.Chat"}`)},
		nicks:   map[string]string{"net": "alice"}, lastseen: map[string]int64{}, apiOnly: true,
	}
}

func statusLines(c *Client) []string {
	var out []string
	for len(c.events) > 0 {
		e := <-c.events
		if e.Response.Type != "line" {
			continue
		}
		var l relay.Line
		if json.Unmarshal(e.Response.Body, &l) == nil && c.buffers[e.Response.BufferID] != nil && c.buffers[e.Response.BufferID].target == "@status" {
			out = append(out, l.Message)
		}
	}
	return out
}

func TestAPIShowsWelcomeAndMotdInTheStatusBuffer(t *testing.T) {
	c := statusClient()
	for _, raw := range []string{
		`{"serverId":"net","command":"001","params":["alice","Welcome to Libera.Chat alice"],"line":"x"}`,
		`{"serverId":"net","command":"375","params":["alice","- calcium.libera.chat Message of the Day -"],"line":"x"}`,
		`{"serverId":"net","command":"372","params":["alice","- Be excellent to each other"],"line":"x"}`,
		`{"serverId":"net","command":"433","params":["alice","bob","Nickname is already in use"],"line":"x"}`,
		`{"serverId":"net","command":"353","params":["alice","=","#go","alice bob"],"line":"x"}`,
		`{"serverId":"net","command":"PRIVMSG","params":["#go","hi"],"line":"x"}`,
	} {
		c.handle("irc:event:raw", json.RawMessage(raw))
	}
	got := statusLines(c)
	want := []string{"Welcome to Libera.Chat alice", "calcium.libera.chat Message of the Day -", "Be excellent to each other", "433 bob Nickname is already in use"}
	if len(got) != len(want) {
		t.Fatalf("status lines = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestAPIServerNoticeGoesToStatusNotAServerNamedConversation(t *testing.T) {
	c := statusClient()
	c.handle("irc:event:notice", json.RawMessage(`{"serverId":"net","nick":"calcium.libera.chat","target":"alice","text":"*** Looking up your hostname"}`))
	for _, b := range c.buffers {
		if b.target != "@status" {
			t.Errorf("opened a conversation named %q", b.target)
		}
	}
	if got := statusLines(c); len(got) != 1 {
		t.Errorf("status lines = %q", got)
	}
	// Notices from people still open their own chat.
	c.handle("irc:event:notice", json.RawMessage(`{"serverId":"net","nick":"NickServ","ident":"NickServ","hostname":"services.libera.chat","target":"alice","text":"hello"}`))
	if _, ok := c.keys["net\x00"+fold("NickServ")]; !ok {
		t.Error("a notice from a user lost its conversation")
	}
}

func TestSessionModeIgnoresRawNumerics(t *testing.T) {
	c := statusClient()
	c.apiOnly = false
	c.handle("irc:event:raw", json.RawMessage(`{"serverId":"net","command":"001","params":["alice","Welcome"],"line":"x"}`))
	if got := statusLines(c); len(got) != 0 {
		t.Errorf("session mode must keep its own behaviour: %q", got)
	}
}

func TestAPIOnlyClientFailsSocketCallsInsteadOfCrashing(t *testing.T) {
	c := &Client{apiOnly: true, pending: map[uint64]chan json.RawMessage{}}
	if _, err := c.call("irc:send-raw", map[string]any{"serverId": "s", "raw": "NAMES #go"}, false); err == nil {
		t.Fatal("a call with no websocket should return an error")
	}
}
