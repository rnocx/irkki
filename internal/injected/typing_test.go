package injected

import (
	"context"
	"encoding/json"
	"github.com/rnocx/irkki/internal/relay"
	"golang.org/x/net/websocket"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// typingClient has one open channel buffer #go on network "net" and our nick "me".
func typingClient(t *testing.T) (*Client, relay.ID) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c := &Client{ctx: ctx, done: make(chan struct{}), events: make(chan relay.Event, 16),
		buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, nicks: map[string]string{"net": "me"}}
	id := relay.ID(7)
	c.buffers[id] = &buffer{server: "net", target: "#go", wire: relay.Buffer{ID: id, Local: map[string]string{"type": "channel"}}}
	c.keys["net\x00"+fold("#go")] = id
	return c, id
}

func nextTyping(t *testing.T, c *Client) (relay.Response, bool) {
	t.Helper()
	select {
	case e := <-c.events:
		return e.Response, true
	default:
		return relay.Response{}, false
	}
}

func TestTypingEventBecomesResponse(t *testing.T) {
	c, id := typingClient(t)
	c.typingEvent("net", "#go", "alice", "active")
	r, ok := nextTyping(t, c)
	if !ok || r.Type != "typing" || r.BufferID != id {
		t.Fatalf("response %+v ok=%v", r, ok)
	}
	var body relay.Typing
	if json.Unmarshal(r.Body, &body) != nil || body.Nick != "alice" || body.State != "active" {
		t.Fatalf("body %s", r.Body)
	}
}

func TestTypingEventRules(t *testing.T) {
	c, _ := typingClient(t)
	c.typingEvent("net", "#go", "ME", "active") // our own echo
	c.typingEvent("net", "#unopened", "alice", "active")
	c.typingEvent("net", "#go", "", "active")
	if r, ok := nextTyping(t, c); ok {
		t.Fatalf("should have been dropped: %+v", r)
	}
	// A private message to us lands in the sender's buffer, but only if it's open.
	c.typingEvent("net", "me", "bob", "active")
	if _, ok := nextTyping(t, c); ok {
		t.Fatal("opened or used a buffer that doesn't exist")
	}
	c.buffers[9] = &buffer{server: "net", target: "bob", wire: relay.Buffer{ID: 9}}
	c.keys["net\x00"+fold("bob")] = 9
	c.typingEvent("net", "me", "bob", "active")
	if r, ok := nextTyping(t, c); !ok || r.BufferID != 9 {
		t.Fatalf("private typing: %+v ok=%v", r, ok)
	}
}

func TestHandleTypingAndRawTagmsg(t *testing.T) {
	c, id := typingClient(t)
	c.servers = map[string]json.RawMessage{"net": json.RawMessage(`{}`)}
	c.handle("irc:event:typing", json.RawMessage(`{"serverId":"net","nick":"alice","ident":"a","hostname":"h","target":"#go","state":"active"}`))
	if r, ok := nextTyping(t, c); !ok || r.Type != "typing" || r.BufferID != id {
		t.Fatalf("typing event: %+v ok=%v", r, ok)
	}
	c.handle("irc:event:raw", json.RawMessage(`{"serverId":"net","command":"TAGMSG","params":["#go"],"line":"@+typing=paused :bob!b@h TAGMSG #go"}`))
	r, ok := nextTyping(t, c)
	var body relay.Typing
	if !ok || json.Unmarshal(r.Body, &body) != nil || body.Nick != "bob" || body.State != "paused" {
		t.Fatalf("raw tagmsg: %+v ok=%v", r, ok)
	}
	c.handle("irc:event:raw", json.RawMessage(`{"serverId":"net","command":"PRIVMSG","params":["#go","hi"],"line":":bob!b@h PRIVMSG #go :hi"}`))
	if _, ok := nextTyping(t, c); ok {
		t.Fatal("a plain message is not typing")
	}
}

func TestTypingSendsVolatileEvent(t *testing.T) {
	got := make(chan string, 1)
	srv := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		var raw string
		if websocket.Message.Receive(ws, &raw) == nil {
			got <- raw
		}
	}))
	defer srv.Close()
	ws, err := websocket.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), "", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	c, id := typingClient(t)
	c.ws = ws
	if err := c.Typing(id, "active"); err != nil {
		t.Fatal(err)
	}
	select {
	case raw := <-got:
		if raw != `42["irc:send-typing",{"serverId":"net","state":"active","target":"#go"}]` {
			t.Fatalf("frame %q", raw)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing sent")
	}
	if c.Typing(id, "bogus") == nil || c.Typing(99, "active") == nil {
		t.Fatal("bad state or buffer accepted")
	}
	c.buffers[id].wire.Local["type"] = "server"
	if err := c.Typing(id, "active"); err != nil {
		t.Fatal(err) // silently nothing for server buffers
	}
}
