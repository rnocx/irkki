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
		if i < 10 && w.Code != 401 || i == 10 && w.Code != 429 {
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
		{`{"network":1,"buffer":2,"target":4,"text":"hi","peer":"alice"}`, 400},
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
