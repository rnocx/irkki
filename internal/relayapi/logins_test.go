//go:build !noweb

package relayapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

func TestLoginLogAndThrottle(t *testing.T) {
	for _, trust := range []bool{false, true} {
		f := &controlFixture{Feed: webbridge.NewFeed()}
		defer f.Close()
		var told []Login
		cfg := config()
		cfg.TrustProxy = trust
		cfg.OnLogin = func(l Login) { told = append(told, l) }
		s, err := Start(cfg, f)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Stop()
		login := func(client, secret string) int {
			req := httptest.NewRequest("POST", prefix+"login", nil)
			req.RemoteAddr = "127.0.0.1:5000"
			req.Header.Set("X-Forwarded-For", client)
			req.SetBasicAuth("irkki", secret)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, req)
			return w.Code
		}
		for range 8 {
			login("100.64.0.9", "wrong password")
		}
		// Only a trusted proxy keeps one guesser from delaying everyone else.
		want := 429
		if trust {
			want = 200
		}
		if code := login("100.64.0.1", password); code != want {
			t.Fatal(trust, code)
		}
		source := "127.0.0.1"
		if trust {
			source = "100.64.0.9"
		}
		rows := s.Logins()
		// Three rejections, one collapsed run of throttled attempts, then ours.
		if len(rows) < 4 || rows[len(rows)-1].Source != source || rows[len(rows)-1].Result != "rejected" || len(told) != len(rows) {
			t.Fatal(trust, rows)
		}
		for _, row := range rows {
			if strings.Contains(row.Source+row.Result, "password") {
				t.Fatal(row)
			}
		}
	}
}

func TestTypingSendsNoBuffer(t *testing.T) {
	prev := State{Epoch: "e", Revision: 1, Buffers: []Buffer{{ID: 2, Name: "#go", Lines: []Line{{Cursor: 1, Text: "hi"}}}}}
	next := State{Epoch: "e", Revision: 2, Buffers: []Buffer{{ID: 2, Name: "#go", Lines: []Line{{Cursor: 1, Text: "hi"}}, Typing: "ann is typing"}}}
	d := changes(prev, next)
	if len(d.Replace) != 0 || len(d.Lines) != 1 || len(d.Lines[0].Append) != 0 || d.Lines[0].Drop != 0 {
		t.Fatalf("%+v", d)
	}
	got, err := d.apply(prev, 2)
	if err != nil || got.Buffers[0].Typing != "ann is typing" || len(got.Buffers[0].Lines) != 1 {
		t.Fatal(got, err)
	}
	cleared, err := changes(got, State{Epoch: "e", Revision: 3, Buffers: prev.Buffers}).apply(got, 3)
	if err != nil || cleared.Buffers[0].Typing != "" {
		t.Fatal(cleared, err)
	}
}

// A host that predates replies answers 204 to a command that asks for them.
func TestRepliesFromOlderHost(t *testing.T) {
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(repliesHeader) != repliesVersion {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(204)
	}))
	defer host.Close()
	c := &Client{ctx: t.Context(), base: host.URL + prefix, http: host.Client()}
	lines, err := c.submitReplies("mode", operation{})
	if err != nil || lines != nil {
		t.Fatal(lines, err)
	}
}

func TestServiceRouteNeedsUnfilteredQueries(t *testing.T) {
	for _, tc := range []struct {
		queries, filtered, want bool
	}{{true, false, true}, {true, true, false}, {false, false, false}} {
		f := &controlFixture{Feed: webbridge.NewFeed()}
		defer f.Close()
		cfg := config()
		cfg.Queries = tc.queries
		if tc.filtered {
			cfg.Channels = []string{"#go"}
		}
		s, err := Start(cfg, f)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Stop()
		c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if c.Supports("service") != tc.want {
			t.Fatal(tc, c.Capabilities())
		}
	}
}
