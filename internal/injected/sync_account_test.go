package injected

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"github.com/rnocx/irkki/internal/relay"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func mockAccountClient(reply func(*http.Request) string) *Client {
	c := statusClient()
	c.api = &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(reply(r)))}, nil
	})}}
	return c
}

func TestInjectedReadMarkerAuthority(t *testing.T) {
	for _, tc := range []struct {
		name, reply      string
		concurrent, want int64
	}{
		{"clamped", `{"lastReadTimestamp":1200}`, 0, 1200},
		{"other device", `{"lastReadTimestamp":2400}`, 0, 2400},
		{"missing", `{"ok":true}`, 0, 2000},
		{"event during request", `{"lastReadTimestamp":1200}`, 3000, 3000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var c *Client
			c = mockAccountClient(func(r *http.Request) string {
				if tc.concurrent > 0 {
					c.mu.Lock()
					c.handle("irc:event:read-state", mustJSON(map[string]any{"serverId": "net", "target": "#GO", "lastReadTimestamp": tc.concurrent}))
					c.mu.Unlock()
				}
				return tc.reply
			})
			b := c.open("net", "#go")
			b.latest = 2000
			if err := c.apiReadAt(b.wire.ID, time.Time{}); err != nil {
				t.Fatal(err)
			}
			if got := c.lastseen["net:#go"]; got != tc.want {
				t.Fatalf("marker %d, want %d", got, tc.want)
			}
		})
	}
}

func TestInjectedUnmarkedHistoryAndRecovery(t *testing.T) {
	for _, count := range []bool{false, true} {
		c := mockAccountClient(func(r *http.Request) string {
			if strings.HasSuffix(r.URL.Path, "/read-state") {
				return `{"readState":[]}`
			}
			return `{"messages":[{"type":"privmsg","timestamp":1000,"text":"hello","nick":"bob"}]}`
		})
		c.api.countUnmarked = count
		c.readPending = map[string]bool{"net": true}
		if !c.apiReadState("net") || c.readPending["net"] {
			t.Fatal("read markers still pending")
		}
		b := c.open("net", "#go")
		if _, err := c.apiHistory(b.wire.ID, 100); err != nil {
			t.Fatal(err)
		}
		if (b.floor == 0) != count || slices.Contains(b.wire.Lines[0].Tags, "unread") != count {
			t.Fatalf("count=%v floor=%d tags=%v", count, b.floor, b.wire.Lines[0].Tags)
		}
	}
}

func TestInjectedChannelMetadata(t *testing.T) {
	c := statusClient()
	list, ok := namedList(json.RawMessage(`[{"name":"#go","topic":"Welcome","topicSetBy":"alice","modes":"+ntk private"}]`))
	if !ok {
		t.Fatal("channels")
	}
	id, _ := c.apiOpen("net", list[0])
	b := c.buffers[id]
	if got := ChannelDetails(b.wire.Local); got != "+ntk · Topic by alice" {
		t.Fatal(got)
	}
	c.handle("irc:event:channel-info", json.RawMessage(`{"serverId":"net","channel":"#go","modes":"+nt"}`))
	c.handle("irc:event:mode", json.RawMessage(`{"serverId":"net","target":"#go","modes":"-t+m"}`))
	if b.wire.Title != "Welcome" || b.wire.Local["channel_modes"] != "+nm" {
		t.Fatal(b.wire)
	}
	c.handle("irc:event:topic", json.RawMessage(`{"serverId":"net","channel":"#go","topic":"New","nick":"bob","timestamp":1000}`))
	if b.wire.Title != "New" || b.wire.Local["topic_by"] != "bob" || b.wire.Local["topic_at"] != "1000" {
		t.Fatal(b.wire)
	}
	c.handle("irc:event:channel-info", json.RawMessage(`{"serverId":"net","channel":"#go","topic":""}`))
	if b.wire.Title != "" || ChannelDetails(b.wire.Local) != "+nm" {
		t.Fatal(b.wire)
	}
}

func TestInjectedAccountAndAdvancedSettings(t *testing.T) {
	var a Account
	if err := json.Unmarshal([]byte(`{"username":"sam","plan":"pro","token":{"name":"Desktop","id":"hidden","scopes":["read","send"],"expiresAt":86400000}}`), &a); err != nil {
		t.Fatal(err)
	}
	summary := a.Summary(time.Unix(0, 0))
	if !strings.Contains(summary, "Expires soon") || strings.Contains(summary, "hidden") || !strings.Contains(summary, "read, send") {
		t.Fatal(summary)
	}
	if got, err := ParseFlood(true, "4", "1500"); err != nil || got != DefaultFlood() {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"", "-1", "zero", "0"} {
		if _, err := ParseFlood(true, bad, "1500"); err == nil {
			t.Fatal(bad)
		}
		if _, err := ParseFlood(true, "4", bad); err == nil {
			t.Fatal(bad)
		}
	}
	c := mockAccountClient(func(*http.Request) string { t.Fatal("attempted to delete managed ZNC"); return "" })
	c.servers["net"] = json.RawMessage(`{"bouncer":true}`)
	if err := c.DeleteNetwork(context.Background(), "net"); !errors.Is(err, ErrManagedZNC) {
		t.Fatal(err)
	}
}

func TestInjectedAccountProbe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	dial := func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			req, err := http.ReadRequest(bufio.NewReader(server))
			if err != nil {
				t.Error(err)
				return
			}
			if req.Method != "GET" || req.URL.RequestURI() != "/api/v1/me" || req.Header.Get("Authorization") != "Bearer test-only" {
				t.Error("wrong account request")
			}
			io.WriteString(server, "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Type: application/json\r\n\r\n"+`{"username":"sam","plan":"pro","token":{"name":"Desktop","scopes":["read"],"expiresAt":null}}`)
		}()
		return client, nil
	}
	api, err := authenticate(ctx, relay.Config{URL: "example.invalid:8000", AllowPlain: true, Password: "test-only", DialContext: dial})
	if err != nil {
		t.Fatal(err)
	}
	c := statusClient()
	c.api = api
	c.setStream(true)
	c.reportSynced()
	summary := c.AccountSummary()
	if c.APIScopeAllowed("send") || !strings.Contains(summary, "No expiry") || !strings.Contains(summary, "Last sync") || strings.Contains(summary, "test-only") {
		t.Fatal(summary)
	}
}
