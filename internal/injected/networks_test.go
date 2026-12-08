package injected

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNetworkManagerUsesInjectedServerAPI(t *testing.T) {
	var methods []string
	client := &apiClient{
		base:  "https://injected.example",
		token: "token-canary",
		httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			methods = append(methods, r.Method+" "+r.URL.Path)
			if got := r.Header.Get("Authorization"); got != "Bearer token-canary" {
				t.Fatalf("authorization = %q", got)
			}
			if r.Method == http.MethodGet {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"networks":[{"id":"one","name":"Libera","host":"irc.libera.chat","port":6697,"nickname":"me"}]} `)), Header: make(http.Header)}, nil
			}
			return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		})},
	}
	c := newAPITestClient(client)
	networks, err := c.ListNetworks(context.Background())
	if err != nil || len(networks) != 1 || networks[0].ID != "one" {
		t.Fatalf("ListNetworks() = %#v, %v", networks, err)
	}
	if err := c.SaveNetwork(context.Background(), Network{ID: "one", Host: "irc.libera.chat", Port: 6697, Nickname: "me"}); err != nil {
		t.Fatalf("SaveNetwork() = %v", err)
	}
	if err := c.DeleteNetwork(context.Background(), "one"); err != nil {
		t.Fatalf("DeleteNetwork() = %v", err)
	}
	want := []string{"GET /api/v1/networks", "PATCH /api/v1/networks/one", "DELETE /api/v1/networks/one"}
	if strings.Join(methods, "|") != strings.Join(want, "|") {
		t.Fatalf("methods = %v, want %v", methods, want)
	}
}

func TestNetworkManagerCreatesAndControlsNetworksThroughV1API(t *testing.T) {
	var methods []string
	c := newAPITestClient(&apiClient{
		base: "https://injected.example", token: "token-canary",
		httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			methods = append(methods, r.Method+" "+r.URL.Path)
			return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		})},
	})
	if err := c.SaveNetwork(context.Background(), Network{Host: "irc.example", Port: 6697, Nickname: "me"}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []func(context.Context, string) error{c.ConnectNetwork, c.DisconnectNetwork, c.ReconnectNetwork} {
		if err := action(context.Background(), "one"); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"POST /api/v1/networks", "POST /api/v1/networks/one/connect", "POST /api/v1/networks/one/disconnect", "POST /api/v1/networks/one/reconnect"}
	if strings.Join(methods, "|") != strings.Join(want, "|") {
		t.Fatalf("methods = %v, want %v", methods, want)
	}
}

func TestNetworkManagerValidatesNetworkBeforeSending(t *testing.T) {
	c := newAPITestClient(&apiClient{httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("request should not be sent")
		return nil, nil
	})}})
	if err := c.SaveNetwork(context.Background(), Network{ID: "bad/id", Host: "irc.example", Port: 6697, Nickname: "me"}); err == nil {
		t.Fatal("invalid ID accepted")
	}
	if err := c.SaveNetwork(context.Background(), Network{ID: "one", Host: "irc.example", Port: 0, Nickname: "me"}); err == nil {
		t.Fatal("invalid port accepted")
	}
}

func TestAPITypingUsesRawIRCv3Tag(t *testing.T) {
	var body map[string]string
	c := &Client{
		ctx: context.Background(),
		api: &apiClient{
			base:  "https://injected.example",
			token: "token-canary",
			httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
			})},
		},
	}
	if err := c.apiTyping("network", "#irkki", "active"); err != nil {
		t.Fatal(err)
	}
	if body["line"] != "@+typing=active TAGMSG #irkki" {
		t.Fatalf("raw typing line = %q", body["line"])
	}
}

func TestNetworkEditPreservesRedactedFields(t *testing.T) {
	var patch map[string]any
	c := newAPITestClient(&apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"networks":[{"id":"net","name":"Before","host":"irc.example","port":6697,"ssl":true,"nickname":"me","saslUsername":"me","hasPassword":true,"hasSaslPassword":true,"performCommandCount":2,"autoJoinChannels":["#go"]}]}`)), Header: make(http.Header)}, nil
		}
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})}})
	networks, err := c.ListNetworks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	n := networks[0]
	n.Name = "After"
	if err := c.SaveNetwork(t.Context(), n); err != nil {
		t.Fatal(err)
	}
	if len(patch) != 1 || patch["name"] != "After" {
		t.Fatalf("unrelated edit changed hidden or unchanged fields: %#v", patch)
	}
	n.Host = "new.example"
	n.SASLPassword = "replacement-secret"
	if err := c.SaveNetwork(t.Context(), n); err != nil {
		t.Fatal(err)
	}
	if patch["saslUsername"] != "me" || patch["saslPassword"] != "replacement-secret" {
		t.Fatalf("replacement SASL login incomplete: %#v", patch)
	}
	n.PerformCommands = []string{}
	if err := c.SaveNetwork(t.Context(), n); err != nil {
		t.Fatal(err)
	}
	if commands, ok := patch["performCommands"].([]any); !ok || len(commands) != 0 {
		t.Fatalf("explicit clear omitted: %#v", patch)
	}
}

func TestNetworkCreateRegistersLiveEventsAndReportsConnectFailure(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		wantError  bool
	}{
		{"connected", `{"ok":true,"network":{"id":"new","name":"New","host":"irc.example","port":6697,"nickname":"alice"}}`, false},
		{"saved but failed", `{"ok":false,"connectError":"DNS failed","network":{"id":"new","name":"New","host":"irc.example","port":6697,"nickname":"alice"}}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := statusClient()
			c.api = &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 201, Body: io.NopCloser(strings.NewReader(tt.body)), Header: make(http.Header)}, nil
			})}}
			err := c.SaveNetwork(t.Context(), Network{Host: "irc.example", Port: 6697, Nickname: "alice"})
			if (err != nil) != tt.wantError {
				t.Fatalf("SaveNetwork: %v", err)
			}
			c.handle("irc:event:message", json.RawMessage(`{"serverId":"new","nick":"bob","channel":"#go","message":"hello","timestamp":1000}`))
			if _, ok := c.keys["new\x00#go"]; !ok {
				t.Fatal("new network's events were discarded")
			}
			if err := c.DeleteNetwork(t.Context(), "new"); err != nil {
				t.Fatal(err)
			}
			if _, ok := c.servers["new"]; ok {
				t.Fatal("deleted network retained")
			}
			for _, b := range c.buffers {
				if b.server == "new" {
					t.Fatal("deleted network's buffer retained")
				}
			}
		})
	}
}

// newAPITestClient builds a client the way ConnectAPI does, with its maps ready.
func newAPITestClient(api *apiClient) *Client {
	return &Client{api: api, ctx: context.Background(), done: make(chan struct{}), events: make(chan relay.Event, 64), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{}, nicks: map[string]string{}, lastseen: map[string]int64{}}
}
