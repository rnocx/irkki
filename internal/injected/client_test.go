package injected

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"golang.org/x/net/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProtocolPackets(t *testing.T) {
	for text, want := range map[string]string{`0{"pingInterval":25000,"pingTimeout":20000}`: "open", "2probe": "ping", `40{"sid":"s"}`: "connected", `44{"message":"secret must not escape"}`: "rejected", `421["history:get",{}]`: "event", `431[{"messages":[]}]`: "ack", `42/other,["event",{}]`: "", "41": "closed"} {
		p, e := decode(text)
		if e != nil || p.kind != want {
			t.Fatal(text, p, e)
		}
	}
	for _, text := range []string{"0{}", "43oops[]", "42broken", `42[1]`} {
		if _, e := decode(text); e == nil {
			t.Fatal("accepted malformed packet", text)
		}
	}
}
func TestInjectedAuthenticationSnapshotsChatHistoryAndRead(t *testing.T) {
	messages := make(chan string, 4)
	reads := make(chan map[string]int64, 4)
	pong := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/servers", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-canary" {
			t.Error("missing token header")
		}
		w.Write([]byte(`[{"id":"net","name":"Libera","nickname":"alice"}]`))
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-canary" {
			t.Error("missing account verification token")
		}
		w.Write([]byte(`{"username":"account-alice"}`))
	})
	mux.Handle("/socket.io/", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		ws.SetDeadline(time.Now().Add(8 * time.Second))
		if strings.Contains(ws.Request().URL.String(), "token-canary") || ws.Request().Header.Get("Authorization") != "" {
			t.Error("token leaked into websocket URL/header")
		}
		if ws.Request().URL.Query().Get("EIO") != "4" {
			t.Error("wrong engine version")
		}
		websocket.Message.Send(ws, `0{"sid":"test","pingInterval":25000,"pingTimeout":20000}`)
		var raw string
		if websocket.Message.Receive(ws, &raw) != nil {
			return
		}
		var auth map[string]string
		if !strings.HasPrefix(raw, "40") || json.Unmarshal([]byte(raw[2:]), &auth) != nil || auth["token"] != "token-canary" {
			t.Error("wrong Socket.IO authentication")
		}
		websocket.Message.Send(ws, "40{}")
		websocket.Message.Send(ws, "2probe")
		for websocket.Message.Receive(ws, &raw) == nil {
			if raw == "3probe" {
				select {
				case pong <- struct{}{}:
				default:
				}
				continue
			}
			p, e := decode(raw)
			if e != nil {
				t.Error(e)
				return
			}
			var payload map[string]json.RawMessage
			json.Unmarshal(p.value, &payload)
			reply := func(v any) {
				data, _ := json.Marshal([]any{v})
				websocket.Message.Send(ws, fmt.Sprintf("43%d%s", p.id, data))
			}
			switch p.name {
			case "sync:get":
				reply(map[string]any{"lastseen": map[string]int64{"net:#go": 0}})
				websocket.Message.Send(ws, `42["irc:event:channels-sync",{"serverId":"net","channels":["#go"],"users":{"#go":[{"nick":"alice","prefix":"~@"},{"nick":"bob","prefix":"+"}]},"topics":{"#go":{"topic":"A topic"}}}]`)
			case "history:get":
				reply(map[string]any{"messages": []any{map[string]any{"nick": "bob", "text": "old", "type": "privmsg", "timestamp": int64(1700000000000)}, map[string]any{"nick": "bob", "text": "new", "type": "privmsg", "timestamp": int64(1700000001000)}}})
			case "irc:send-message":
				messages <- str(payload, "message")
				reply(map[string]bool{"ok": true})
			case "sync:set":
				var values map[string]int64
				json.Unmarshal(payload["value"], &values)
				reads <- values
				reply(map[string]bool{"ok": true})
			default:
				if p.id > 0 {
					reply(map[string]bool{"ok": true})
				}
			}
		}
	}))
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	client, err := Connect(ctx, relay.Config{URL: strings.TrimPrefix(server.URL, "https://"), Password: "token-canary", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	if err != nil {
		t.Fatal(err)
	}
	if client.AccountName() != "account-alice" {
		t.Fatal("account name not discovered")
	}
	defer client.Close()
	events := make(chan relay.Event, 64)
	go client.Run(events)
	var channel relay.Buffer
	for channel.ID == 0 || len(channel.Lines) < 2 || channel.Title != "A topic" {
		select {
		case e := <-events:
			if e.Err != nil {
				t.Fatal(e.Err)
			}
			if e.Response.Type == "buffer" {
				var b relay.Buffer
				json.Unmarshal(e.Response.Body, &b)
				if b.Local["channel"] == "#go" {
					channel = b
				}
			}
		case <-ctx.Done():
			t.Fatal("channel snapshot missing")
		}
	}
	if len(channel.Root.Nicks) != 2 || channel.Root.Nicks[0].Prefix != "~@" {
		t.Fatal("nicklist missing", channel.Root)
	}
	response, err := client.Fetch(channel.ID, 200)
	if err != nil {
		t.Fatal(err)
	}
	var replay relay.Buffer
	json.Unmarshal(response.Body, &replay)
	if len(replay.Lines) != 2 {
		t.Fatal("repeated history duplicated lines", len(replay.Lines))
	}
	if err := client.Input(channel.ID, "//quit"); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-messages:
		if message != "/quit" {
			t.Fatal("literal slash changed", message)
		}
	case <-ctx.Done():
		t.Fatal("send missing")
	}
	for _, boundary := range []int64{1700000000000, 1700000001000} {
		if err := client.ReadAt(channel.ID, time.UnixMilli(boundary)); err != nil {
			t.Fatal(err)
		}
		select {
		case values := <-reads:
			if values["net:#go"] != boundary {
				t.Fatal("read marker crossed displayed boundary", values)
			}
		case <-ctx.Done():
			t.Fatal("read sync missing")
		}
	}

	select {
	case <-pong:
	case <-ctx.Done():
		t.Fatal("no heartbeat pong")
	}
}
func TestInjectedAuthFailureDoesNotExposeToken(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401); w.Write([]byte("token-canary")) }))
	defer server.Close()
	_, err := Connect(context.Background(), relay.Config{URL: strings.TrimPrefix(server.URL, "https://"), Password: "token-canary", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	var auth *irc.AuthError
	if !errors.As(err, &auth) || strings.Contains(err.Error(), "token-canary") {
		t.Fatal(err)
	}
	if _, err := Connect(context.Background(), relay.Config{URL: "example.com:80", Password: "token-canary", AllowPlain: true}); err == nil {
		t.Fatal("allowed remote plaintext token")
	}
	for _, address := range []string{"evil/%:443", "x:bad", "x:0", "https://x"} {
		if _, err := Connect(context.Background(), relay.Config{URL: address, Password: "token-canary"}); err == nil {
			t.Fatal("invalid endpoint accepted")
		}
	}
}

func TestOwnEchoCoalescingPreservesRepeatedSends(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &Client{ctx: ctx, done: make(chan struct{}), events: make(chan relay.Event, 16), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{"s": json.RawMessage(`{"name":"Network"}`)}, nicks: map[string]string{"s": "alice"}, lastseen: map[string]int64{}}
	b := c.open("s", "#go")
	value := func(at int64, local bool) map[string]json.RawMessage {
		raw, _ := json.Marshal(map[string]any{"nick": "alice", "message": "same message", "timestamp": at, "irkkiLocalEcho": local})
		var v map[string]json.RawMessage
		json.Unmarshal(raw, &v)
		return v
	}
	if _, ok := c.line(b, value(1700000000000, true), false); !ok {
		t.Fatal("first send missing")
	}
	if _, ok := c.line(b, value(1700000000100, false), false); ok {
		t.Fatal("server echo duplicated")
	}
	if _, ok := c.line(b, value(1700000001000, true), false); !ok {
		t.Fatal("second acknowledged send collapsed")
	}
	if len(b.wire.Lines) != 2 {
		t.Fatal("wrong message count")
	}
}

func TestInjectedHeartbeatTimeoutClosesSession(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/servers", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) })
	mux.Handle("/socket.io/", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		websocket.Message.Send(ws, `0{"pingInterval":10,"pingTimeout":10}`)
		var text string
		if websocket.Message.Receive(ws, &text) != nil {
			return
		}
		websocket.Message.Send(ws, "40{}")
		for websocket.Message.Receive(ws, &text) == nil {
		}
	}))
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	client, err := Connect(ctx, relay.Config{URL: strings.TrimPrefix(server.URL, "http://"), Password: "fake-token", AllowPlain: true})
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan relay.Event, 16)
	go client.Run(events)
	select {
	case e := <-events:
		if e.Err == nil || !strings.Contains(e.Err.Error(), "heartbeat") {
			t.Fatal("missing heartbeat failure", e.Err)
		}
	case <-ctx.Done():
		t.Fatal("heartbeat deadline not enforced")
	}
	client.Close()
}

func TestBufferIDsStableAcrossDiscoveryOrder(t *testing.T) {
	makeClient := func() *Client {
		return &Client{ctx: context.Background(), done: make(chan struct{}), events: make(chan relay.Event, 16), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{"a": json.RawMessage(`{"name":"Libera"}`), "b": json.RawMessage(`{"name":"OFTC"}`)}, nicks: map[string]string{}, lastseen: map[string]int64{}}
	}
	first, second := makeClient(), makeClient()
	a1 := first.open("a", "#dev")
	b1 := first.open("b", "#dev")
	b2 := second.open("b", "#dev")
	a2 := second.open("a", "#dev")
	if a1.wire.ID != a2.wire.ID || b1.wire.ID != b2.wire.ID || a1.wire.ID == b1.wire.ID {
		t.Fatal("unstable or merged network buffer IDs")
	}
}

func TestEventTagMapsHistoryTypes(t *testing.T) {
	for kind, want := range map[string]string{"join": "irc_join", "PART": "irc_part", "quit": "irc_quit", "mode": "irc_mode", "privmsg": ""} {
		if got := eventTag(kind); got != want {
			t.Fatal(kind, got)
		}
	}
}
