package injected

// End-to-end tests against a fake of the service described at
// https://injected-irc.com/developers.html, over TLS and the SSE wire format.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

const fakeToken = "inj_pat_test"

// fakeInjected serves /api/v1. strings selects the other reading of the types
// the documentation leaves open: numeric ids and cursors, ISO 8601 timestamps.
type fakeInjected struct {
	t       *testing.T
	server  *httptest.Server
	other   bool
	mu      sync.Mutex
	streams map[chan string]bool
	opened  int
	busy    int // streams to refuse with too_many_streams
	history map[string][]fakeMessage
	markers map[string]int64
	calls   []fakeCall
	nets    []string
	// Set for a test with two accounts: the nickname of this one, the queries
	// it lists, and what to do with a line it was asked to send.
	nick    string
	queries []string
	posted  func(path string, body map[string]any)
	// paced keeps the client's rate limiting on; remaining is the budget the
	// server then reports, 100 when unset.
	paced     bool
	remaining string
	asked     []string // targets of the history requests
	revoked   bool
	// edit changes a network as the website would; listEvery shortens the
	// periodic read of the list.
	edit      func(id string, network map[string]any)
	listEvery time.Duration
}

type fakeMessage struct {
	at                int64
	kind, nick, words string
}

type fakeCall struct {
	method, path string
	body         map[string]any
}

func newFake(t *testing.T, other bool) *fakeInjected {
	f := &fakeInjected{t: t, other: other, streams: map[chan string]bool{}, markers: map[string]int64{"#go": 1500}, nets: []string{"7"}, history: map[string][]fakeMessage{
		"#go":   {{1000, "privmsg", "bob", "seen"}, {2000, "privmsg", "bob", "unseen"}, {2100, "join", "carol", "carol joined"}},
		"alice": {{time.Now().UnixMilli() - 1000, "privmsg", "alice", "psst"}},
	}}
	f.server = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(func() {
		f.drop()
		f.server.Close()
	})
	return f
}

func (f *fakeInjected) stamp(ms int64) any {
	if f.other {
		return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z07:00")
	}
	return ms
}

func (f *fakeInjected) id(id string) any {
	if f.other {
		n, _ := strconv.Atoi(id)
		return n
	}
	return id
}

func (f *fakeInjected) network(id string) map[string]any {
	network := map[string]any{
		"id": f.id(id), "name": "Libera", "host": "irc.libera.chat", "port": 6697, "ssl": true, "acceptInvalidCert": false,
		"nickname": "me", "username": "me", "realname": "Me", "saslUsername": nil, "hasPassword": false, "hasSaslPassword": false,
		"autoConnect": true, "autoJoinChannels": []string{"#go"}, "performCommandCount": 0, "keepNick": false, "bouncer": false,
		"floodProtection": map[string]any{"enabled": true, "burstCount": 4, "burstInterval": 1500},
		"state":           map[string]any{"status": "connected", "nickname": cmp.Or(f.nick, "me_"), "modes": "i", "isOper": false, "channelCount": 1, "lastError": nil},
		"addedLater":      map[string]any{"ignore": true},
	}
	if f.edit != nil {
		f.edit(id, network)
	}
	return network
}

func (f *fakeInjected) fail(w http.ResponseWriter, status int, code string) {
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "0")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "refused: " + code, "code": code})
}

func (f *fakeInjected) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	revoked := f.revoked
	f.mu.Unlock()
	if revoked || r.Header.Get("Authorization") != "Bearer "+fakeToken {
		f.fail(w, 401, "invalid_token")
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, "/api/v1")
	if !ok {
		f.fail(w, 404, "not_found")
		return
	}
	if path == "/events" {
		f.stream(w, r)
		return
	}
	var body map[string]any
	if data, _ := io.ReadAll(r.Body); len(data) > 0 {
		if r.Header.Get("Content-Type") != "application/json" || json.Unmarshal(data, &body) != nil {
			f.fail(w, 400, "invalid_request")
			return
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeCall{r.Method, path, body})
	if f.posted != nil && r.Method == http.MethodPost {
		f.posted(path, body)
	}
	w.Header().Set("X-RateLimit-Remaining", cmp.Or(f.remaining, "100"))
	// An epoch reset time must not be mistaken for seconds to wait.
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Unix()+60, 10))
	reply := func(status int, value any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(value)
	}
	ok200 := map[string]any{"ok": true}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case path == "/me":
		reply(200, map[string]any{"id": f.id("1"), "username": "account", "plan": "pro", "token": map[string]any{"id": f.id("2"), "name": "test", "scopes": []string{"read", "send", "manage"}, "expiresAt": nil}})
	case path == "/networks" && r.Method == http.MethodGet:
		list := []any{}
		for _, id := range f.nets {
			list = append(list, f.network(id))
		}
		reply(200, map[string]any{"networks": list})
	case path == "/networks" && r.Method == http.MethodPost:
		if body["host"] == nil || body["nickname"] == nil {
			f.fail(w, 400, "invalid_request")
			return
		}
		f.nets = append(f.nets, "8")
		reply(201, map[string]any{"ok": true, "network": f.network("8"), "connectError": nil})
	case len(parts) == 2 && parts[0] == "networks":
		if !slices.Contains(f.nets, parts[1]) {
			f.fail(w, 404, "not_found")
			return
		}
		if r.Method == http.MethodDelete {
			f.nets = slices.DeleteFunc(f.nets, func(id string) bool { return id == parts[1] })
			reply(200, ok200)
			return
		}
		reply(200, f.network(parts[1]))
	case len(parts) == 3 && parts[0] == "networks":
		f.networkRoute(w, r, parts[2], body, reply)
	default:
		f.fail(w, 404, "not_found")
	}
}

func (f *fakeInjected) networkRoute(w http.ResponseWriter, r *http.Request, action string, body map[string]any, reply func(int, any)) {
	query := r.URL.Query()
	switch r.Method + " " + action {
	case "GET channels":
		reply(200, map[string]any{"channels": []any{map[string]any{"name": "#go", "topic": "Gophers", "topicSetBy": "bob", "modes": "+nt", "memberCount": 2}}})
	case "GET members":
		reply(200, map[string]any{"channel": query.Get("channel"), "members": []any{
			map[string]any{"nick": "bob", "prefix": "@", "modes": []string{"o"}, "ident": "b", "hostname": "host"},
			map[string]any{"nick": "me_", "prefix": "", "modes": []string{}, "ident": "m", "hostname": "host"},
		}})
	case "GET buffers":
		queries := f.queries
		if queries == nil {
			queries = []string{"alice"}
		}
		reply(200, map[string]any{"channels": []string{"#go"}, "queries": queries})
	case "GET messages":
		f.asked = append(f.asked, query.Get("target"))
		all := f.history[query.Get("target")]
		limit, err := strconv.Atoi(query.Get("limit"))
		if err != nil || limit < 1 || limit > 500 || query.Get("target") == "" {
			f.fail(w, 400, "invalid_request")
			return
		}
		end := len(all)
		if before := query.Get("before"); before != "" {
			end, _ = strconv.Atoi(before)
		}
		// Pages of two, whatever was asked for, to exercise the cursor.
		start := max(0, end-min(limit, 2))
		messages := []any{}
		for i, m := range all[start:end] {
			messages = append(messages, map[string]any{"id": f.id(strconv.Itoa(start + i)), "target": query.Get("target"), "type": m.kind, "nick": m.nick, "text": m.words, "timestamp": f.stamp(m.at), "ident": "i", "hostname": "h"})
		}
		var next any
		if start > 0 {
			next = f.id(strconv.Itoa(start))
		}
		reply(200, map[string]any{"messages": messages, "nextBefore": next})
	case "GET read-state":
		state := []any{}
		for target, at := range f.markers {
			state = append(state, map[string]any{"target": target, "lastReadTimestamp": f.stamp(at)})
		}
		reply(200, map[string]any{"readState": state})
	case "PUT read-state":
		reply(200, map[string]any{"ok": true, "target": body["target"], "lastReadTimestamp": body["lastReadTimestamp"]})
	case "POST messages":
		if body["target"] == "#closed" {
			f.fail(w, 409, "not_connected")
			return
		}
		reply(200, map[string]any{"ok": true, "timestamp": f.stamp(time.Now().UnixMilli())})
	case "POST join", "POST part", "POST topic", "POST nick", "POST away", "POST raw", "POST connect", "POST disconnect", "POST reconnect":
		reply(200, map[string]any{"ok": true})
	default:
		f.fail(w, 404, "not_found")
	}
}

func (f *fakeInjected) stream(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if f.busy > 0 {
		f.busy--
		f.mu.Unlock()
		f.fail(w, 429, "too_many_streams")
		return
	}
	events := make(chan string, 64)
	f.streams[events] = true
	f.opened++
	f.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "event: ready\ndata: {\"time\":%d}\n\n: ping\n\n", time.Now().UnixMilli())
	w.(http.Flusher).Flush()
	for {
		select {
		case block, ok := <-events:
			if !ok {
				return
			}
			_, _ = io.WriteString(w, block)
			w.(http.Flusher).Flush()
		case <-r.Context().Done():
			f.mu.Lock()
			delete(f.streams, events)
			f.mu.Unlock()
			return
		}
	}
}

func (f *fakeInjected) emit(name string, data map[string]any) {
	if _, ok := data["serverId"]; !ok {
		data["serverId"] = f.id("7")
	}
	if _, ok := data["timestamp"]; !ok {
		data["timestamp"] = f.stamp(time.Now().UnixMilli())
	}
	encoded, _ := json.Marshal(data)
	f.mu.Lock()
	defer f.mu.Unlock()
	for stream := range f.streams {
		stream <- ": ping\n\nevent: " + name + "\ndata: " + string(encoded) + "\n\n"
	}
}

// drop ends every open stream, as a proxy or a restart would.
func (f *fakeInjected) drop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for stream := range f.streams {
		close(stream)
		delete(f.streams, stream)
	}
}

func (f *fakeInjected) called(method, path string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var bodies []map[string]any
	for _, call := range f.calls {
		if call.method == method && call.path == path {
			bodies = append(bodies, call.body)
		}
	}
	return bodies
}

// frontend records what a window would have been told.
type frontend struct {
	t       *testing.T
	mu      sync.Mutex
	buffers map[string]relay.Buffer
	lines   map[relay.ID][]relay.Line
	typing  []relay.Typing
	errs    []error
	closed  map[string]bool
}

func (w *frontend) receive(e relay.Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if e.Err != nil {
		w.errs = append(w.errs, e.Err)
		return
	}
	switch e.Response.Type {
	case "buffer":
		var b relay.Buffer
		if json.Unmarshal(e.Response.Body, &b) != nil {
			return
		}
		if e.Response.Event == "buffer_closed" {
			w.closed[b.Local["channel"]] = true
			delete(w.buffers, b.Local["channel"])
			return
		}
		w.buffers[b.Local["channel"]] = b
		if len(b.Lines) > 0 {
			w.lines[b.ID] = b.Lines
		}
	case "line":
		var line relay.Line
		if json.Unmarshal(e.Response.Body, &line) == nil {
			w.lines[e.Response.BufferID] = append(w.lines[e.Response.BufferID], line)
		}
	case "typing":
		var typing relay.Typing
		if json.Unmarshal(e.Response.Body, &typing) == nil {
			w.typing = append(w.typing, typing)
		}
	}
}

func (w *frontend) buffer(target string) relay.Buffer {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buffers[target]
}

func (w *frontend) text(target string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var text []string
	for _, line := range w.lines[w.buffers[target].ID] {
		text = append(text, line.Message)
	}
	return text
}

func (w *frontend) has(target, message string) bool {
	return slices.ContainsFunc(w.text(target), func(s string) bool { return strings.Contains(s, message) })
}

func (w *frontend) nicks(target string) string {
	var nicks []string
	for _, n := range w.buffer(target).Root.Nicks {
		nicks = append(nicks, n.Prefix+n.Name)
	}
	slices.Sort(nicks)
	return strings.Join(nicks, " ")
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for " + what)
		}
	}
}

func startFake(t *testing.T, f *fakeInjected) (*Client, *frontend) {
	t.Helper()
	// OTR keys live in the config directory. Its workers outlive Close briefly,
	// so removal is best effort.
	dir, err := os.MkdirTemp("", "irkki-injected")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	c, err := ConnectAPI(t.Context(), relay.Config{URL: f.server.URL + "/api/v1/", Password: fakeToken, TLS: f.server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	if err != nil {
		t.Fatal(err)
	}
	c.api.paced = f.paced
	c.api.retryBase = 5 * time.Millisecond
	c.api.listEvery = f.listEvery
	w := &frontend{t: t, buffers: map[string]relay.Buffer{}, lines: map[relay.ID][]relay.Line{}, closed: map[string]bool{}}
	events := make(chan relay.Event, 64)
	done := make(chan struct{})
	go c.Run(events)
	go func() {
		defer close(done)
		for e := range events {
			w.receive(e)
		}
	}()
	t.Cleanup(func() {
		c.Close()
		<-done
	})
	eventually(t, "initial sync", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.syncReady
	})
	return c, w
}

func TestEndToEnd(t *testing.T) {
	for name, other := range map[string]bool{"numbers": false, "other types": true} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, other)
			c, w := startFake(t, f)
			t.Run("sync", func(t *testing.T) { testSync(t, f, c, w) })
			t.Run("events", func(t *testing.T) { testEvents(t, f, c, w) })
			t.Run("input", func(t *testing.T) { testInput(t, f, c, w) })
			t.Run("reconnect", func(t *testing.T) { testReconnect(t, f, c, w) })
			t.Run("networks", func(t *testing.T) { testNetworks(t, f, c, w) })
			w.mu.Lock()
			defer w.mu.Unlock()
			if len(w.errs) != 0 {
				t.Errorf("session errors: %v", w.errs)
			}
		})
	}
}

func testSync(t *testing.T, f *fakeInjected, c *Client, w *frontend) {
	if c.AccountName() != "account" {
		t.Fatal("account name", c.AccountName())
	}
	eventually(t, "history and members", func() bool { return w.has("#go", "unseen") && w.has("alice", "psst") && w.nicks("#go") != "" })
	if got := w.buffer("#go"); got.Title != "Gophers" || got.Local["nick"] != "me_" {
		t.Fatalf("channel = %+v", got)
	}
	if got := w.nicks("#go"); got != "@bob me_" {
		t.Fatalf("members = %q", got)
	}
	// The first page held two entries; loading older follows nextBefore to null.
	id := w.buffer("#go").ID
	for range 2 {
		response, err := c.Fetch(id, 100)
		if err != nil {
			t.Fatal(err)
		}
		var b relay.Buffer
		if err := json.Unmarshal(response.Body, &b); err != nil || len(b.Lines) != 3 || b.Lines[0].Message != "seen" {
			t.Fatalf("paged history = %+v, %v", b.Lines, err)
		}
	}
	if err := c.Read(id); err != nil {
		t.Fatal(err)
	}
	puts := f.called("PUT", "/networks/7/read-state")
	if len(puts) != 1 || puts[0]["target"] != "#go" || puts[0]["lastReadTimestamp"] != jsonValue(f.stamp(2100)) {
		t.Fatalf("read marker = %v", puts)
	}
}

func jsonValue(v any) any {
	data, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(data, &out)
	return out
}

func testEvents(t *testing.T, f *fakeInjected, c *Client, w *frontend) {
	message := func(channel, nick, words string, self, action bool) map[string]any {
		return map[string]any{"nick": nick, "ident": "i", "hostname": "h", "channel": channel, "message": words, "isAction": action, "tags": map[string]any{"msgid": "x"}, "self": self}
	}
	f.emit("message", message("#go", "bob", "live", false, false))
	f.emit("message", message("#go", "bob", "waves", false, true))
	f.emit("message", message("me_", "dave", "private", false, false))
	f.emit("message", message("#go", "me_", "from the web app", true, false))
	f.emit("notice", map[string]any{"nick": "ChanServ", "target": "me_", "message": "welcome"})
	f.emit("somethingNew", map[string]any{})
	eventually(t, "messages", func() bool {
		return w.has("#go", "live") && w.has("#go", "bob waves") && w.has("dave", "private") && w.has("#go", "from the web app") && w.has("ChanServ", "welcome")
	})

	f.emit("join", map[string]any{"nick": "erin", "ident": "e", "hostname": "h", "channel": "#go", "account": nil})
	eventually(t, "join", func() bool { return w.nicks("#go") == "@bob erin me_" })
	f.emit("nick", map[string]any{"oldNick": "erin", "newNick": "erin2"})
	eventually(t, "nick", func() bool { return w.nicks("#go") == "@bob erin2 me_" })
	f.emit("mode", map[string]any{"nick": "bob", "target": "#go", "modes": "+v", "params": []string{"erin2"}, "modeList": []any{}})
	eventually(t, "mode", func() bool { return w.nicks("#go") == "+erin2 @bob me_" })
	f.emit("mode", map[string]any{"nick": "me_", "target": "me_", "modes": "+i", "params": []string{}})
	eventually(t, "user mode", func() bool { return w.has("@status", "sets mode +i") })
	f.emit("part", map[string]any{"nick": "erin2", "ident": "e", "hostname": "h", "channel": "#go", "reason": "bye"})
	eventually(t, "part", func() bool { return w.nicks("#go") == "@bob me_" && w.has("#go", "erin2 left #go (bye)") })
	f.emit("join", map[string]any{"nick": "erin", "channel": "#go"})
	f.emit("quit", map[string]any{"nick": "erin", "ident": "e", "hostname": "h", "reason": "gone"})
	eventually(t, "quit", func() bool { return w.nicks("#go") == "@bob me_" && w.has("#go", "erin quit") })
	f.emit("join", map[string]any{"nick": "erin", "channel": "#go"})
	f.emit("kick", map[string]any{"nick": "bob", "kicked": "erin", "channel": "#go", "reason": "spam"})
	eventually(t, "kick", func() bool { return w.nicks("#go") == "@bob me_" && w.has("#go", "erin was kicked by bob: spam") })
	f.emit("topic", map[string]any{"nick": "bob", "channel": "#go", "topic": "New topic"})
	eventually(t, "topic", func() bool { return w.buffer("#go").Title == "New topic" })
	f.emit("typing", map[string]any{"target": "#go", "nick": "bob", "state": "active"})
	eventually(t, "typing", func() bool { w.mu.Lock(); defer w.mu.Unlock(); return len(w.typing) == 1 })
	f.emit("read-state", map[string]any{"target": "#go", "lastReadTimestamp": f.stamp(time.Now().UnixMilli())})
	eventually(t, "read-state", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.lastseen["7:#go"] > 1_000_000
	})
	f.emit("connection-state", map[string]any{"status": "connected", "nickname": "me_", "modes": "i", "isOper": false, "error": nil, "host": "irc.libera.chat", "port": 6697, "ssl": true})
	eventually(t, "connection-state", func() bool { return w.buffer("@status").Title == "Network connected" })
	f.emit("error", map[string]any{"error": "Cannot send", "reason": "banned", "channel": "#go"})
	eventually(t, "error", func() bool { return w.has("@status", "#go: Cannot send: banned") })

	f.emit("user-list", map[string]any{"channel": "#go", "users": []any{map[string]any{"nick": "bob", "prefix": "@", "modes": []string{"o"}}, map[string]any{"nick": "frank", "prefix": "+"}}})
	eventually(t, "user-list", func() bool { return w.nicks("#go") == "+frank @bob" })

	// Channel names as strings, then as objects. Neither may close #go.
	for _, channels := range []any{[]string{"#go", "#new"}, []any{map[string]any{"name": "#go"}, map[string]any{"name": "#new"}}} {
		f.emit("channels-sync", map[string]any{"channels": channels, "topics": map[string]any{"#go": map[string]any{"topic": "Synced"}}, "modes": map[string]any{}, "users": map[string]any{"#go": []any{map[string]any{"nick": "bob", "prefix": "@"}}}})
	}
	// An unknown shape must leave the channels alone.
	f.emit("channels-sync", map[string]any{"channels": 2})
	f.emit("message", message("#go", "bob", "after sync", false, false))
	eventually(t, "channels-sync", func() bool { return w.has("#go", "after sync") })
	if w.buffer("#go").Title != "Synced" || w.buffer("#new").ID == 0 || w.nicks("#go") != "@bob" {
		t.Fatalf("after channels-sync: %+v", w.buffer("#go"))
	}
	// A member list far past a megabyte arrives on one data line.
	users := []any{}
	for i := range 30000 {
		users = append(users, map[string]any{"nick": fmt.Sprintf("user%05d", i), "prefix": "", "modes": []string{}})
	}
	f.emit("user-list", map[string]any{"channel": "#new", "users": users})
	eventually(t, "large event", func() bool { return len(w.buffer("#new").Root.Nicks) == 10000 })
}

func testInput(t *testing.T, f *fakeInjected, c *Client, w *frontend) {
	id := w.buffer("#go").ID
	for _, line := range []string{"hello", "/me waves", "/notice bob hi", "/join #x key", "/part later", "/topic A topic", "/nick other", "/away lunch", "/away", "/raw WHOIS bob"} {
		if err := c.Input(id, line); err != nil {
			t.Fatal(line, err)
		}
	}
	got := map[string]string{}
	for _, route := range []string{"messages", "join", "part", "topic", "nick", "away", "raw"} {
		data, _ := json.Marshal(f.called("POST", "/networks/7/"+route))
		got[route] = string(data)
	}
	want := map[string]string{
		"messages": `[{"target":"#go","text":"hello"},{"target":"#go","text":"waves","type":"action"},{"target":"bob","text":"hi","type":"notice"}]`,
		"join":     `[{"channel":"#x","key":"key"}]`,
		"part":     `[{"channel":"#go","reason":"later"}]`,
		"topic":    `[{"channel":"#go","topic":"A topic"}]`,
		"nick":     `[{"nick":"other"}]`,
		"away":     `[{"message":"lunch"},{"message":""}]`,
		"raw":      `[{"line":"WHOIS bob"}]`,
	}
	for route := range want {
		if got[route] != want[route] {
			t.Errorf("%s = %s, want %s", route, got[route], want[route])
		}
	}
	c.mu.Lock()
	closed := c.open("7", "#closed").wire.ID
	c.mu.Unlock()
	if err := c.Input(closed, "hi"); err == nil || !strings.Contains(err.Error(), "refused: not_connected") {
		t.Fatal("error body not reported:", err)
	}
}

func testReconnect(t *testing.T, f *fakeInjected, c *Client, w *frontend) {
	// Written while the stream is down: more than one page of the fake.
	at := time.Now().UnixMilli() + 1000
	f.mu.Lock()
	f.history["#go"] = append(f.history["#go"], fakeMessage{at, "privmsg", "bob", "missed one"}, fakeMessage{at + 1, "privmsg", "bob", "missed two"}, fakeMessage{at + 2, "privmsg", "bob", "missed three"})
	f.busy = 2
	opened := f.opened
	f.mu.Unlock()
	f.drop()
	eventually(t, "a new stream", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.opened > opened })
	eventually(t, "backfill", func() bool {
		return w.has("#go", "missed one") && w.has("#go", "missed two") && w.has("#go", "missed three")
	})
	if !w.has("@status", "live connection lost") || !w.has("@status", "5 live connections") {
		t.Fatalf("outage not reported: %q", w.text("@status"))
	}
	f.emit("message", map[string]any{"nick": "bob", "channel": "#go", "message": "back", "self": false})
	eventually(t, "live after reconnect", func() bool { return w.has("#go", "back") })
	count := 0
	for _, line := range w.text("#go") {
		if line == "missed two" {
			count++
		}
	}
	if count != 1 {
		t.Fatal("backfill duplicated a line:", w.text("#go"))
	}
}

func testNetworks(t *testing.T, f *fakeInjected, c *Client, w *frontend) {
	ctx := t.Context()
	list, err := c.ListNetworks(ctx)
	if err != nil || len(list) != 1 || list[0].ID != "7" || list[0].State.Nickname != "me_" || list[0].FloodProtection.BurstCount != 4 {
		t.Fatalf("networks = %+v, %v", list, err)
	}
	if err := c.SaveNetwork(ctx, Network{Host: "irc.example", Port: 6697, SSL: true, Nickname: "me"}); err != nil {
		t.Fatal(err)
	}
	created := f.called("POST", "/networks")
	if len(created) != 1 {
		t.Fatal("not created")
	}
	for _, key := range []string{"id", "username", "floodProtection", "state", "keepNick", "acceptInvalidCert"} {
		if _, ok := created[0][key]; ok {
			t.Error("create sent", key)
		}
	}
	changed := list[0]
	changed.Name = "Renamed"
	if err := c.SaveNetwork(ctx, changed); err != nil {
		t.Fatal(err)
	}
	if patch := f.called("PATCH", "/networks/7"); len(patch) != 1 || len(patch[0]) != 1 || patch[0]["name"] != "Renamed" {
		t.Fatal("patch", patch)
	}
	for _, action := range []func(context.Context, string) error{c.ConnectNetwork, c.DisconnectNetwork, c.ReconnectNetwork} {
		if err := action(ctx, "7"); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.DeleteNetwork(ctx, "8"); err != nil {
		t.Fatal(err)
	}
	var status *apiError
	if err := c.DeleteNetwork(ctx, "99"); !errors.As(err, &status) || status.code != "not_found" {
		t.Fatal(err)
	}
}

func TestEndToEndTokenRejectedAndRevoked(t *testing.T) {
	f := newFake(t, false)
	_, err := ConnectAPI(t.Context(), relay.Config{URL: f.server.URL, Password: "inj_pat_wrong", TLS: f.server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	var auth *irc.AuthError
	if !errors.As(err, &auth) {
		t.Fatal(err)
	}
	// Revoked while connected: the reconnect gets 401 and stops.
	_, w := startFake(t, f)
	f.mu.Lock()
	opened := f.opened
	f.revoked = true
	f.mu.Unlock()
	f.drop()
	eventually(t, "authentication failure", func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return slices.ContainsFunc(w.errs, func(err error) bool { return errors.As(err, &auth) })
	})
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.opened != opened {
		t.Fatal("kept reconnecting")
	}
}

func TestStreamSilenceIsNoticed(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := newFake(t, false)
	c := newAPITestClient(&apiClient{base: f.server.URL, token: fakeToken, httpClient: f.server.Client(), idle: 20 * time.Millisecond})
	c.ctx, c.cancel = ctx, cancel
	received, err := c.readStream(&streamState{resync: make(chan struct{}, 1)})
	if !received || err == nil || !strings.Contains(err.Error(), "keep-alive") {
		t.Fatal(received, err)
	}
}
