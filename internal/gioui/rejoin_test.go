//go:build cgo && !ci

package gioui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// The account is in #blcknd, joined from the website after it was left here,
// so /join gets no join event back.
func TestJoinShowsAHeldInjectedChannel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "100")
		w.Header().Set("X-RateLimit-Reset", "60")
		reply := func(s string) { _, _ = io.WriteString(w, s) }
		switch path := strings.TrimPrefix(r.URL.Path, "/api/v1"); {
		case path == "/events":
			w.Header().Set("Content-Type", "text/event-stream")
			reply("event: ready\ndata: {}\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case path == "/me":
			reply(`{"username":"acct","token":{"scopes":["read","send"]}}`)
		case path == "/networks":
			reply(`{"networks":[{"id":"1","name":"Net","nickname":"me","state":{"status":"connected","nickname":"me"}}]}`)
		case strings.HasSuffix(path, "/join"):
			var body struct{ Channel string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Channel == "#refused" {
				w.WriteHeader(http.StatusBadGateway)
			}
			reply(`{}`)
		case strings.HasSuffix(path, "/channels"):
			reply(`{"channels":[{"name":"#blcknd"},{"name":"#other"}]}`)
		default:
			reply(`{}`)
		}
	}))
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	p := core.Profile{ID: "i1", Name: "Injected", Backend: "injected-api", Address: strings.TrimPrefix(srv.URL, "http://"), DisableTLS: true, Nick: "me"}
	p.SetBufferSettings("relay:id:1", core.BufferSettings{Closed: map[string]bool{"#blcknd": true}})
	a.mgr.Lock()
	a.mgr.Connect(p, "inj_pat_test", "")
	a.mgr.Unlock()
	t.Cleanup(func() {
		a.mgr.Shutdown()
		srv.CloseClientConnections()
		srv.Close()
	})
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		a.mgr.Lock()
		g := a.mgr.Network("i1/relay/id:1")
		ready := g != nil && slices.Contains(g.Buffers(), "#other")
		a.mgr.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no channels")
		}
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	g := a.netOf(a.mgr.Network("i1/relay/id:1"))
	for _, typed := range []string{"/join #blcknd", "/join #OTHER"} {
		a.selectBuffer(g, "Server")
		a.submit(typed)
		want := strings.ToLower(strings.Fields(typed)[1])
		if a.sel.net != g || a.sel.name != want || !slices.Contains(g.Buffers(), want) || g.JoinFocus != "" {
			t.Errorf("%s: at %q, shown %v, JoinFocus %q", typed, a.sel.name, g.Buffers(), g.JoinFocus)
		}
	}
	a.selectBuffer(g, "Server")
	a.submit("/join #refused")
	a.mgr.Unlock()
	defer a.mgr.Lock() // for the deferred Unlock
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		a.mgr.Lock()
		focus := g.JoinFocus
		a.mgr.Unlock()
		if focus == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("JoinFocus stayed %q", focus)
		}
	}
}
