package injected

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

func TestAPIReadStateHydratesAndWritesMarkers(t *testing.T) {
	var put map[string]any
	c := &Client{
		ctx: context.Background(), events: make(chan relay.Event, 16), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{},
		servers: map[string]json.RawMessage{"net": json.RawMessage(`{"name":"Libera"}`)},
		nicks:   map[string]string{"net": "alice"}, lastseen: map[string]int64{},
	}
	c.api = &apiClient{base: "https://injected.example", token: "token", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/networks/net/read-state" {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"readState":[{"target":"#go","lastReadTimestamp":1700000000000}]}`)), Header: make(http.Header)}, nil
		}
		if r.Method == http.MethodPut && r.URL.Path == "/api/v1/networks/net/read-state" {
			if err := json.NewDecoder(r.Body).Decode(&put); err != nil {
				t.Fatal(err)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true,"target":"#go","lastReadTimestamp":1700000001000}`)), Header: make(http.Header)}, nil
		}
		t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		return nil, nil
	})}}

	c.apiReadState("net")
	if got := c.lastseen["net:#go"]; got != 1700000000000 {
		t.Fatalf("hydrated read marker = %d", got)
	}
	b := c.open("net", "#go")
	b.latest = 1700000002000
	if err := c.apiReadAt(b.wire.ID, time.UnixMilli(1700000001000)); err != nil {
		t.Fatal(err)
	}
	if put["target"] != "#go" || put["lastReadTimestamp"] != float64(1700000001000) {
		t.Fatalf("read-state body = %#v", put)
	}
	if got := c.lastseen["net:#go"]; got != 1700000001000 {
		t.Fatalf("written read marker = %d", got)
	}
}
