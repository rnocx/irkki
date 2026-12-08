package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestTypingSupported(t *testing.T) {
	for version, want := range map[string]bool{"0.1.0": false, "0.6.0": false, "0.6.9": false, "0.7.0": true, "0.10.1": true, "1.0.0": true, "": false, "x.y": false} {
		if got := typingSupported(apiNumber(version)); got != want {
			t.Errorf("typingSupported(%q) = %v, want %v", version, got, want)
		}
	}
}

// typingServer is a relay that reports the given API version and records the
// sync and typing bodies it receives.
func typingServer(t *testing.T, version string) (*Client, chan json.RawMessage, chan json.RawMessage, chan Event) {
	t.Helper()
	syncs, typings := make(chan json.RawMessage, 4), make(chan json.RawMessage, 4)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"relay_api_version":"` + version + `"}`))
	})
	mux.Handle("/api", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		initial, e := readInitial(ws)
		if e != nil {
			return
		}
		for _, req := range initial {
			resp := Response{Code: 204, RequestID: req.ID}
			switch req.ID {
			case "version":
				resp = Response{Code: 200, RequestID: req.ID, Type: "version", Body: json.RawMessage(`{"relay_api_version":"` + version + `","relay_api_version_number":` + strconv.Itoa(apiNumber(version)) + `}`)}
			case "snapshot", "hotlist":
				resp = Response{Code: 200, RequestID: req.ID, Type: map[string]string{"snapshot": "buffers", "hotlist": "hotlist"}[req.ID], Body: json.RawMessage(`[]`)}
			case "sync":
				b, _ := json.Marshal(req.Body)
				syncs <- b
			}
			websocket.JSON.Send(ws, resp)
		}
		for {
			var req struct {
				Request string          `json:"request"`
				ID      string          `json:"request_id"`
				Body    json.RawMessage `json:"body"`
			}
			if websocket.JSON.Receive(ws, &req) != nil {
				return
			}
			if req.Request == "POST /api/typing" {
				typings <- req.Body
			}
			websocket.JSON.Send(ws, Response{Code: 204, RequestID: req.ID})
		}
	}))
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	t.Cleanup(cancel)
	client, err := Connect(ctx, Config{URL: strings.Replace(server.URL, "https://", "wss://", 1) + "/api", Password: "secret", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	events := make(chan Event, 16)
	go client.Run(events)
	for i := 0; i < 4; i++ {
		select {
		case e := <-events:
			if e.Err != nil {
				t.Fatal(e.Err)
			}
		case <-ctx.Done():
			t.Fatal("initial synchronization missing")
		}
	}
	return client, syncs, typings, events
}

func TestTypingSentToNewRelay(t *testing.T) {
	c, syncs, typings, _ := typingServer(t, "0.7.0")
	var sync map[string]any
	json.Unmarshal(<-syncs, &sync)
	if sync["typing"] != true {
		t.Fatalf("sync must ask for typing: %v", sync)
	}
	if !c.TypingAvailable() {
		t.Fatal("0.7.0 supports typing")
	}
	if err := c.Typing(7, "active"); err != nil {
		t.Fatal(err)
	}
	var body struct {
		ID    ID     `json:"buffer_id"`
		State string `json:"state"`
	}
	json.Unmarshal(<-typings, &body)
	if body.ID != 7 || body.State != "active" {
		t.Fatalf("typing body: %+v", body)
	}
	if c.Typing(7, "bogus") == nil || c.Typing(0, "active") == nil {
		t.Fatal("invalid typing must be rejected")
	}
}

func TestTypingSkippedOnOldRelay(t *testing.T) {
	c, _, typings, _ := typingServer(t, "0.6.0")
	if c.TypingAvailable() {
		t.Fatal("0.6.0 has no typing")
	}
	if err := c.Typing(7, "active"); err != nil {
		t.Fatal(err)
	}
	select {
	case b := <-typings:
		t.Fatalf("old relay got a typing request: %s", b)
	case <-time.After(150 * time.Millisecond):
	}
}
