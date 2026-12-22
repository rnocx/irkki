package injected

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func TestAPICleanStreamEOFReachesFrontend(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &Client{
		ctx: ctx, cancel: cancel,
		done: make(chan struct{}), events: make(chan relay.Event, 16),
		servers: map[string]json.RawMessage{},
	}
	c.api = &apiClient{base: "http://test.invalid", retryBase: time.Millisecond, httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})}}
	events := make(chan relay.Event)
	go c.Run(events)
	found := false
	for event := range events {
		found = found || errors.Is(event.Err, io.EOF)
	}
	if !found {
		t.Fatal("clean EOF closed the event channel without delivering a disconnect")
	}
}

func TestAPIHistoryRejectsClosedBuffer(t *testing.T) {
	var requests []string
	c := closeClient(t, &requests)
	b := c.open("net", "bob")
	c.api.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		if err := c.Input(b.wire.ID, "/close"); err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[]}`)), Header: make(http.Header)}, nil
	})
	if response, err := c.apiHistory(b.wire.ID, 100); err == nil || response.Type != "" {
		t.Fatalf("closed buffer history returned %#v, %v", response, err)
	}
}

func TestAPITransientDialFailureIsNotAuthenticationFailure(t *testing.T) {
	_, err := ConnectAPI(context.Background(), relay.Config{
		URL: "example.invalid:443", Password: "fake-token",
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("temporary dial failure")
		},
	})
	if err == nil || core.AuthFailed(err) {
		t.Fatalf("temporary outage classified as authentication failure: %v", err)
	}
}

func TestAPIAuthenticationStatusClassification(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				io.WriteString(w, `{"error":"request failed"}`)
			}))
			defer server.Close()
			_, err := ConnectAPI(context.Background(), relay.Config{
				URL: strings.TrimPrefix(server.URL, "http://"), Password: "fake-token", AllowPlain: true,
			})
			wantAuth := status == http.StatusUnauthorized || status == http.StatusForbidden
			if err == nil || core.AuthFailed(err) != wantAuth {
				t.Fatalf("HTTP %d returned %v, want authentication=%t", status, err, wantAuth)
			}
		})
	}
}

func TestAPIHistoryPagesWithOpaqueCursorAndSorts(t *testing.T) {
	c := statusClient()
	b := c.open("net", "#go")
	calls := 0
	c.api = &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `{"messages":[{"nick":"bob","text":"new","timestamp":2000}],"nextBefore":"2000_7+/="}`
		if calls == 2 {
			if got := r.URL.Query().Get("before"); got != "2000_7+/=" {
				t.Errorf("cursor = %q", got)
			}
			body = `{"messages":[{"nick":"bob","text":"old","timestamp":1000}],"nextBefore":null}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	if _, err := c.apiHistory(b.wire.ID, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Fetch(b.wire.ID, 200); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Fetch(b.wire.ID, 300); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Fetch(b.wire.ID, 0); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("exhausted history or metadata refresh made extra requests: %d", calls)
	}
	if len(b.wire.Lines) != 2 || b.wire.Lines[0].Message != "old" || b.wire.Lines[1].Message != "new" {
		t.Fatalf("history = %#v", b.wire.Lines)
	}
}

func TestAPIDocumentedModePayloadAndPrivileges(t *testing.T) {
	c := statusClient()
	b := c.open("net", "#go")
	b.wire.Root.Nicks = []relay.Nick{{Name: "bob", Prefix: "+"}}
	c.handle("irc:event:mode", json.RawMessage(`{"serverId":"net","target":"#go","nick":"op","modes":"+o","params":["bob"]}`))
	if len(b.wire.Lines) != 1 || b.wire.Lines[0].Message != "op sets mode +o bob" {
		t.Fatalf("mode line = %#v", b.wire.Lines)
	}
	if b.wire.Root.Nicks[0].Prefix != "@" {
		t.Fatal("op status not applied")
	}
	c.handle("irc:event:mode", json.RawMessage(`{"serverId":"net","target":"#go","nick":"op","modes":"-o","params":["bob"]}`))
	if b.wire.Root.Nicks[0].Prefix != "+" {
		t.Fatal("removing op lost existing voice")
	}
}

func TestAPIRawAndMessageByteLimits(t *testing.T) {
	for _, tt := range []struct {
		name, text string
		wantError  bool
	}{
		{"510 raw bytes", "/raw " + strings.Repeat("x", 510), false},
		{"511 raw bytes", "/raw " + strings.Repeat("x", 511), true},
		{"400 message bytes", strings.Repeat("é", 200), false},
		{"402 message bytes", strings.Repeat("é", 201), true},
		{"action payload limit", "/me " + strings.Repeat("x", 400), false},
		{"notice payload limit", "/notice bob " + strings.Repeat("x", 401), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var requests []string
			c := closeClient(t, &requests)
			b := c.open("net", "#go")
			err := c.Input(b.wire.ID, tt.text)
			if (err != nil) != tt.wantError {
				t.Fatalf("Input error = %v", err)
			}
			if tt.wantError && len(requests) > 0 {
				t.Fatal("invalid input sent to API")
			}
		})
	}
}

func TestAPIReadOnlyTokenDoesNotSend(t *testing.T) {
	var requests []string
	c := closeClient(t, &requests)
	c.api.scopes = map[string]bool{"read": true}
	b := c.open("net", "#go")
	b.latest = 2000
	if c.TypingAvailable() {
		t.Fatal("read-only token advertised typing")
	}
	if err := c.apiReadAt(b.wire.ID, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Typing(b.wire.ID, "active"); err != nil {
		t.Fatal(err)
	}
	if err := c.Input(b.wire.ID, "hello"); err == nil {
		t.Fatal("send accepted without scope")
	}
	if len(requests) > 0 {
		t.Fatalf("read-only token sent requests: %v", requests)
	}
}

func TestAPIStreamOpensBeforeHistoryAndMergesBufferedEvents(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	streamOpen := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: ready\ndata: {}\n\n")
		io.WriteString(w, "event: message\ndata: {\"serverId\":\"net\",\"channel\":\"#go\",\"nick\":\"bob\",\"message\":\"new\",\"timestamp\":2000}\n\n")
		// SSE permits a missing space and multiline data fields.
		io.WriteString(w, "event:topic\ndata:{\"serverId\":\"net\",\"channel\":\"#go\",\ndata: \"topic\":\"Live topic\"}\n\n")
		w.(http.Flusher).Flush()
		close(streamOpen)
		<-r.Context().Done()
	})
	mux.HandleFunc("/api/v1/networks/net/", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-streamOpen:
		default:
			t.Error("hydration started before event stream")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/read-state"):
			io.WriteString(w, `{"readState":[]}`)
		case strings.HasSuffix(r.URL.Path, "/channels"):
			io.WriteString(w, `{"channels":[{"name":"#go","topic":"Snapshot topic"}]}`)
		case strings.HasSuffix(r.URL.Path, "/members"):
			io.WriteString(w, `{"members":[{"nick":"bob","prefix":"+","modes":["v"]}]}`)
		case strings.HasSuffix(r.URL.Path, "/buffers"):
			io.WriteString(w, `{"queries":[]}`)
		case strings.HasSuffix(r.URL.Path, "/messages"):
			if r.URL.Query().Get("target") == "@status" {
				io.WriteString(w, `{"messages":[{"nick":"server","type":"motd","text":"Stored MOTD","timestamp":1000}],"nextBefore":null}`)
			} else {
				io.WriteString(w, `{"messages":[{"nick":"bob","text":"old","timestamp":1000},{"nick":"bob","text":"new","timestamp":2000}],"nextBefore":null}`)
			}
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(404)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := statusClient()
	c.ctx = ctx
	c.cancel = cancel
	c.done = make(chan struct{})
	c.api = &apiClient{base: server.URL, httpClient: server.Client()}
	events := make(chan relay.Event)
	finished := make(chan struct{})
	go func() { c.Run(events); close(finished) }()
	foundTopic, foundStatus := false, false
	for !foundTopic || !foundStatus {
		select {
		case e, ok := <-events:
			if !ok {
				t.Fatal("stream ended before hydration")
			}
			if e.Err != nil {
				t.Fatal(e.Err)
			}
			if e.Response.Type != "buffer" {
				continue
			}
			var b relay.Buffer
			if err := json.Unmarshal(e.Response.Body, &b); err != nil {
				t.Fatal(err)
			}
			if b.Local["channel"] == "@status" && len(b.Lines) == 1 && b.Lines[0].Message == "Stored MOTD" {
				foundStatus = true
			}
			if b.Local["channel"] == "#go" && b.Title == "Live topic" {
				foundTopic = true
				if len(b.Lines) != 2 || b.Lines[0].Message != "old" || b.Lines[1].Message != "new" {
					t.Fatalf("merged lines: %#v", b.Lines)
				}
			}
		case <-ctx.Done():
			t.Fatal("initial synchronization did not finish")
		}
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("session did not stop on cancellation")
	}
}

func TestAPIRevokedStreamIsAuthenticationFailure(t *testing.T) {
	c := statusClient()
	c.done = make(chan struct{})
	c.api = &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":"invalid_token"}`))}, nil
	})}}
	c.runAPI()
	select {
	case e := <-c.events:
		if !core.AuthFailed(e.Err) {
			t.Fatalf("stream failure = %v", e.Err)
		}
	default:
		t.Fatal("missing authentication failure")
	}
}

func TestAPIReadTopicDoesNotClearItAndLiteralSlashIsPreserved(t *testing.T) {
	var bodies []map[string]any
	c := statusClient()
	b := c.open("net", "#go")
	c.api = &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, body)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
	})}}
	for _, text := range []string{"/topic", "//hello"} {
		if err := c.Input(b.wire.ID, text); err != nil {
			t.Fatal(err)
		}
	}
	if len(bodies) != 2 || bodies[0]["line"] != "TOPIC #go" || bodies[1]["text"] != "/hello" {
		t.Fatalf("requests = %#v", bodies)
	}
}

func TestAPITypingCoalescesRepeatedStates(t *testing.T) {
	var requests []string
	c := closeClient(t, &requests)
	b := c.open("net", "#go")
	for _, state := range []string{"active", "active", "done", "done"} {
		if err := c.Typing(b.wire.ID, state); err != nil {
			t.Fatal(err)
		}
	}
	if len(requests) != 2 {
		t.Fatalf("typing used %d requests; want one active and one done", len(requests))
	}
}

func TestAPIReadMarkerFailureDoesNotAcknowledgeLocally(t *testing.T) {
	c := statusClient()
	b := c.open("net", "#go")
	b.latest = 2000
	c.api = &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":"unavailable"}`))}, nil
	})}}
	if err := c.Read(b.wire.ID); err == nil {
		t.Fatal("failed write returned success")
	}
	if c.lastseen["net:#go"] != 0 {
		t.Fatal("failed write moved the shared read marker locally")
	}
}

func TestAPIUnknownNetworkIsDiscoveredBeforeDeliveringMessage(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	c := statusClient()
	c.ctx = ctx
	c.api = &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/networks/new" {
			t.Errorf("unexpected discovery path %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":"new","name":"Other app","nickname":"alice"}`))}, nil
	})}}
	c.mu.Lock()
	c.handle("irc:event:message", json.RawMessage(`{"serverId":"new","nick":"bob","channel":"#go","message":"hello","timestamp":1000}`))
	c.mu.Unlock()
	for {
		select {
		case e := <-c.events:
			if e.Response.Type == "line" {
				var line relay.Line
				if err := json.Unmarshal(e.Response.Body, &line); err != nil {
					t.Fatal(err)
				}
				if line.Message != "hello" {
					t.Fatalf("message = %q", line.Message)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("new network's first message was lost")
		}
	}
}

func TestAPIHydrationFitsTheBudgetAndFinishesQuickly(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var mu sync.Mutex
	used, peak, inflight := 0, 0, 0
	var order []string
	channels := make([]string, 30)
	list := make([]string, 30)
	for i := range channels {
		channels[i] = fmt.Sprintf("#c%02d", i)
		list[i] = fmt.Sprintf(`{"name":%q}`, channels[i])
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: ready\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("/api/v1/networks/net/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		used++
		inflight++
		peak = max(peak, inflight)
		left := 120 - used
		if r.URL.Path != "" && strings.HasSuffix(r.URL.Path, "/messages") {
			order = append(order, r.URL.Query().Get("target"))
		}
		mu.Unlock()
		defer func() { mu.Lock(); inflight--; mu.Unlock() }()
		time.Sleep(20 * time.Millisecond)
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(left))
		w.Header().Set("X-RateLimit-Reset", "60")
		switch {
		case strings.HasSuffix(r.URL.Path, "/read-state"):
			io.WriteString(w, `{"readState":[]}`)
		case strings.HasSuffix(r.URL.Path, "/channels"):
			io.WriteString(w, `{"channels":[`+strings.Join(list, ",")+`]}`)
		case strings.HasSuffix(r.URL.Path, "/members"):
			io.WriteString(w, `{"members":[]}`)
		case strings.HasSuffix(r.URL.Path, "/buffers"):
			io.WriteString(w, `{"queries":["alice"]}`)
		case r.URL.Query().Get("target") == "alice":
			fmt.Fprintf(w, `{"messages":[{"nick":"alice","text":"hi","timestamp":%d}],"nextBefore":null}`, time.Now().UnixMilli())
		default:
			io.WriteString(w, `{"messages":[],"nextBefore":null}`)
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close) // runs after the deferred cancel, which ends the stream
	c := statusClient()
	c.ctx, c.cancel, c.done = ctx, cancel, make(chan struct{})
	c.api = &apiClient{base: server.URL, httpClient: server.Client(), paced: true}
	events := make(chan relay.Event, 1024)
	go c.Run(events)
	start := time.Now()
	for {
		mu.Lock()
		doneHistory := len(order) >= 33
		mu.Unlock()
		if doneHistory {
			break
		}
		if time.Since(start) > 6*time.Second {
			t.Fatalf("history for %d of 33 requests after 6s", len(order))
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if used > 100 {
		t.Fatalf("hydration spent %d of 120 requests", used)
	}
	if peak > apiHydrationWorkers+2 {
		t.Fatalf("%d requests in flight", peak)
	}
	// Workers start together, so only the broad order holds: the status buffer
	// loads before the later channels.
	if slices.Index(order, "@status") > slices.Index(order, "#c10") {
		t.Fatalf("status buffer loaded after channels: %v", order)
	}
}

func TestAPIHydrationOpensOnlyLivePrivateConversations(t *testing.T) {
	now := time.Now().UnixMilli()
	old := now - int64(40*24*time.Hour/time.Millisecond)
	stamps := map[string]int64{"recent": now - 1000, "stale": old, "unread": old, "readold": old, "empty": 0}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/networks/net/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/read-state"):
			fmt.Fprintf(w, `{"readState":[{"target":"unread","lastReadTimestamp":%d},{"target":"readold","lastReadTimestamp":%d}]}`, old-1000, old)
		case strings.HasSuffix(r.URL.Path, "/channels"):
			io.WriteString(w, `{"channels":[{"name":"#go"}]}`)
		case strings.HasSuffix(r.URL.Path, "/members"):
			io.WriteString(w, `{"members":[]}`)
		case strings.HasSuffix(r.URL.Path, "/buffers"):
			io.WriteString(w, `{"queries":["recent","stale","unread","readold","empty"]}`)
		default:
			ts := stamps[r.URL.Query().Get("target")]
			if ts == 0 {
				io.WriteString(w, `{"messages":[],"nextBefore":null}`)
				return
			}
			fmt.Fprintf(w, `{"messages":[{"nick":"bob","text":"hi","timestamp":%d}],"nextBefore":null}`, ts)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := statusClient()
	c.api = &apiClient{base: server.URL, httpClient: server.Client()}
	c.hydrateNetwork("net")
	c.mu.Lock()
	defer c.mu.Unlock()
	got := map[string]bool{}
	for _, b := range c.buffers {
		got[b.target] = true
	}
	for _, want := range []string{"@status", "#go", "recent", "unread"} {
		if !got[want] {
			t.Errorf("%s did not open", want)
		}
	}
	for _, not := range []string{"stale", "readold", "empty"} {
		if got[not] {
			t.Errorf("stale conversation %s opened", not)
		}
	}
}

// hotlistCounts runs hydration against a canned history and returns the
// unread and highlight counts the frontend would see for one channel.
func hotlistCounts(t *testing.T, readState string, pages func(before string) string) (unread, highlights int) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/networks/net/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/read-state"):
			io.WriteString(w, readState)
		case strings.HasSuffix(r.URL.Path, "/channels"):
			io.WriteString(w, `{"channels":[{"name":"#go"}]}`)
		case strings.HasSuffix(r.URL.Path, "/members"):
			io.WriteString(w, `{"members":[]}`)
		case strings.HasSuffix(r.URL.Path, "/buffers"):
			io.WriteString(w, `{"queries":[]}`)
		default:
			io.WriteString(w, pages(r.URL.Query().Get("before")))
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := statusClient()
	c.api = &apiClient{base: server.URL, httpClient: server.Client()}
	c.hydrateNetwork("net")
	for len(c.events) > 0 {
		e := <-c.events
		if e.Response.Type != "hotlist" {
			continue
		}
		var items []struct {
			ID    relay.ID `json:"buffer_id"`
			Count []int    `json:"count"`
		}
		if json.Unmarshal(e.Response.Body, &items) != nil {
			continue
		}
		c.mu.Lock()
		for _, it := range items {
			if b := c.buffers[it.ID]; b != nil && b.target == "#go" {
				unread, highlights = it.Count[2], it.Count[3]
			}
		}
		c.mu.Unlock()
	}
	return
}

func historyJSON(first, n int, kind string, next string) string {
	var parts []string
	for i := 0; i < n; i++ {
		parts = append(parts, fmt.Sprintf(`{"nick":"bob","type":%q,"text":"m%d","timestamp":%d}`, kind, first+i, 1_000_000+int64(first+i)))
	}
	return `{"messages":[` + strings.Join(parts, ",") + `],"nextBefore":` + next + `}`
}

func TestUnreadCountIgnoresEventsAndMissingMarkers(t *testing.T) {
	// Marker at 1_000_050 over messages 0..99 leaves 49 unread. The 20 topic
	// and kick lines after it are history, not unread mail.
	pages := func(string) string {
		var all []string
		for i := 0; i < 100; i++ {
			kind := "privmsg"
			if i >= 80 {
				kind = []string{"topic", "kick"}[i%2]
			}
			all = append(all, fmt.Sprintf(`{"nick":"bob","type":%q,"text":"m%d","timestamp":%d}`, kind, i, 1_000_000+int64(i)))
		}
		return `{"messages":[` + strings.Join(all, ",") + `],"nextBefore":null}`
	}
	unread, _ := hotlistCounts(t, `{"readState":[{"target":"#go","lastReadTimestamp":1000050}]}`, pages)
	if unread != 29 {
		t.Fatalf("unread = %d, want 29 (messages 51..79)", unread)
	}
	// Never read anywhere: nothing says these are unseen, so they don't count.
	unread, _ = hotlistCounts(t, `{"readState":[]}`, pages)
	if unread != 0 {
		t.Fatalf("unmarked channel reported %d unread", unread)
	}
}

func TestUnreadCountPagesPastTheFirstHundred(t *testing.T) {
	// 250 messages sit after the marker. The first page holds 100, so the count
	// has to follow the cursor back instead of stopping at 100.
	pages := func(before string) string {
		if before == "" {
			return historyJSON(150, 100, "privmsg", `"c1"`)
		}
		return historyJSON(0, 150, "privmsg", "null")
	}
	unread, _ := hotlistCounts(t, `{"readState":[{"target":"#go","lastReadTimestamp":999999}]}`, pages)
	if unread != 250 {
		t.Fatalf("unread = %d, want 250", unread)
	}
}

func TestUnreadCountWaitsForReadMarkers(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/networks/net/read-state", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	})
	mux.HandleFunc("/api/v1/networks/net/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/channels"):
			io.WriteString(w, `{"channels":[{"name":"#go"}]}`)
		case strings.HasSuffix(r.URL.Path, "/members"), strings.HasSuffix(r.URL.Path, "/buffers"):
			io.WriteString(w, `{"members":[],"queries":[]}`)
		default:
			io.WriteString(w, historyJSON(0, 100, "privmsg", "null"))
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := statusClient()
	c.api = &apiClient{base: server.URL, httpClient: server.Client()}
	c.hydrateNetwork("net")
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hotlist()
	for len(c.events) > 0 {
		e := <-c.events
		if e.Response.Type != "hotlist" {
			continue
		}
		var items []struct {
			Count []int `json:"count"`
		}
		json.Unmarshal(e.Response.Body, &items)
		for _, it := range items {
			if it.Count[2] != 0 {
				t.Fatalf("counted %d unread without read markers", it.Count[2])
			}
		}
	}
}
