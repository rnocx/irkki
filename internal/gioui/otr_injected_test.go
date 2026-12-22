//go:build libotr && cgo && !ci

package gioui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
)

// injectedServer is just enough of the Injected API for one account with one
// network. to is the event stream of the person it talks to.
type injectedServer struct {
	*httptest.Server
	nick, other string
	events      chan string
	to          *injectedServer
}

func (s *injectedServer) emit(name string, data map[string]any) {
	data["serverId"], data["timestamp"] = "1", time.Now().UnixMilli()
	b, _ := json.Marshal(data)
	s.events <- "event: " + name + "\ndata: " + string(b) + "\n\n"
}

func newInjectedServer(t *testing.T, nick, other string) *injectedServer {
	s := &injectedServer{nick: nick, other: other, events: make(chan string, 1024)}
	stop := make(chan struct{})
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		reply := func(v any) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(v)
		}
		var body struct{ Target, Text, Line string }
		if r.Method == http.MethodPost {
			data, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(data, &body)
		}
		switch path {
		case "/me":
			reply(map[string]any{"username": nick, "token": map[string]any{"scopes": []string{"read", "send"}}})
		case "/networks":
			reply(map[string]any{"networks": []any{map[string]any{"id": "1", "name": "Libera", "nickname": nick,
				"state": map[string]any{"status": "connected", "nickname": nick}}}})
		case "/events":
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "event: ready\ndata: {}\n\n")
			w.(http.Flusher).Flush()
			for {
				select {
				case e := <-s.events:
					io.WriteString(w, e)
					w.(http.Flusher).Flush()
				case <-r.Context().Done():
					return
				case <-stop:
					return
				}
			}
		case "/networks/1/buffers":
			reply(map[string]any{"channels": []string{}, "queries": []string{}})
		case "/networks/1/channels":
			reply(map[string]any{"channels": []any{}})
		case "/networks/1/messages":
			if r.Method != http.MethodPost {
				reply(map[string]any{"messages": []any{}})
				return
			}
			if otr.IsFrame(body.Text) {
				s.to.emit("raw", map[string]any{"command": "PRIVMSG", "params": []string{other, body.Text},
					"line": fmt.Sprintf(":%s!%s@host PRIVMSG %s :%s", nick, nick, other, body.Text)})
			} else {
				s.to.emit("message", map[string]any{"channel": nick, "nick": nick, "message": body.Text})
			}
			reply(map[string]any{"ok": true})
		case "/networks/1/raw":
			if strings.HasPrefix(body.Line, "USERHOST ") {
				s.emit("raw", map[string]any{"command": "302", "line": fmt.Sprintf(":srv 302 %s :%s=+%s@host", nick, nick, nick)})
			}
			reply(map[string]any{"ok": true})
		case "/networks/1/read-state":
			reply(map[string]any{"readState": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() { close(stop); s.Server.Close() })
	return s
}

// The desktop client on Injected: we open a conversation, start OTR from the
// header, and the header and the buffer list follow the session.
func TestOTRFromTheHeaderOnInjected(t *testing.T) {
	// The connections' workers outlive the test briefly, so removal is best effort.
	dir, err := os.MkdirTemp("", "irkki-gio-otr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	alice, bob := newInjectedServer(t, "alice", "bob"), newInjectedServer(t, "bob", "alice")
	alice.to, bob.to = bob, alice

	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.saves.wait)
	a.mgr.Lock()
	for _, s := range []*injectedServer{alice, bob} {
		a.mgr.Connect(core.Profile{ID: s.nick, Name: s.nick, Backend: "injected-api", Address: s.URL, DisableTLS: true}, "token", "")
	}
	a.mgr.Unlock()
	t.Cleanup(func() {
		a.mgr.Lock()
		defer a.mgr.Unlock()
		for _, n := range a.mgr.Nets {
			n.Disconnect()
		}
	})

	// wait runs cond under the lock until it holds.
	wait := func(what string, cond func() bool) {
		t.Helper()
		for until := time.Now().Add(90 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			a.mgr.Lock()
			ok := cond()
			a.mgr.Unlock()
			if ok {
				return
			}
			if time.Now().After(until) {
				a.mgr.Lock()
				defer a.mgr.Unlock()
				for _, n := range a.networks() {
					for _, name := range n.Buffers() {
						for _, e := range n.State.Buffer(name).Entries {
							t.Log(n.ID, name, e.Text)
						}
					}
				}
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}
	// child is the account's network, under its connection.
	child := func(id string) *network {
		for _, n := range a.networks() {
			if n.Parent != nil && n.Parent.ID == id && n.Ready {
				return n
			}
		}
		return nil
	}
	wait("both accounts", func() bool {
		x, y := child("alice"), child("bob")
		return x != nil && y != nil && len(x.State.Buffer("Server").Entries) > 0 && len(y.State.Buffer("Server").Entries) > 0
	})

	a.mgr.Lock()
	us := child("alice")
	a.selectBuffer(us, "Server")
	a.submit("/query bob")
	if !a.otrControls(us, "bob") {
		t.Fatal("the header offers no OTR on Injected")
	}
	a.mgr.Unlock()
	// The press of Start OTR, straight after /query.
	a.mgr.Lock()
	a.otrOp(us, "bob", "start", "")
	a.mgr.Unlock()

	both := func(want otr.Lock) func() bool {
		return func() bool {
			x, y := child("alice"), child("bob")
			return a.peerLock(x, "bob") == want && a.peerLock(y, "alice") == want &&
				a.bufferLock(x, "bob") == want && a.bufferLock(y, "alice") == want
		}
	}
	wait("an unverified session in both headers and lists", both(otr.LockUnverified))
	a.mgr.Lock()
	a.otrOp(child("alice"), "bob", "trust", "")
	a.otrOp(child("bob"), "alice", "trust", "")
	a.mgr.Unlock()
	wait("a verified session in both headers and lists", both(otr.LockVerified))

	has := func(n *network, buffer, text string) bool {
		for _, e := range n.State.Buffer(buffer).Entries {
			if strings.HasSuffix(e.Text, text) && e.Lock == otr.LockVerified {
				return true
			}
		}
		return false
	}
	a.mgr.Lock()
	a.selectBuffer(child("alice"), "bob")
	a.submit("meet at the usual place")
	a.mgr.Unlock()
	wait("bob reading it", func() bool { return has(child("bob"), "alice", "meet at the usual place") })

	a.mgr.Lock()
	a.otrOp(child("alice"), "bob", "stop", "")
	a.mgr.Unlock()
	wait("the lock leaving the list", func() bool { return a.bufferLock(child("alice"), "bob") == otr.LockNone })
}
