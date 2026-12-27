package injected

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
)

func statusClient() *Client {
	return &Client{
		ctx: context.Background(), events: make(chan relay.Event, 64), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{},
		servers: map[string]json.RawMessage{"net": json.RawMessage(`{"name":"Libera.Chat"}`)},
		nicks:   map[string]string{"net": "alice"}, lastseen: map[string]int64{},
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

func TestServerArtPreservesMOTDRows(t *testing.T) {
	c := statusClient()
	b := c.open("net", "@status")
	rows := []string{"   /\\   ", "\x0304,01   ", "", "", "  ███  ", "  ███  "}
	for _, row := range rows {
		c.handle("irc:event:raw", mustJSON(map[string]any{"serverId": "net", "timestamp": 1234, "command": "372", "params": []string{"alice", "trimmed"}, "line": ":irc.example 372 alice :- " + row + "\r\n"}))
	}
	got := statusLines(c)
	if len(got) != len(rows) || len(b.wire.Lines) != len(rows) {
		t.Fatalf("missing rows: %q", got)
	}
	for i, want := range rows {
		if got[i] != want || b.wire.Lines[i].Message != want {
			t.Fatalf("row %d: %q want %q", i, got[i], want)
		}
	}
	var v map[string]json.RawMessage
	json.Unmarshal([]byte(`{"id":123,"type":"motd","text":"-   banner  ","timestamp":5678}`), &v)
	line, _ := c.line(b, v, true)
	if line.Message != "  banner  " || !slices.Contains(line.Tags, "irc_372") {
		t.Fatal(line)
	}
}

func TestServerArtHistoryReplay(t *testing.T) {
	for _, live := range []bool{false, true} {
		for _, ids := range []bool{false, true} {
			rows := []string{"   /\\   ", "", "", "  ███  ", "  ███  ", "   \\/   "}
			var messages []map[string]any
			for i, row := range rows {
				data := map[string]any{"type": "motd", "timestamp": 1234, "nick": "server", "text": "- " + row}
				if ids {
					data["id"] = i + 1
				}
				messages = append(messages, data)
			}
			c := mockAccountClient(func(*http.Request) string {
				return string(mustJSON(map[string]any{"messages": messages}))
			})
			b := c.open("net", "@status")
			if live {
				for _, row := range rows {
					c.handle("irc:event:raw", mustJSON(map[string]any{"serverId": "net", "timestamp": 1234, "command": "372", "line": ":irc.example 372 alice :- " + row}))
				}
			}
			if _, err := c.apiHistoryPage(b.wire.ID, 100, false); err != nil {
				t.Fatal(err)
			}
			if err := c.backfill(b.wire.ID, 0, false); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, l := range b.wire.Lines {
				if !slices.Contains(l.Tags, "irc_372") {
					t.Fatal("lost MOTD tag")
				}
				got = append(got, l.Message)
			}
			if !slices.Equal(got, rows) {
				t.Errorf("live=%v ids=%v: got %q want %q", live, ids, got, rows)
			}
		}
	}
}

func TestServerArtBundledHistory(t *testing.T) {
	rows := []string{"2026-12-27 06:33", "  \x0304,01██  ", "  \x0304,01██  ", "", "", "  ▀▄   ", "    https://www.umbrellanet.org   "}
	for _, sep := range []string{"\n", "\r\n"} {
		for _, withID := range []bool{false, true} {
			msg := map[string]any{"type": "motd", "timestamp": 1234, "nick": "server", "text": strings.Join(rows, sep+"- ")}
			if withID {
				msg["id"] = 42
			}
			c := mockAccountClient(func(*http.Request) string { return string(mustJSON(map[string]any{"messages": []any{msg}})) })
			b := c.open("net", "@status")
			if _, err := c.apiHistoryPage(b.wire.ID, 100, false); err != nil {
				t.Fatal(err)
			}
			if err := c.backfill(b.wire.ID, 0, false); err != nil {
				t.Fatal(err)
			}
			response, err := c.apiHistoryPage(b.wire.ID, 100, false)
			if err != nil {
				t.Fatal(err)
			}
			var snapshot relay.Buffer
			if err := json.Unmarshal(response.Body, &snapshot); err != nil {
				t.Fatal(err)
			}
			if len(snapshot.Lines) != len(rows) {
				t.Fatalf("separator %q, id=%v: got %d lines, want %d", sep, withID, len(snapshot.Lines), len(rows))
			}
			ids := map[relay.ID]bool{}
			for i, l := range snapshot.Lines {
				if ids[l.ID] || !slices.Contains(l.Tags, "irc_372") || l.Message != rows[i] || l.ID != b.wire.Lines[i].ID {
					t.Fatalf("row %d: %+v", i, l)
				}
				ids[l.ID] = true
			}
		}
	}
}
