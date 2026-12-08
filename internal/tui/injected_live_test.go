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
)

// A real Injected client talking to a fake server, with every event it emits
// fed through the terminal UI exactly as network.go does.
func TestInjectedLiveMentionReachesBufferList(t *testing.T) {
	now := time.Now().UnixMilli()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/me", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"1","username":"alice","token":{"scopes":["read","send","manage"]}}`))
	})
	mux.HandleFunc("/api/v1/networks", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"networks":[{"id":"net","name":"Libera","nickname":"alice","state":{"status":"connected","nickname":"alice"}}]}`))
	})
	mux.HandleFunc("/api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: ready\ndata: {}\n\n")
		fmt.Fprint(w, "event: channels-sync\ndata: {\"serverId\":\"net\",\"channels\":[\"#dev\",\"#other\"],\"users\":{},\"topics\":{}}\n\n")
		w.(http.Flusher).Flush()
		time.Sleep(900 * time.Millisecond)
		fmt.Fprintf(w, "event: message\ndata: {\"serverId\":\"net\",\"channel\":\"#dev\",\"nick\":\"bob\",\"message\":\"hey alice, look\",\"timestamp\":%d}\n\n", now)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("/api/v1/networks/net/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/read-state"):
			w.Write([]byte(`{"readState":[]}`))
		case strings.HasSuffix(r.URL.Path, "/channels"):
			w.Write([]byte(`{"channels":[{"name":"#dev"},{"name":"#other"}]}`))
		case strings.HasSuffix(r.URL.Path, "/members"):
			w.Write([]byte(`{"members":[]}`))
		case strings.HasSuffix(r.URL.Path, "/buffers"):
			w.Write([]byte(`{"channels":["#dev","#other"],"queries":[]}`))
		default:
			w.Write([]byte(`{"messages":[],"nextBefore":null}`))
		}
	})
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := backend.Connect(ctx, "injected-api", relay.Config{URL: strings.TrimPrefix(server.URL, "https://"), Password: "tok", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	a, n := workflowFixture(t)
	n.profile.Backend = "injected-api"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	a.selected = selection{n, "Server"}
	events := make(chan relay.Event, 128)
	go client.Run(events)
	deadline := time.After(10 * time.Second)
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
