package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/webbridge"
)

type recordingSender struct {
	*webbridge.Feed
	sent []webbridge.Send
}

func (s *recordingSender) Send(ctx context.Context, m webbridge.Send) error {
	s.sent = append(s.sent, m)
	return nil
}

func TestSendAuthorization(t *testing.T) {
	a := newAuth("http://127.0.0.1:8080", testVerifier(t))
	defer a.close()
	backend := &recordingSender{Feed: webbridge.NewFeed()}
	a.source = backend
	login := request(a, "/login", a.origin, password, nil)
	c := login.Result().Cookies()[0]
	id := a.ids()[0]
	msg := webbridge.Send{Network: 1, Buffer: 2, Target: 3, Text: "hey"}
	post := func(origin, session string, cookie *http.Cookie, body string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", a.origin+a.base+"/api/v1/send", strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("X-Irkki-Session", session)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "fixture-request-123")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
	}
	encode := func(m webbridge.Send) string {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	body := encode(msg)
	post("", id, c, body, 403)
	post("https://elsewhere.test", id, c, body, 403)
	post(a.origin, id, nil, body, 401)
	post(a.origin, "stale", c, body, 401)
	post(a.origin, id, c, body+body, 400)
	post(a.origin, id, c, strings.TrimSuffix(body, "}")+`,"command":"/quit"}`, 400)
	for _, line := range []string{"", "  ", "/join #other", " /me hi", "//quit", "/script load", "/upload file", "hi\r\n/quit", "hi\x00", "\x01ACTION hi\x01", strings.Repeat("x", 4097)} {
		invalid := msg
		invalid.Text = line
		post(a.origin, id, c, encode(invalid), 400)
	}
	if len(backend.sent) != 0 {
		t.Fatal("invalid send reached backend")
	}
	post(a.origin, id, c, body, 204)
	post(a.origin, id, c, body, 409)
	a.revoke(id)
	post(a.origin, id, c, body, 401)
	if len(backend.sent) != 1 || backend.sent[0] != msg {
		t.Fatal(backend.sent)
	}
}

type controlFixture struct {
	*webbridge.Feed
	actions []webbridge.Action
}

func (f *controlFixture) Act(_ context.Context, m webbridge.Action) error {
	f.actions = append(f.actions, m)
	return nil
}

func TestWebControlBoundary(t *testing.T) {
	a := newAuth("http://127.0.0.1:8080", testVerifier(t))
	defer a.close()
	f := &controlFixture{Feed: webbridge.NewFeed()}
	a.source = f
	cookie := request(a, "/login", a.origin, password, nil).Result().Cookies()[0]
	id := a.ids()[0]
	post := func(origin string, m webbridge.Action, want int) {
		t.Helper()
		data, _ := json.Marshal(m)
		r := httptest.NewRequest("POST", a.origin+a.base+"/api/v1/action", strings.NewReader(string(data)))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Irkki-Session", id)
		r.Header.Set("Idempotency-Key", "fixture-request-123")
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%+v got %d want %d", m, w.Code, want)
		}
	}
	m := webbridge.Action{Kind: "join", Network: 1, Target: 2, Name: "#go"}
	post("https://elsewhere.test", m, 403)
	for _, name := range []string{"#a,#b", "#a key", "#a\r\n/quit", "#a;/quit", "/script", "#a$var", "0", "-server", "#"} {
		invalid := m
		invalid.Name = name
		post(a.origin, invalid, 400)
	}
	for _, kind := range []string{"nick", "whois", "kick", "op", "voice", "deop", "devoice", "query"} {
		for _, name := range []string{"-server", "ann bob", "ann;quit", "ann|quit", "ann\n/quit", "$nick", "a,b"} {
			post(a.origin, webbridge.Action{Kind: kind, Network: 1, Buffer: 2, Target: 3, Name: name}, 400)
		}
	}
	for _, kind := range []string{"command", "upload", "read", "part", "query"} {
		invalid := m
		invalid.Kind = kind
		post(a.origin, invalid, 400)
	}
	post(a.origin, m, 204)
	post(a.origin, m, 409)
	a.revoke(id)
	post(a.origin, m, 401)
	if len(f.actions) != 1 || f.actions[0] != m {
		t.Fatal(f.actions)
	}
}
