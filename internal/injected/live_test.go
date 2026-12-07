package injected

import (
	"context"
	"encoding/json"
	"fmt"
	"golang.org/x/net/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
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
			c.handle(test.event, json.RawMessage(test.payload))
			var lines []relay.Response
			for len(c.events) > 0 {
				e := <-c.events
				if e.Response.Type == "line" {
					lines = append(lines, e.Response)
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

// Real Socket.IO frames must reach both frontends' shared event stream without
// polling history or waiting for another server event to flush a live message.
func TestWebSocketDeliversLiveMessagesWithoutHistoryRefresh(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/servers", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"id":"net","name":"Libera","nickname":"alice"},{"id":"other","name":"OFTC","nickname":"alice"}]`))
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"username":"alice"}`)) })
	pong := make(chan struct{}, 1)
	mux.Handle("/socket.io/", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		ws.SetDeadline(time.Now().Add(5 * time.Second))
		websocket.Message.Send(ws, `0{"sid":"live","pingInterval":25000,"pingTimeout":20000}`)
		var raw string
		if websocket.Message.Receive(ws, &raw) != nil {
			return
		}
		websocket.Message.Send(ws, "40{}")
		for websocket.Message.Receive(ws, &raw) == nil {
			if raw == "3live" {
				select {
				case pong <- struct{}{}:
				default:
				}
				continue
			}
			p, err := decode(raw)
			if err != nil {
				t.Error(err)
				return
			}
			switch p.name {
			case "sync:get":
				websocket.Message.Send(ws, fmt.Sprintf(`43%d[{"lastseen":{}}]`, p.id))
				for _, frame := range []string{
					`42["irc:event:message",{"serverId":"net","channel":"#go","nick":"bob","message":"live channel","timestamp":1700000000000}]`,
					`42["irc:event:message",{"serverId":"other","channel":"#go","nick":"carol","message":"other network","timestamp":1700000000001}]`,
					`42["irc:event:message",{"serverId":"net","channel":"ALICE","nick":"bob","message":"live private","timestamp":1700000000002}]`,
					`42["irc:event:notice",{"serverId":"net","target":"#go","nick":"server","message":"live notice","timestamp":1700000000003}]`,
					"2live",
				} {
					if err := websocket.Message.Send(ws, frame); err != nil {
						return
					}
				}
			case "history:get":
				t.Error("live delivery required a history refresh")
				return
			}
		}
	}))
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := Connect(ctx, relay.Config{URL: strings.TrimPrefix(server.URL, "https://"), Password: "test-token", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	events := make(chan relay.Event, 32)
	go client.Run(events)
	destinations := map[relay.ID]relay.Buffer{}
	expected := map[string]string{"live channel": "net:#go", "other network": "other:#go", "live private": "net:bob", "live notice": "net:#go"}
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for len(expected) > 0 {
		select {
		case e, ok := <-events:
			if !ok {
				t.Fatal("live stream closed")
			}
			if e.Err != nil {
				t.Fatal(e.Err)
			}
			switch e.Response.Type {
			case "buffer":
				var b relay.Buffer
				if err := json.Unmarshal(e.Response.Body, &b); err != nil {
					t.Fatal(err)
				}
				destinations[b.ID] = b
			case "line":
				var line relay.Line
				if err := json.Unmarshal(e.Response.Body, &line); err != nil {
					t.Fatal(err)
				}
				want, ok := expected[line.Message]
				if !ok {
					t.Fatal("unexpected or duplicate live message", line.Message)
				}
				b := destinations[e.Response.BufferID]
				if got := b.Local["server_id"] + ":" + b.Local["channel"]; got != want {
					t.Fatalf("live routing: got %q, want %q", got, want)
				}
				delete(expected, line.Message)
			}
		case <-deadline.C:
			t.Fatalf("live messages delayed or dropped: %v", expected)
		}
	}
	select {
	case <-pong:
	case <-deadline.C:
		t.Fatal("live traffic stalled heartbeat handling")
	}
}

func TestInitialReadSyncRejectionIsReported(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/servers", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) })
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"username":"test"}`)) })
	mux.Handle("/socket.io/", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		websocket.Message.Send(ws, `0{"pingInterval":25000,"pingTimeout":20000}`)
		var raw string
		if websocket.Message.Receive(ws, &raw) != nil {
			return
		}
		websocket.Message.Send(ws, "40{}")
		for websocket.Message.Receive(ws, &raw) == nil {
			p, err := decode(raw)
			if err != nil {
				return
			}
			if p.name == "sync:get" {
				websocket.Message.Send(ws, fmt.Sprintf(`43%d[{"ok":false,"error":"denied"}]`, p.id))
			}
		}
	}))
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, err := Connect(ctx, relay.Config{URL: strings.TrimPrefix(server.URL, "https://"), Password: "synthetic-token", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	events := make(chan relay.Event, 16)
	go client.Run(events)
	for {
		select {
		case e, ok := <-events:
			if !ok {
				t.Fatal("session ended without explaining read-sync failure")
			}
			if e.Err != nil {
				if !strings.Contains(e.Err.Error(), "read synchronization failed") {
					t.Fatal(e.Err)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("rejected read sync stayed silently connected")
		}
	}
}

// After the user reads a channel, the next message must show exactly one
// unread, not the old count plus one.
func TestHotlistRestartsAfterRead(t *testing.T) {
	c := &Client{ctx: context.Background(), done: make(chan struct{}), events: make(chan relay.Event, 64), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{"net": json.RawMessage(`{"name":"Libera"}`)}, nicks: map[string]string{"net": "alice"}, lastseen: map[string]int64{}, syncReady: false}
	msg := func(ts int64, text string) {
		c.handle("irc:event:message", json.RawMessage(fmt.Sprintf(`{"serverId":"net","channel":"#go","nick":"bob","message":%q,"timestamp":%d}`, text, ts)))
	}
	lastHotlist := func() int {
		total := -1
		for len(c.events) > 0 {
			e := <-c.events
			if e.Response.Type == "hotlist" {
				var items []struct {
					Count []int `json:"count"`
				}
				json.Unmarshal(e.Response.Body, &items)
				if len(items) > 0 {
					total = 0
					for _, n := range items[0].Count {
						total += n
					}
				}
			}
		}
		return total
	}
	msg(1000, "one")
	msg(2000, "two")
	msg(3000, "three")
	if got := lastHotlist(); got != 3 {
		t.Fatal("expected 3 unread, got", got)
	}
	var id relay.ID
	for k := range c.buffers {
		id = k
	}
	c.ReadAt(id, time.UnixMilli(3000)) // not synced yet: queued locally
	c.mu.Lock()
	c.hotlist()
	c.mu.Unlock()
	if got := lastHotlist(); got != 0 {
		t.Fatal("read did not reset the hotlist, got", got)
	}
	msg(4000, "four")
	if got := lastHotlist(); got != 1 {
		t.Fatal("next message should be 1 unread, got", got)
	}
}
