package injected

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIAuthFailureDoesNotExposeTokenAndRejectsBadEndpoints(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401); w.Write([]byte("token-canary")) }))
	defer server.Close()
	_, err := ConnectAPI(context.Background(), relay.Config{URL: strings.TrimPrefix(server.URL, "https://"), Password: "token-canary", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	var auth *irc.AuthError
	if !errors.As(err, &auth) || strings.Contains(err.Error(), "token-canary") {
		t.Fatal(err)
	}
	if _, err := ConnectAPI(context.Background(), relay.Config{URL: "example.com:80", Password: "token-canary"}); err == nil {
		t.Fatal("sent a token over plaintext port 80")
	}
	for _, address := range []string{"evil/%:443", "x:bad", "x:0", "ftp://x", "https://x/other", "https://user@x", "x:443?token=1"} {
		if _, err := ConnectAPI(context.Background(), relay.Config{URL: address, Password: "token-canary"}); err == nil {
			t.Fatal("invalid endpoint accepted")
		}
	}
}

func TestOwnEchoCoalescingPreservesRepeatedSends(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &Client{ctx: ctx, done: make(chan struct{}), events: make(chan relay.Event, 16), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{"s": json.RawMessage(`{"name":"Network"}`)}, nicks: map[string]string{"s": "alice"}, lastseen: map[string]int64{}}
	b := c.open("s", "#go")
	value := func(at int64, local bool) map[string]json.RawMessage {
		raw, _ := json.Marshal(map[string]any{"nick": "alice", "message": "same message", "timestamp": at, "irkkiLocalEcho": local})
		var v map[string]json.RawMessage
		json.Unmarshal(raw, &v)
		return v
	}
	if _, ok := c.line(b, value(1700000000000, true), false); !ok {
		t.Fatal("first send missing")
	}
	if _, ok := c.line(b, value(1700000000100, false), false); ok {
		t.Fatal("server echo duplicated")
	}
	if _, ok := c.line(b, value(1700000001000, true), false); !ok {
		t.Fatal("second acknowledged send collapsed")
	}
	if len(b.wire.Lines) != 2 {
		t.Fatal("wrong message count")
	}
}

func TestBufferIDsStableAcrossDiscoveryOrder(t *testing.T) {
	makeClient := func() *Client {
		return &Client{ctx: context.Background(), done: make(chan struct{}), events: make(chan relay.Event, 16), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{"a": json.RawMessage(`{"name":"Libera"}`), "b": json.RawMessage(`{"name":"OFTC"}`)}, nicks: map[string]string{}, lastseen: map[string]int64{}}
	}
	first, second := makeClient(), makeClient()
	a1 := first.open("a", "#dev")
	b1 := first.open("b", "#dev")
	b2 := second.open("b", "#dev")
	a2 := second.open("a", "#dev")
	if a1.wire.ID != a2.wire.ID || b1.wire.ID != b2.wire.ID || a1.wire.ID == b1.wire.ID {
		t.Fatal("unstable or merged network buffer IDs")
	}
}

func TestEventTagMapsHistoryTypes(t *testing.T) {
	for kind, want := range map[string]string{"join": "irc_join", "PART": "irc_part", "quit": "irc_quit", "mode": "irc_mode", "privmsg": ""} {
		if got := eventTag(kind); got != want {
			t.Fatal(kind, got)
		}
	}
}

func TestNormalizeAddressAcceptsAPIURLs(t *testing.T) {
	for in, want := range map[string]string{
		"injected-irc.com:443":             "injected-irc.com:443",
		"injected-irc.com":                 "injected-irc.com:443",
		" https://injected-irc.com ":       "injected-irc.com:443",
		"https://injected-irc.com/":        "injected-irc.com:443",
		"https://injected-irc.com/api/v1":  "injected-irc.com:443",
		"https://injected-irc.com/api/v1/": "injected-irc.com:443",
		"http://injected-irc.com/api/v1":   "injected-irc.com:443",
		"[::1]:8443":                       "[::1]:8443",
	} {
		if got, err := NormalizeAddress(in, false); err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
}
