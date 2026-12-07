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

func closeClient(t *testing.T, requests *[]string) *Client {
	c := &Client{
		ctx: context.Background(), events: make(chan relay.Event, 16), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{},
		servers: map[string]json.RawMessage{"net": json.RawMessage(`{"name":"Libera"}`)},
		nicks:   map[string]string{"net": "alice"}, lastseen: map[string]int64{},
		apiOnly: true,
	}
	c.api = &apiClient{base: "https://injected.example", token: "token", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		*requests = append(*requests, r.Method+" "+r.URL.Path)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
	})}}
	return c
}

func TestAPIClosingAPrivateConversationJustRemovesIt(t *testing.T) {
	var requests []string
	c := closeClient(t, &requests)
	b := c.open("net", "bob")
	b.wire.Local["type"] = "private"
	if err := c.Input(b.wire.ID, "/buffer close"); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.buffers[b.wire.ID]; ok {
		t.Error("the conversation is still open")
	}
	if len(requests) != 0 {
		t.Errorf("nothing should be sent for a private conversation: %v", requests)
	}
	closed := false
	for len(c.events) > 0 {
		closed = closed || (<-c.events).Response.Event == "buffer_closed"
	}
	if !closed {
		t.Error("the window was never told the conversation closed")
	}
}

func TestAPIClosingAChannelLeavesIt(t *testing.T) {
	var requests []string
	c := closeClient(t, &requests)
	b := c.open("net", "#go")
	b.wire.Local["type"] = "channel"
	if err := c.Input(b.wire.ID, "/close"); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0] != "POST /api/v1/networks/net/part" {
		t.Errorf("requests = %v", requests)
	}
}

func TestAPIClosingTheStatusBufferIsRefused(t *testing.T) {
	var requests []string
	c := closeClient(t, &requests)
	b := c.open("net", "@status")
	b.wire.Local["type"] = "server"
	if err := c.Input(b.wire.ID, "/buffer close"); err == nil {
		t.Error("closing the status buffer was accepted")
	}
	if err := c.Input(b.wire.ID, "/buffer open"); err == nil {
		t.Error("an unknown /buffer command was accepted")
	}
}
