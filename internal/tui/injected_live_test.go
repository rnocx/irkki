package tui

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/backend"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rivo/tview"
	"golang.org/x/net/websocket"
)

// A real Injected client talking to a fake server, with every event it emits
// fed through the terminal UI exactly as network.go does.
func TestInjectedLiveMentionReachesBufferList(t *testing.T) {
	now := time.Now().UnixMilli()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/servers", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"id":"net","name":"Libera","nickname":"alice"}]`))
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"username":"alice"}`)) })
	mux.Handle("/socket.io/", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		ws.SetDeadline(time.Now().Add(8 * time.Second))
		websocket.Message.Send(ws, `0{"sid":"live","pingInterval":25000,"pingTimeout":20000}`)
		var raw string
		if websocket.Message.Receive(ws, &raw) != nil {
			return
		}
		websocket.Message.Send(ws, "40{}")
		for websocket.Message.Receive(ws, &raw) == nil {
			if !strings.HasPrefix(raw, "42") {
				continue
			}
			var id int
			var name string
			fmt.Sscanf(raw, "42%d[%q", &id, &name)
			switch {
			case strings.Contains(raw, "sync:get"):
				var n int
				fmt.Sscanf(raw, "42%d", &n)
				websocket.Message.Send(ws, fmt.Sprintf(`43%d[{"lastseen":{}}]`, n))
				for _, frame := range []string{
					`42["irc:event:connection-state",{"serverId":"net","status":"connected","nickname":"alice"}]`,
					`42["irc:event:channels-sync",{"serverId":"net","channels":["#dev","#other"],"users":{},"topics":{}}]`,
				} {
					websocket.Message.Send(ws, frame)
				}
				time.Sleep(900 * time.Millisecond)
				websocket.Message.Send(ws, fmt.Sprintf(`42["irc:event:message",{"serverId":"net","channel":"#dev","nick":"bob","message":"hey alice, look","timestamp":%d}]`, now))
			case strings.Contains(raw, "history:get"):
				var n int
				fmt.Sscanf(raw, "42%d", &n)
				websocket.Message.Send(ws, fmt.Sprintf(`43%d[{"messages":[]}]`, n))
			}
		}
	}))
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	client, err := backend.Connect(ctx, "injected", relay.Config{URL: strings.TrimPrefix(server.URL, "https://"), Password: "tok", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	a, n := workflowFixture(t)
	n.profile.Backend = "injected"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	a.selected = selection{n, "Server"}
	events := make(chan relay.Event, 128)
	go client.Run(events)
	deadline := time.After(4 * time.Second)
	var log []string
	var settle <-chan time.Time
	visited := false
	for {
		select {
		case <-settle:
			b := n.state.Buffer("injected.net.#dev")
			var labels []string
			a.tree.GetRoot().Walk(func(node, _ *tview.TreeNode) bool { labels = append(labels, node.GetText()); return true })
			if b.Unread == 0 || b.Highlights == 0 {
				t.Fatal("count lost after later events", b.Unread, b.Highlights, strings.Join(log, " "))
			}
			if !strings.Contains(strings.Join(labels, "|"), "(1) !") {
				t.Fatal("no badge in tree", labels)
			}
			return
		case e := <-events:
			if e.Err != nil {
				t.Fatal(e.Err)
			}
			log = append(log, e.Response.Type+"/"+e.Response.Event)
			a.relayEvent(n, e.Response)
			a.render()
			if _, ok := n.remote["injected.net.#dev"]; ok && !visited {
				// The user already looked at the channel, then went elsewhere.
				visited = true
				a.selectBuffer(selection{n, "injected.net.#dev"})
				a.selectBuffer(selection{n, "Server"})
			}
			if b := n.state.Buffer("injected.net.#dev"); b.Unread > 0 && settle == nil {
				settle = time.After(700 * time.Millisecond)
			}
		case <-deadline:
			var seen []string
			for _, b := range n.state.Buffers {
				seen = append(seen, fmt.Sprintf("%s unread=%d hl=%d entries=%d", b.Name, b.Unread, b.Highlights, len(b.Entries)))
			}
			t.Fatal("mention never counted\nevents: ", strings.Join(log, " "), "\nbuffers: ", strings.Join(seen, "; "))
		}
	}
}
