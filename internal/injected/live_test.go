package injected

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

func TestLiveMessageRouting(t *testing.T) {
	for _, test := range []struct{ name, event, payload, server, target string }{
		{"channel message", "irc:event:message", `{"serverId":"net","channel":"#go","nick":"bob","message":"live","timestamp":1700000000000}`, "net", "#go"},
		{"channel field takes precedence", "irc:event:message", `{"serverId":"net","channel":"#go","target":"#wrong","nick":"bob","message":"live"}`, "net", "#go"},
		{"incoming private message", "irc:event:message", `{"serverId":"net","channel":"ALICE","nick":"bob","message":"live"}`, "net", "bob"},
		{"outgoing private echo", "irc:event:message", `{"serverId":"net","channel":"bob","nick":"alice","message":"live"}`, "net", "bob"},
		{"second network same channel", "irc:event:message", `{"serverId":"other","channel":"#go","nick":"bob","message":"live"}`, "other", "#go"},
		{"notice", "irc:event:notice", `{"serverId":"net","target":"#go","nick":"bob","message":"live"}`, "net", "#go"},
		{"notice target takes precedence", "irc:event:notice", `{"serverId":"net","target":"#go","channel":"#wrong","nick":"bob","message":"live"}`, "net", "#go"},
		{"private notice", "irc:event:notice", `{"serverId":"net","target":"alice","nick":"bob","message":"live"}`, "net", "bob"},
		{"server notice", "irc:event:notice", `{"serverId":"net","nick":"server","message":"live"}`, "net", "@status"},
		{"target compatibility", "irc:event:message", `{"serverId":"net","target":"#go","nick":"bob","message":"live"}`, "net", "#go"},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := &Client{ctx: context.Background(), done: make(chan struct{}), events: make(chan relay.Event, 32), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{"net": json.RawMessage(`{"name":"Libera"}`), "other": json.RawMessage(`{"name":"OFTC"}`)}, nicks: map[string]string{"net": "alice", "other": "alice"}, lastseen: map[string]int64{}}
			c.mu.Lock()
			c.handle(test.event, json.RawMessage(test.payload))
			c.mu.Unlock()
			var lines []relay.Response
			// A first message from a person waits briefly while OTR reads its policy.
			for until := time.Now().Add(2 * time.Second); len(lines) == 0 && time.Now().Before(until); time.Sleep(2 * time.Millisecond) {
				for len(c.events) > 0 {
					e := <-c.events
					if e.Response.Type == "line" {
						lines = append(lines, e.Response)
					}
				}
			}
			if len(lines) != 1 {
				t.Fatalf("expected an immediate line event, got %d", len(lines))
			}
			b := c.buffers[lines[0].BufferID]
			if b == nil || b.server != test.server || b.target != test.target {
				t.Fatalf("wrong live destination: %+v", b)
			}
			var line relay.Line
			if err := json.Unmarshal(lines[0].Body, &line); err != nil || line.Message != "live" {
				t.Fatal("invalid line", line, err)
			}
			// Repeated delivery must not append the same timestamped live message.
			if test.name == "channel message" {
				c.handle(test.event, json.RawMessage(test.payload))
				if len(b.wire.Lines) != 1 {
					t.Fatal("duplicate live message")
				}
			}
		})
	}
}

// After the user reads a channel, the next message must show exactly one
// unread, not the old count plus one.
