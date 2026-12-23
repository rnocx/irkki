package session

// The Injected network list against a small fake of the service's REST and
// event stream, through the real client.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
)

type injectedFake struct {
	mu     sync.Mutex
	scopes []string
	nets   []map[string]any
	calls  []string
	bodies []map[string]any
	// forbid makes every change answer 403 insufficient_scope.
	forbid bool
	events []chan string
}

func fakeNetwork(id, name string) map[string]any {
	return map[string]any{"id": id, "name": name, "host": "irc." + strings.ToLower(name) + ".example", "port": 6697, "ssl": true, "nickname": "me", "autoConnect": true, "hasPassword": true,
		"state": map[string]any{"status": "connected", "nickname": "me"}}
}

func (f *injectedFake) emit(name string, data map[string]any) {
	encoded, _ := json.Marshal(data)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.events {
		c <- "event: " + name + "\ndata: " + string(encoded) + "\n\n"
	}
}

func (f *injectedFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	reply := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Remaining", "100")
		w.Header().Set("X-RateLimit-Reset", "60")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if path == "/events" {
		c := make(chan string, 16)
		f.mu.Lock()
		f.events = append(f.events, c)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: ready\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		for {
			select {
			case block := <-c:
				_, _ = io.WriteString(w, block)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	defer f.mu.Unlock()
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if r.Method != http.MethodGet && parts[0] == "networks" {
		f.calls = append(f.calls, r.Method+" "+path)
		f.bodies = append(f.bodies, body)
		if f.forbid {
			reply(403, map[string]any{"error": "no", "code": "insufficient_scope"})
			return
		}
	}
	at := func() int {
		return slices.IndexFunc(f.nets, func(n map[string]any) bool { return n["id"] == parts[1] })
	}
	switch {
	case path == "/me":
		reply(200, map[string]any{"username": "account", "token": map[string]any{"scopes": f.scopes}})
	case path == "/networks" && r.Method == http.MethodGet:
		reply(200, map[string]any{"networks": f.nets})
	case path == "/networks":
		n := fakeNetwork("3", body["name"].(string))
		f.nets = append(f.nets, n)
		reply(201, map[string]any{"ok": body["host"] != "down.example", "network": n, "connectError": "DNS failed"})
	case len(parts) == 2 && r.Method == http.MethodPatch:
		n := f.nets[at()]
		for k, v := range body {
			n[k] = v
		}
		reply(200, map[string]any{"ok": true, "network": n})
	case len(parts) == 2 && r.Method == http.MethodDelete:
		i := at()
		f.nets = slices.Delete(f.nets, i, i+1)
		reply(200, map[string]any{"ok": true})
	case len(parts) == 2:
		if i := at(); i >= 0 {
			reply(200, f.nets[i])
			return
		}
		reply(404, map[string]any{"code": "not_found"})
	case len(parts) == 3 && parts[2] == "channels":
		reply(200, map[string]any{"channels": []any{map[string]any{"name": "#go" + parts[1]}}})
	case len(parts) == 3 && parts[2] == "buffers":
		reply(200, map[string]any{"channels": []string{}, "queries": []string{}})
	case len(parts) == 3 && parts[2] == "messages":
		reply(200, map[string]any{"messages": []any{}, "nextBefore": nil})
	case len(parts) == 3 && parts[2] == "read-state":
		reply(200, map[string]any{"readState": []any{}})
	case len(parts) == 3 && parts[2] == "members":
		reply(200, map[string]any{"members": []any{}})
	default:
		reply(200, map[string]any{"ok": true})
	}
}

// locked waits for ok, which runs with the Manager lock held.
func locked(t *testing.T, m *Manager, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		m.Lock()
		done := ok()
		m.Unlock()
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for " + what)
		}
	}
}

func connectInjected(t *testing.T, scopes ...string) (*Manager, *Network, *injectedFake) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	f := &injectedFake{scopes: scopes, nets: []map[string]any{fakeNetwork("1", "Libera"), fakeNetwork("2", "OFTC")}}
	srv := httptest.NewServer(f)
	m := NewManager()
	m.Lock()
	n := m.Connect(core.Profile{ID: "i1", Name: "Injected", Backend: "injected-api", Address: strings.TrimPrefix(srv.URL, "http://"), DisableTLS: true, Nick: "me"}, "inj_pat_test", "")
	m.Unlock()
	t.Cleanup(func() {
		m.Lock()
		n.Disconnect()
		m.Unlock()
		srv.CloseClientConnections()
		srv.Close()
	})
	locked(t, m, "both networks", func() bool {
		a, b := m.Network("i1/relay/irc:Libera"), m.Network("i1/relay/irc:OFTC")
		if a == nil || b == nil {
			return false
		}
		_, ok := a.InjectedID()
		_, ok2 := b.InjectedID()
		return ok && ok2 && a.State.Roster != nil && slices.Contains(a.AllBuffers(), "#go1")
	})
	locked(t, m, "event stream", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.events) > 0 })
	return m, n, f
}

// run starts a change under the lock and waits for its outcome.
func run(t *testing.T, m *Manager, start func(done func(error))) error {
	t.Helper()
	result := make(chan error, 1)
	m.Lock()
	start(func(err error) { result <- err })
	m.Unlock()
	select {
	case err := <-result:
		return err
	case <-time.After(20 * time.Second):
		t.Fatal("no answer")
		return nil
	}
}

func TestInjectedNetworkManagement(t *testing.T) {
	m, n, f := connectInjected(t, "read", "send", "manage")
	m.Lock()
	if !n.HasInjectedNetworks() || !n.CanManageInjected() {
		t.Fatal("not manageable")
	}
	m.Unlock()
	if err := run(t, m, n.RefreshInjected); err != nil {
		t.Fatal(err)
	}
	m.Lock()
	list := n.InjectedNetworks()
	if !list.Loaded || len(list.Networks) != 2 || list.Networks[0].Child != m.Network("i1/relay/irc:Libera") || !list.Networks[0].HasPassword {
		t.Fatalf("list: %+v", list)
	}
	m.Unlock()

	// State follows the event stream without reading the list again.
	f.emit("connection-state", map[string]any{"serverId": "1", "status": "disconnected", "error": "ping timeout"})
	locked(t, m, "disconnected state", func() bool {
		x, _ := n.InjectedNetwork("1")
		return x.State.Status == "disconnected" && x.State.LastError == "ping timeout" && x.Child.UpstreamState == "disconnected"
	})
	f.emit("connection-state", map[string]any{"serverId": "1", "status": "connected"})
	locked(t, m, "connected state", func() bool {
		x, _ := n.InjectedNetwork("1")
		return x.State.Status == "connected" && x.State.LastError == ""
	})

	// A rename moves the group, and leaves none behind.
	m.Lock()
	x, _ := n.InjectedNetwork("1")
	m.Unlock()
	edit := x.Network
	edit.Name = "Freenode"
	if err := run(t, m, func(done func(error)) { n.SaveInjected(edit, done) }); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	if len(f.bodies) != 1 || len(f.bodies[0]) != 1 || f.bodies[0]["name"] != "Freenode" {
		t.Errorf("patch: %v", f.bodies)
	}
	f.mu.Unlock()
	locked(t, m, "renamed group", func() bool {
		g := m.Network("i1/relay/irc:Freenode")
		if g == nil || m.Network("i1/relay/irc:Libera") != nil || !slices.Contains(g.AllBuffers(), "#go1") {
			return false
		}
		id, _ := g.InjectedID()
		x, _ := n.InjectedNetwork("1")
		return id == "1" && x.Name == "Freenode" && x.Child == g
	})

	// A new network appears as a group.
	if err := run(t, m, func(done func(error)) {
		n.SaveInjected(injected.Network{Name: "Rizon", Host: "irc.rizon.example", Port: 6697, Nickname: "me"}, done)
	}); err != nil {
		t.Fatal(err)
	}
	locked(t, m, "new group", func() bool {
		x, ok := n.InjectedNetwork("3")
		return ok && x.Child != nil && x.Child == m.Network("i1/relay/irc:Rizon") && slices.Contains(x.Child.AllBuffers(), "#go3")
	})

	for _, action := range []NetworkAction{NetworkConnect, NetworkDisconnect, NetworkReconnect} {
		if err := run(t, m, func(done func(error)) { n.ControlInjected("2", action, done) }); err != nil {
			t.Fatal(action, err)
		}
	}

	// A removed network takes its group along, and its name can come back.
	if err := run(t, m, func(done func(error)) { n.RemoveInjected("3", done) }); err != nil {
		t.Fatal(err)
	}
	locked(t, m, "removed group", func() bool {
		_, listed := n.InjectedNetwork("3")
		return !listed && m.Network("i1/relay/irc:Rizon") == nil
	})
	err := run(t, m, func(done func(error)) {
		n.SaveInjected(injected.Network{Name: "Rizon", Host: "down.example", Port: 6697, Nickname: "me"}, done)
	})
	var saved *injected.ConnectError
	if !errors.As(err, &saved) {
		t.Fatalf("saved but failed: %v", err)
	}
	locked(t, m, "group again", func() bool { return m.Network("i1/relay/irc:Rizon") != nil })

	f.mu.Lock()
	want := []string{"PATCH /networks/1", "POST /networks", "POST /networks/2/connect", "POST /networks/2/disconnect", "POST /networks/2/reconnect", "DELETE /networks/3", "POST /networks"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls: %v", f.calls)
	}
	f.forbid = true
	f.mu.Unlock()
	err = run(t, m, func(done func(error)) { n.ControlInjected("2", NetworkConnect, done) })
	if err == nil || !strings.Contains(err.Error(), "manage scope") {
		t.Errorf("refusal: %v", err)
	}
	m.Lock()
	defer m.Unlock()
	if !strings.Contains(entries(n, "Server"), "could not connect OFTC: your Injected API token needs the manage scope") {
		t.Errorf("Server buffer: %q", entries(n, "Server"))
	}
}

func TestInjectedWithoutManageScope(t *testing.T) {
	m, n, f := connectInjected(t, "read")
	m.Lock()
	if n.CanManageInjected() {
		t.Error("a read token can manage")
	}
	m.Unlock()
	if err := run(t, m, n.RefreshInjected); err != nil {
		t.Fatal(err)
	}
	err := run(t, m, func(done func(error)) { n.RemoveInjected("1", done) })
	if err == nil || !strings.Contains(err.Error(), "manage scope") {
		t.Errorf("remove: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 0 {
		t.Errorf("sent without the scope: %v", f.calls)
	}
	m.Lock()
	n.Disconnect()
	if n.HasInjectedNetworks() || m.Network("i1/relay/irc:Libera").HasInjectedNetworks() {
		t.Error("manageable while offline")
	}
	m.Unlock()
}
