//go:build !noweb

package relayapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

const password = "fixture password"

type fixture struct {
	*webbridge.Feed
	sent chan webbridge.Send
}

func (f fixture) Send(ctx context.Context, m webbridge.Send) error {
	select {
	case f.sent <- m:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f fixture) publish(target uint64) {
	f.Publish([]webbridge.Network{{ID: 1, Name: "test", Buffers: []webbridge.Buffer{
		{ID: 2, Target: target, Name: "#chat", Members: []webbridge.Member{{Nick: "nick"}}, Lines: []webbridge.Line{{At: time.Now(), Text: "hello"}}},
		{ID: 3, Name: "private", Private: true, Target: 8, Lines: []webbridge.Line{{Text: "secret"}}},
	}}})
}

func config() Config {
	return Config{Address: "127.0.0.1:0", Verify: func(p string) bool { return p == password }}
}

func TestRelaySession(t *testing.T) {
	for _, scheme := range []string{"http", "https"} {
		t.Run(scheme, func(t *testing.T) {
			f := fixture{webbridge.NewFeed(), make(chan webbridge.Send, 1)}
			defer f.Close()
			f.publish(4)
			cfg := config()
			client := relay.Config{Password: password}
			if scheme == "https" {
				test := httptest.NewTLSServer(http.NotFoundHandler())
				defer test.Close()
				pair := test.TLS.Certificates[0]
				key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
				if err != nil {
					t.Fatal(err)
				}
				dir := t.TempDir()
				cfg.Cert, cfg.Key = filepath.Join(dir, "cert"), filepath.Join(dir, "key")
				if err := os.WriteFile(cfg.Cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]}), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(cfg.Key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
					t.Fatal(err)
				}
				client.TLS = &tls.Config{RootCAs: x509.NewCertPool()}
				client.TLS.RootCAs.AddCert(test.Certificate())
			}
			s, err := Start(cfg, f)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			client.URL = s.URL
			if scheme == "https" {
				if c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password}); err == nil {
					c.Close()
					t.Fatal("untrusted TLS accepted")
				}
			}
			bad := client
			bad.Password = "wrong password"
			if c, err := Connect(t.Context(), bad); err == nil {
				c.Close()
				t.Fatal("wrong password accepted")
			}
			c, err := Connect(t.Context(), client)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			events := make(chan relay.Event, 1)
			go c.Run(events)
			next := func() relay.Event {
				t.Helper()
				select {
				case e := <-events:
					return e
				case <-time.After(4 * time.Second):
					t.Fatal("no relay update")
					return relay.Event{}
				}
			}
			check := func(target uint64) {
				t.Helper()
				event := next()
				var state State
				if event.Err != nil || json.Unmarshal(event.Response.Body, &state) != nil || len(state.Buffers) != 1 || state.Buffers[0].Target != target || state.Buffers[0].Lines[0].Text != "hello" || strings.Contains(string(event.Response.Body), "secret") {
					t.Fatalf("bad event %+v", event)
				}
			}
			check(4)
			if c.Input(4, "/quit") == nil || c.Input(4, "a\nb") == nil || c.Input(8, "private") == nil {
				t.Fatal("unsafe input")
			}
			if err := c.Input(4, "hello"); err != nil {
				t.Fatal(err)
			}
			if m := <-f.sent; m.Text != "hello" || m.Buffer != 2 || m.Target != 4 {
				t.Fatal(m)
			}
			f.publish(5)
			if c.Input(4, "stale") == nil {
				t.Fatal("stale send")
			}
			check(5)
			if c.Input(4, "stale") == nil {
				t.Fatal("old binding survived refresh")
			}
			s.Stop()
			if next().Err == nil {
				t.Fatal("stream survived stop")
			}
		})
	}
}

func TestRelayGuardrails(t *testing.T) {
	for _, url := range []string{"http://192.0.2.1:9000", "https://user:pass@example.org", "http://127.0.0.1/?password=x", "ws://localhost", "https://example.org/path"} {
		if _, err := Endpoint(url, false); err == nil {
			t.Fatal(url)
		}
	}
	if _, err := Endpoint("http://192.0.2.1:9000", true); err != nil {
		t.Fatal(err)
	}
	f := webbridge.NewFeed()
	defer f.Close()
	cfg := config()
	cfg.Address = "0.0.0.0:0"
	if s, err := Start(cfg, f); err == nil {
		s.Stop()
		t.Fatal("implicit external listener")
	}
	cfg = config()
	cfg.Cert = "missing"
	if s, err := Start(cfg, f); err == nil {
		s.Stop()
		t.Fatal("TLS downgrade")
	}
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	for i := range 11 {
		req := httptest.NewRequest("POST", prefix+"login", nil)
		req.SetBasicAuth("irkki", "wrong password")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if i < 3 && w.Code != 401 || i >= 3 && w.Code != 429 {
			t.Fatal(i, w.Code)
		}
	}
	for _, path := range []string{"state", "send", "live"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", prefix+path, nil)
		s.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatal(path, w.Code)
		}
	}
}

func TestNoRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("redirect followed") }))
	defer target.Close()
	from := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer from.Close()
	if c, err := Connect(t.Context(), relay.Config{URL: from.URL, Password: password}); err == nil {
		c.Close()
		t.Fatal("accepted redirect")
	}
}

// Exercise the HTTP boundary without relying on the client input filter.
func TestServerRejectsInvalidWrites(t *testing.T) {
	f := fixture{webbridge.NewFeed(), make(chan webbridge.Send, 8)}
	defer f.Close()
	f.publish(4)
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	req := httptest.NewRequest("POST", prefix+"login", nil)
	req.SetBasicAuth("irkki", password)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	var ticket login
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ticket) != nil || ticket.Token == "" {
		t.Fatal("login failed")
	}
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"network":1,"buffer":2,"target":4,"text":"/quit"}`, 400},
		{`{"network":1,"buffer":2,"target":4,"text":"hi","peer":"alice"}`, 403},
		{`{"network":1,"buffer":3,"target":8,"text":"private"}`, 409},
		{`{"network":1,"buffer":2,"target":5,"text":"stale"}`, 409},
		{`{"network":2,"buffer":2,"target":4,"text":"other network"}`, 409},
		{`{"network":1,"buffer":2,"target":4,"text":"hello"}{}`, 400},
	} {
		r := httptest.NewRequest("POST", prefix+"send", strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+ticket.Token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.status || len(f.sent) > 0 {
			t.Fatal(tc, w.Code)
		}
	}
}

func TestRelayClientDisconnect(t *testing.T) {
	f := fixture{webbridge.NewFeed(), make(chan webbridge.Send, 1)}
	defer f.Close()
	f.publish(4)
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
	case e := <-events:
		if e.Err != nil {
			t.Fatal(e.Err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("missing initial state")
	}
	clients := s.Clients()
	if len(clients) != 1 || s.Disconnect("absent") || !s.Disconnect(strings.Fields(clients[0])[0]) {
		t.Fatal(clients)
	}
	select {
	case e := <-events:
		if _, ok := e.Err.(*relay.AuthError); !ok {
			t.Fatalf("disconnect should stop automatic retry: %v", e.Err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("disconnect did not close socket")
	}
	request := httptest.NewRequest("GET", prefix+"state", nil)
	request.Header.Set("Authorization", "Bearer "+c.token)
	response := httptest.NewRecorder()
	s.ServeHTTP(response, request)
	if response.Code != 401 || len(s.Clients()) != 0 {
		t.Fatal("token survived disconnect")
	}
}

// Inspect frames before the client reconstructs the local window. The
// previous v1 protocol must still work when a proxy strips the new header.
func TestDeltaNegotiation(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "incremental"
		if legacy {
			name = "legacy"
		}
		t.Run(name, func(t *testing.T) {
			f := fixture{webbridge.NewFeed(), make(chan webbridge.Send, 1)}
			defer f.Close()
			publish := func(extra string) {
				lines := []webbridge.Line{{Text: "old chat"}}
				if extra != "" {
					lines = append(lines, webbridge.Line{Text: extra})
				}
				f.Publish([]webbridge.Network{{ID: 1, Name: "test", Buffers: []webbridge.Buffer{
					{ID: 2, Name: "#a", Target: 5, Lines: lines},
					{ID: 3, Name: "#b", Lines: []webbridge.Line{{Text: "other channel"}}},
				}}})
			}
			publish("")
			s, err := Start(config(), f)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			var fetches atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if legacy {
					r.Header.Del(updatesHeader)
				}
				if r.URL.Path == prefix+"state" {
					fetches.Add(1)
				}
				s.ServeHTTP(w, r)
			}))
			defer proxy.Close()
			c, err := Connect(t.Context(), relay.Config{URL: proxy.URL, Password: password})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			events := make(chan relay.Event, 1)
			go c.Run(events)
			for i := range 2 {
				if i == 1 {
					publish("new chat")
				}
				select {
				case e := <-events:
					raw := string(e.Response.Body)
					if e.Err != nil || !strings.Contains(raw, "old chat") || !strings.Contains(raw, "other channel") || (i == 1) != strings.Contains(raw, "new chat") {
						t.Fatalf("bad event %s %v", raw, e.Err)
					}
				case <-time.After(4 * time.Second):
					t.Fatal("missing update")
				}
			}
			if legacy && fetches.Load() != 2 || !legacy && fetches.Load() != 0 {
				t.Fatal("unexpected state downloads", fetches.Load())
			}
		})
	}
}

func TestRelayHistory(t *testing.T) {
	f := fixture{webbridge.NewFeed(), make(chan webbridge.Send, 1)}
	defer f.Close()
	f.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{
		{ID: 2, Name: "#a", Lines: []webbridge.Line{{Cursor: 6, Text: "first"}, {Cursor: 5, Text: "second"}, {Cursor: 9, Text: "third"}}},
		{ID: 4, Name: "private", Private: true, Lines: []webbridge.Line{{Cursor: 7, Text: "secret"}, {Cursor: 8, Text: "hidden"}}},
	}}})
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	req := httptest.NewRequest("POST", prefix+"login", nil)
	req.SetBasicAuth("irkki", password)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	var ticket login
	if err := json.Unmarshal(w.Body.Bytes(), &ticket); err != nil {
		t.Fatal(err)
	}
	valid := historyRequest{Epoch: s.epoch, Network: 1, Buffer: 2, Before: 9, Limit: 1}
	check := func(q historyRequest, token string, want int) HistoryPage {
		t.Helper()
		raw, _ := json.Marshal(q)
		req := httptest.NewRequest("POST", prefix+"history", strings.NewReader(string(raw)))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
		var page HistoryPage
		if want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}
	check(valid, "", 401)
	page := check(valid, ticket.Token, 200)
	if !page.HasOlder || len(page.Lines) != 1 || page.Lines[0].Cursor != 5 {
		t.Fatal(page)
	}
	q := valid
	q.Before = 5
	page = check(q, ticket.Token, 200)
	if page.HasOlder || len(page.Lines) != 1 || page.Lines[0].Cursor != 6 {
		t.Fatal(page)
	}
	q = valid
	q.Epoch = "stale"
	check(q, ticket.Token, 409)
	q = valid
	q.Network = 8
	check(q, ticket.Token, 409)
	q = valid
	q.Buffer = 4
	q.Before = 8
	check(q, ticket.Token, 409)
	q = valid
	q.Target = 5
	check(q, ticket.Token, 409)
	q = valid
	q.Before = 7
	check(q, ticket.Token, 409)
	q = valid
	q.Limit = 101
	check(q, ticket.Token, 400)
}

type controlFixture struct {
	*webbridge.Feed
	actions []webbridge.Action
}

func (f *controlFixture) Act(_ context.Context, action webbridge.Action) error {
	f.actions = append(f.actions, action)
	return nil
}

func TestRelayOptionalActions(t *testing.T) {
	for _, queries := range []bool{false, true} {
		for _, reads := range []bool{false, true} {
			f := &controlFixture{Feed: webbridge.NewFeed()}
			defer f.Close()
			f.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{
				{ID: 2, Target: 4, ReadTarget: 6, Name: "#go"},
				{ID: 3, Target: 8, ReadTarget: 9, Name: "ann", Private: true},
			}}})
			cfg := config()
			cfg.Queries, cfg.SyncReads = queries, reads
			s, err := Start(cfg, f)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			req := httptest.NewRequest("POST", prefix+"login", nil)
			req.SetBasicAuth("irkki", password)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, req)
			var ticket login
			if json.Unmarshal(w.Body.Bytes(), &ticket) != nil || ticket.Token == "" {
				t.Fatal("login failed")
			}
			check := func(path, body string, want int) {
				t.Helper()
				r := httptest.NewRequest("POST", prefix+path, strings.NewReader(body))
				r.Header.Set("Authorization", "Bearer "+ticket.Token)
				w := httptest.NewRecorder()
				before := len(f.actions)
				s.ServeHTTP(w, r)
				if w.Code != want || (want == 204) != (len(f.actions) > before) {
					t.Fatalf("queries=%t reads=%t %s %s got %d want %d", queries, reads, path, body, w.Code, want)
				}
			}
			q, r := 403, 403
			if queries {
				q = 204
				check("query", `{"network":1,"buffer":2,"target":4,"name":"ann;quit"}`, 400)
				check("query", `{"network":1,"buffer":3,"target":8,"name":"ann"}`, 409)
				check("query", `{"network":1,"buffer":2,"target":6,"name":"ann"}`, 409)
			}
			if reads {
				r = 204
				check("read", `{"network":1,"buffer":3,"target":9}`, 409)
				check("read", `{"network":1,"buffer":2,"target":5}`, 409)
				check("read", `{"network":1,"buffer":2,"target":6,"kind":"part"}`, 400)
			}
			check("query", `{"network":1,"buffer":2,"target":4,"name":"ann"}`, q)
			check("read", `{"network":1,"buffer":2,"target":6}`, r)
			snap, err := f.Snapshot(t.Context(), 0)
			rows := s.project(snap, false).Buffers
			if err != nil || (len(rows) == 2) != queries || (rows[0].ReadTarget == 6) != reads || queries && (!rows[1].Private || rows[1].ReadTarget != 0) {
				t.Fatal(rows, err)
			}
		}
	}
}
