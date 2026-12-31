//go:build integration && !noweb

package relayapi

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

func waitClients(t *testing.T, s *Server, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for len(s.Clients()) != want {
		if time.Now().After(deadline) {
			t.Fatalf("expected %d live clients, got %v", want, s.Clients())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRelayStreamCapacity(t *testing.T) {
	f := fixture{webbridge.NewFeed(), make(chan webbridge.Send, 1)}
	defer f.Close()
	f.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{
		{ID: 2, Target: 4, Name: "#chat", Lines: []webbridge.Line{{Cursor: 1, Text: "older"}, {Cursor: 2, Text: "current"}}},
	}}})
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	cfg := relay.Config{URL: s.URL, Password: password}
	var clients []*Client
	for range 16 {
		c, err := Connect(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		clients = append(clients, c)
	}
	waitClients(t, s, 16, 2*time.Second)
	if c, err := Connect(t.Context(), cfg); err == nil {
		c.Close()
		t.Fatal("excess stream accepted")
	}
	if _, err := clients[0].fetchState(); err != nil {
		t.Fatalf("live sockets starved HTTP requests: %v", err)
	}
	events := make(chan relay.Event, 1)
	go clients[0].Run(events)
	select {
	case ev := <-events:
		if ev.Err != nil {
			t.Fatal(ev.Err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing initial state")
	}
	if err := clients[0].Input(4, "at capacity"); err != nil {
		t.Fatal(err)
	}
	page, err := clients[0].Older(4, 2, 1)
	if err != nil || len(page.Lines) != 1 || page.Lines[0].Text != "older" {
		t.Fatal("history at capacity", err)
	}
	clients[0].Close()
	waitClients(t, s, 15, 2*time.Second)
	c, err := Connect(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	waitClients(t, s, 16, 2*time.Second)
	for _, other := range clients {
		other.Close()
	}
	c.Close()
	waitClients(t, s, 0, 2*time.Second)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.tokens) != 0 {
		t.Fatalf("%d leftover sessions", len(s.tokens))
	}
}

func TestRelaySlowReader(t *testing.T) {
	f := fixture{webbridge.NewFeed(), make(chan webbridge.Send, 1)}
	defer f.Close()
	f.publish(4)
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	// Keep the size allowance of the 6 MiB frame to two seconds.
	s.writeRate = 3 << 20
	cfg := relay.Config{URL: s.URL, Password: password}
	// Leave the socket unread with a small receive window. The host must
	// time out its write while other guests continue to receive changes.
	slow, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		c, err := new(net.Dialer).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		if err := c.(*net.TCPConn).SetReadBuffer(4096); err != nil {
			c.Close()
			return nil, err
		}
		return c, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Close()
	var readers []chan relay.Event
	var active *Client
	for range 2 {
		c, err := Connect(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		active = c
		ch := make(chan relay.Event, 1)
		readers = append(readers, ch)
		go c.Run(ch)
	}
	expect := func(target uint64) {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for _, ch := range readers {
			select {
			case ev := <-ch:
				var state State
				if ev.Err != nil || json.Unmarshal(ev.Response.Body, &state) != nil || len(state.Buffers) != 1 || state.Buffers[0].Target != target {
					t.Fatal("unexpected state", ev.Err, target)
				}
			case <-deadline:
				t.Fatal("active guest stalled")
			}
		}
	}
	expect(4)
	waitClients(t, s, 3, time.Second)
	f.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{{ID: 2, Target: 5, Name: "#chat", Topic: strings.Repeat("x", 6<<20)}}}})
	expect(5)
	for target := uint64(6); target <= 9; target++ {
		f.publish(target)
		expect(target)
	}
	if err := active.Input(9, "still active"); err != nil {
		t.Fatal(err)
	}
	if (<-f.sent).Text != "still active" {
		t.Fatal("send lost")
	}
	waitClients(t, s, 2, 10*time.Second)
	s.mu.Lock()
	_, retained := s.tokens[slow.token]
	s.mu.Unlock()
	if retained {
		t.Fatal("stalled guest token still active")
	}
	f.publish(10)
	expect(10)
}
