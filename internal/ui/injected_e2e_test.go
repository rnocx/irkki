//go:build !race

// Fyne's test driver runs UI callbacks on the calling goroutine, so this
// end-to-end test races by construction under -race; run it without the detector.

package ui

import (
	"context"
	"fmt"
	"fyne.io/fyne/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
	"golang.org/x/net/websocket"
)

// The desktop view against a real Injected client and a fake server: read a
// channel, then receive one new message. The badge must say 1, not old+1.
func TestInjectedReadThenNewMessageCountsOne(t *testing.T) {
	old := time.Now().Add(-time.Hour).UnixMilli()
	var mu sync.Mutex
	var conn *websocket.Conn
	var setPayloads []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/servers", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"id":"net","name":"Libera","nickname":"alex"}]`))
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"username":"alex"}`)) })
	mux.Handle("/socket.io/", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		ws.SetDeadline(time.Now().Add(20 * time.Second))
		websocket.Message.Send(ws, `0{"sid":"live","pingInterval":25000,"pingTimeout":20000}`)
		var raw string
		if websocket.Message.Receive(ws, &raw) != nil {
			return
		}
		websocket.Message.Send(ws, "40{}")
		mu.Lock()
		conn = ws
		mu.Unlock()
		for websocket.Message.Receive(ws, &raw) == nil {
			if !strings.HasPrefix(raw, "42") {
				continue
			}
			var n int
			fmt.Sscanf(raw, "42%d", &n)
			switch {
			case strings.Contains(raw, "sync:get"):
				websocket.Message.Send(ws, fmt.Sprintf(`43%d[{"lastseen":{}}]`, n))
				websocket.Message.Send(ws, `42["irc:event:connection-state",{"serverId":"net","status":"connected","nickname":"alex"}]`)
				websocket.Message.Send(ws, `42["irc:event:channels-sync",{"serverId":"net","channels":["#dev"],"users":{},"topics":{}}]`)
			case strings.Contains(raw, "history:get"):
				msgs := ""
				for i := 0; i < 3; i++ {
					if i > 0 {
						msgs += ","
					}
					msgs += fmt.Sprintf(`{"nick":"bob","text":"old %d","type":"privmsg","timestamp":%d}`, i, old+int64(i)*1000)
				}
				websocket.Message.Send(ws, fmt.Sprintf(`43%d[{"messages":[%s]}]`, n, msgs))
			case strings.Contains(raw, "sync:set"):
				mu.Lock()
				setPayloads = append(setPayloads, raw)
				mu.Unlock()
				websocket.Message.Send(ws, fmt.Sprintf(`43%d[{}]`, n))
			}
		}
	}))
	server := httptest.NewTLSServer(mux)
	defer server.Close()

	v := featureView(t)
	v.profile.Backend = "injected"
	v.ready = false
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	v.connectionContext = ctx
	v.dialRelay(ctx, v.generation, v.sessionID, relay.Config{URL: strings.TrimPrefix(server.URL, "https://"), Password: "tok", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})

	var target string
	onUI := func(f func()) { fyne.DoAndWait(f) }
	waitFor := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			done := false
			onUI(func() { done = cond() })
			if done {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("timed out waiting for", what)
	}
	waitFor("channel buffer with history", func() bool {
		for name, lines := range v.history {
			if strings.HasPrefix(name, "#dev") && len(lines) >= 3 {
				target = name
				return true
			}
		}
		return false
	})
	var first int
	onUI(func() {
		first = v.counts.Unread(target)
		v.selectBuffer(target)    // the user reads it
		v.selectBuffer("#design") // and goes elsewhere
	})
	waitFor("read position to reach the server", func() bool { mu.Lock(); defer mu.Unlock(); return len(setPayloads) > 0 })
	time.Sleep(300 * time.Millisecond)
	var got int
	onUI(func() { got = v.counts.Unread(target) })
	if got != 0 {
		t.Fatal("read channel still shows", got, "(was", first, ")")
	}
	mu.Lock()
	ws := conn
	mu.Unlock()
	websocket.Message.Send(ws, fmt.Sprintf(`42["irc:event:message",{"serverId":"net","channel":"#dev","nick":"bob","message":"alex: hello","timestamp":%d}]`, time.Now().UnixMilli()))
	waitFor("new message", func() bool { return v.counts.Unread(target) > 0 })
	time.Sleep(500 * time.Millisecond)
	onUI(func() { got = v.counts.Unread(target) })
	if got != 1 {
		t.Fatal("after one new message the badge shows", got, "(it showed", first, "before reading)")
	}
}
