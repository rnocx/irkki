//go:build cgo && !ci

package gioui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/net/websocket"

	"github.com/rnocx/irkki/internal/core"
)

// weechatStub is just enough of a WeeChat relay with one channel, recording
// the input it is sent.
type weechatStub struct {
	mu     sync.Mutex
	inputs []string
}

func (s *weechatStub) got() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.inputs)
}

func (s *weechatStub) serve(ws *websocket.Conn) {
	defer ws.Close()
	level := "all"
	buffer := func() string {
		return `{"id":7,"name":"irc.libera.#go","short_name":"#go","notify":"` + level + `","local_variables":{"server":"libera","plugin":"irc","type":"channel","nick":"me"},"lines":[],"last_read_line_id":-1}`
	}
	for {
		type command struct {
			Request string          `json:"request"`
			ID      string          `json:"request_id"`
			Body    json.RawMessage `json:"body"`
		}
		var frame json.RawMessage
		if websocket.JSON.Receive(ws, &frame) != nil {
			return
		}
		var commands []command
		if len(frame) > 0 && frame[0] == '[' {
			if json.Unmarshal(frame, &commands) != nil {
				return
			}
		} else {
			var single command
			if json.Unmarshal(frame, &single) != nil {
				return
			}
			commands = []command{single}
		}
		for _, req := range commands {
			reply := map[string]any{"code": 204, "request_id": req.ID}
			answer := func(kind, body string) {
				reply["code"], reply["body_type"], reply["body"] = 200, kind, json.RawMessage(body)
			}
			switch req.ID {
			case "version":
				answer("version", `{"relay_api_version":"0.6.0"}`)
			case "snapshot":
				answer("buffers", "["+buffer()+"]")
			case "hotlist":
				answer("hotlist", `[]`)
			}
			if req.Request == "GET /api/buffers/7?lines=0&nicks=false" {
				answer("buffer", buffer())
			}
			if req.Request == "POST /api/input" {
				var input struct {
					ID      int    `json:"buffer_id"`
					Command string `json:"command"`
				}
				_ = json.Unmarshal(req.Body, &input)
				if value, ok := strings.CutPrefix(input.Command, "/buffer notify "); ok && input.ID == 7 {
					level = value
					if level == "reset" {
						level = "all"
					}
					_ = websocket.JSON.Send(ws, map[string]any{"code": 200, "event_name": "buffer_notify_changed", "buffer_id": 7, "body_type": "buffer", "body": json.RawMessage(buffer())})
				}
				s.mu.Lock()
				s.inputs = append(s.inputs, input.Command)
				s.mu.Unlock()
			}
			_ = websocket.JSON.Send(ws, reply)
		}
	}
}

func connectedWeeChatStub(t *testing.T) (*App, *network, *weechatStub) {
	t.Helper()
	stub := &weechatStub{}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"relay_api_version":"0.6.0"}`))
	})
	mux.Handle("/api", websocket.Handler(stub.serve))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	a := testApp(t)
	a.mgr.Lock()
	a.connectProfile(core.Profile{ID: "w", Name: "Relay", Backend: "weechat", DisableTLS: true,
		Address: "ws" + strings.TrimPrefix(server.URL, "http") + "/api"}, "secret")
	root := a.networks()[0]
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(root); a.mgr.Unlock() })
	var n *network
	waitFor(t, a, "relay buffers", func() bool {
		n = a.netOf(a.mgr.Network("w/relay/irc:libera"))
		return n != nil && n.Ready
	})

	return a, n, stub
}

func TestWeeChatGetsTheCommandsIrkkiDoesNotHandle(t *testing.T) {
	a, n, stub := connectedWeeChatStub(t)
	a.mgr.Lock()
	a.selectBuffer(n, "#go")
	a.submit("/Window 2 scroll")
	a.submit("/help irc.look.smart_filter")
	// Irkki's own commands stay here, even the terminal-only ones.
	a.submit("/help irkki join")
	if i, _ := a.helpPane.view.Selected(); !a.onHelp() || i.Name != "/join" {
		t.Errorf("/help irkki join opened %v at %q", a.sel, i.Name)
	}
	a.selectBuffer(n, "#go")
	a.submit("/nickmenu")
	a.mgr.Unlock()
	waitFor(t, a, "forwarded input", func() bool { return len(stub.got()) >= 2 })
	a.mgr.Lock()
	a.submit("//literal")
	a.mgr.Unlock()
	waitFor(t, a, "literal line", func() bool { return slices.Contains(stub.got(), "//literal") })

	got := stub.got()
	slices.Sort(got)
	want := []string{"//literal", "/Window 2 scroll", "/help irc.look.smart_filter"}
	if !slices.Equal(got, want) {
		t.Errorf("WeeChat got %q, want %q", got, want)
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	var text []string
	for _, e := range n.State.Buffer("#go").Entries {
		text = append(text, e.Text)
	}
	lines := strings.Join(text, "|")
	if !strings.Contains(lines, "/nickmenu") {
		t.Errorf("local refusal missing: %q", lines)
	}
}

// A WeeChat relay's network group has no connection of its own: /reconnect,
// /disconnect act on the relay. Only the parent menu has connection controls.
func TestWeeChatGroupReconnectAndDisconnectActOnTheRelay(t *testing.T) {
	stub := &weechatStub{}
	var sockets atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"relay_api_version":"0.6.0"}`))
	})
	mux.Handle("/api", websocket.Handler(func(ws *websocket.Conn) {
		sockets.Add(1)
		stub.serve(ws)
	}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	a := testApp(t)
	a.mgr.Lock()
	a.connectProfile(core.Profile{ID: "w", Name: "Relay", Backend: "weechat", DisableTLS: true,
		Address: "ws" + strings.TrimPrefix(server.URL, "http") + "/api"}, "secret")
	root := a.networks()[0]
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(root); a.mgr.Unlock() })
	var n *network
	connected := func(count int32) {
		t.Helper()
		waitFor(t, a, "relay buffers", func() bool {
			n = a.netOf(a.mgr.Network("w/relay/irc:libera"))
			return n != nil && n.Ready && root.Ready && sockets.Load() == count
		})
	}
	connected(1)

	menu := func() {
		a.openNetworkContext(n)
		for _, item := range a.menu.items {
			if item.label == "Reconnect" || item.label == "Disconnect" {
				t.Errorf("unexpected group connection control %q", item.label)
			}
		}
		a.openNetworkContext(root)
		for _, item := range a.menu.items {
			if item.label == "Reconnect" {
				item.run()
				return
			}
		}
		t.Error("no Reconnect in the relay's menu")
	}
	for i, reconnect := range []func(){func() { a.submit("/reconnect") }, menu} {
		a.mgr.Lock()
		a.selectBuffer(n, "#go")
		reconnect()
		if a.sel.net != root {
			t.Error("the relay was not the one reconnected")
		}
		a.mgr.Unlock()
		connected(int32(i + 2))
	}

	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(n, "#go")
	a.submit("/disconnect")
	if root.Ready || root.Listed() || n.Listed() {
		t.Errorf("after /disconnect: relay ready=%v listed=%v group listed=%v", root.Ready, root.Listed(), n.Listed())
	}
}

func TestWeeChatNotificationContextMenu(t *testing.T) {
	a, n, stub := connectedWeeChatStub(t)
	choose := func(label string) {
		t.Helper()
		for _, item := range a.menu.items {
			if item.label == label {
				a.closeMenu()
				item.run()
				return
			}
		}
		t.Fatalf("missing %q in %s", label, menuLabels(a))
	}
	func() {
		a.mgr.Lock()
		defer a.mgr.Unlock()
		a.selectBuffer(n, "Server")
		a.openBufferContext(n, "#go")
		if !strings.Contains(menuLabels(a), "Mute in Irkki") {
			t.Fatal(menuLabels(a))
		}
		choose("WeeChat notifications…")
		choose("✓ All activity")
		a.openBufferContext(n, "#go")
		choose("WeeChat notifications…")
		choose("Mute")
	}()
	waitFor(t, a, "remote mute", func() bool { return n.WeeChatMetadata("#go").Notify == "none" && len(stub.got()) > 0 })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.sel.name != "Server" || n.Muted("#go") {
		t.Fatal("remote mute changed selection or local mute")
	}
	if got := stub.got(); !slices.Equal(got, []string{"/buffer notify none"}) {
		t.Fatal(got)
	}
	a.openBufferContext(n, "#go")
	choose("WeeChat notifications…")
	if got := menuLabels(a); got != "All activity|Messages and highlights|Highlights and PMs|✓ Mute|Reset to default" {
		t.Fatal(got)
	}
	a.disconnect(a.weeChatRoot(n))
	choose("All activity")
	if a.notice == nil || !strings.Contains(a.notice.text, "changed") {
		t.Fatal("stale menu was not rejected")
	}
}
