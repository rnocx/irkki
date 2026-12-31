//go:build !noweb

package relayapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
	"golang.org/x/net/websocket"
)

func TestPageAtomicity(t *testing.T) {
	first := statePage{State: State{Epoch: "a", Revision: 1, Buffers: []Buffer{{ID: 1}}}, Next: "next"}
	last := statePage{State: State{Epoch: "a", Revision: 1, Buffers: []Buffer{{ID: 2}}}, Offset: 1}
	for _, tc := range []string{"epoch", "revision", "offset", "empty", "interrupted", "endless", "valid"} {
		t.Run(tc, func(t *testing.T) {
			calls := 0
			state, err := collectPages(func(token string) ([]byte, error) {
				calls++
				if calls == 1 {
					return json.Marshal(first)
				}
				if token != "next" {
					t.Fatal("wrong continuation")
				}
				page := last
				switch tc {
				case "epoch":
					page.Epoch = "b"
				case "revision":
					page.Revision++
				case "offset":
					page.Offset++
				case "empty":
					page.Buffers = nil
				case "interrupted":
					return nil, io.ErrUnexpectedEOF
				case "endless":
					page.Offset = calls - 1
					page.Next = "next"
				}
				return json.Marshal(page)
			})
			if tc == "valid" {
				if err != nil || len(state.Buffers) != 2 || state.Buffers[1].ID != 2 {
					t.Fatal(err)
				}
			} else if err == nil || len(state.Buffers) != 0 || calls > maxPages {
				t.Fatal("partial snapshot exposed")
			}
		})
	}
}

func TestPageSessionBinding(t *testing.T) {
	f := webbridge.NewFeed()
	defer f.Close()
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.mu.Lock()
	s.tokens["one"] = &session{ctx: t.Context(), pages: &transfer{next: "key", remaining: []encodedPage{{data: json.RawMessage("{}")}}, timer: time.NewTimer(time.Minute)}}
	s.tokens["two"] = &session{ctx: t.Context()}
	s.transfers++
	s.mu.Unlock()
	for _, tc := range []struct {
		session string
		status  int
	}{{"two", 409}, {"one", 200}, {"one", 409}} {
		r := httptest.NewRequest("GET", prefix+"state", nil)
		r.Header.Set("Authorization", "Bearer "+tc.session)
		r.Header.Set(pagesHeader, pagesVersion)
		r.Header.Set(nextHeader, "key")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(w.Code)
		}
	}
	if s.transfers != 0 {
		t.Fatal("transfer retained")
	}
}

func TestPageOversizedBuffer(t *testing.T) {
	f := webbridge.NewFeed()
	defer f.Close()
	f.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{{ID: 2, Name: "#large", Topic: strings.Repeat("x", maxState)}}}})
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	events := make(chan relay.Event, 1)
	go c.Run(events)
	select {
	case ev := <-events:
		if !errors.Is(ev.Err, ErrSnapshotTooLarge) {
			t.Fatal(ev.Err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("missing limit notice")
	}
}

func TestPageLiveRevision(t *testing.T) {
	f := webbridge.NewFeed()
	defer f.Close()
	topic := strings.Repeat("x", maxState/2)
	publish := func(text string) {
		f.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{
			{ID: 2, Name: "#a", Topic: topic},
			{ID: 3, Name: "#b", Topic: topic, Lines: []webbridge.Line{{Text: text}}},
		}}})
	}
	publish("before")
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	connect := func() *Client {
		t.Helper()
		c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		c.ws.SetReadDeadline(time.Now().Add(15 * time.Second))
		return c
	}
	read := func(c *Client) notice {
		t.Helper()
		var event notice
		if err := websocket.JSON.Receive(c.ws, &event); err != nil {
			t.Fatal(err)
		}
		return event
	}
	interrupted := connect()
	if read(interrupted).Page == nil {
		t.Fatal("missing first page")
	}
	interrupted.Close()
	c := connect()
	first := read(c)
	publish("after")
	state, err := c.livePages(first)
	if err != nil || len(state.Buffers) != 2 || state.Buffers[1].Lines[0].Text != "before" {
		t.Fatal("mixed live snapshot", err)
	}
	update := read(c)
	if update.Delta == nil {
		t.Fatal("missing update")
	}
	next, err := update.Delta.apply(state, update.Revision)
	if err != nil || next.Buffers[1].Lines[0].Text != "after" {
		t.Fatal("lost concurrent update", err)
	}
	current, err := c.fetchState()
	if err != nil || current.Revision != next.Revision || len(current.Buffers) != 2 || current.Buffers[1].Lines[0].Text != "after" {
		t.Fatal("HTTP fallback", err)
	}
}

// A guest that doesn't keep commands typed in the host's Irkki window on the
// host must not be sent that window, over the live stream or a fetch.
func TestNoHostWindow(t *testing.T) {
	f := fixture{webbridge.NewFeed(), make(chan webbridge.Send, 1)}
	defer f.Close()
	f.Publish([]webbridge.Network{
		{ID: 1, Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "#chat"}}},
		{ID: 3, Buffers: []webbridge.Buffer{{ID: 5, Status: true, Host: true, Name: "Irkki"}}},
	})
	cfg := config()
	cfg.Access.Commands = true
	s, err := Start(cfg, f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	for _, without := range []bool{false, true} {
		c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password, NoHostWindow: without})
		if err != nil {
			t.Fatal(err)
		}
		hasHost := func(data []byte) bool {
			var state State
			if err := json.Unmarshal(data, &state); err != nil || len(state.Buffers) == 0 {
				t.Fatal("no state", err)
			}
			for _, b := range state.Buffers {
				if b.Host {
					return true
				}
			}
			return false
		}
		events := make(chan relay.Event, 1)
		go c.Run(events)
		select {
		case ev := <-events:
			if ev.Err != nil || hasHost(ev.Response.Body) == without {
				t.Fatal("live stream", without, ev.Err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no state on the live stream")
		}
		fetched, err := c.fetchState()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(fetched)
		if hasHost(data) == without {
			t.Fatal("fetch", without)
		}
		c.Close()
	}
}
