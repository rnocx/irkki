package web

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/webbridge"
	"golang.org/x/net/websocket"
)

func TestLiveViews(t *testing.T) {
	srv := httptest.NewUnstartedServer(nil)
	origin := "http://" + srv.Listener.Addr().String()
	a := newAuth(origin, testVerifier(t))
	feed := webbridge.NewFeed()
	defer feed.Close()
	a.source = feed
	srv.Config.Handler = a
	srv.Start()
	defer srv.Close()
	defer a.close()
	publish := func(body string) {
		feed.Publish([]webbridge.Network{
			{ID: 1, Name: "one", Buffers: []webbridge.Buffer{{ID: 2, Name: "#go", Topic: "topic", Members: []webbridge.Member{{Nick: "ann"}}, Lines: []webbridge.Line{{Text: body}}}}},
			{ID: 3, Name: "two", Buffers: []webbridge.Buffer{{ID: 4, Name: "#go", Topic: "other", Members: []webbridge.Member{{Nick: "tom"}}, Lines: []webbridge.Line{{Text: "elsewhere"}}}}},
		})
	}
	publish("hello")
	login := func() *http.Cookie {
		w := request(a, "/login", origin, password, nil)
		if w.Code != 303 {
			t.Fatal(w.Code)
		}
		return w.Result().Cookies()[0]
	}
	one, two := login(), login()
	get := func(c *http.Cookie, path string, code int) string {
		t.Helper()
		r := httptest.NewRequest("GET", origin+a.base+path, nil)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != code || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(path, w.Code)
		}
		return w.Body.String()
	}
	const first = "/api/v1/state?network=1&buffer=2"
	const second = "/api/v1/state?network=3&buffer=4"
	get(nil, first, 401)
	get(nil, "/api/v1/state?highlights=1", 401)
	get(one, first+"&highlights=1", 400)
	get(one, "/api/v1/state?highlights=1&saved=10", 400)
	if body := get(one, "/api/v1/state?highlights=1", 200); strings.Contains(body, "hello") || strings.Contains(body, "elsewhere") {
		t.Fatal("unhighlighted text in highlights")
	}
	get(one, "/api/v1/live", 403)
	get(one, "/api/v1/state?buffer=2", 400)
	get(one, first+"&limit=0", 400)
	get(one, first+"&limit=1001", 400)
	get(nil, first+"&saved=100&target=3", 401)
	get(one, first+"&saved=100&target=3", 400) // This feed has no disk access.
	get(one, first+"&saved=2001&target=3", 400)
	for _, path := range []string{"/api/v1/state", "/api/v1/state?network=3&buffer=2"} {
		data := get(one, path, 200)
		if strings.Contains(data, "hello") || strings.Contains(data, "elsewhere") || strings.Contains(data, "ann") {
			t.Fatal("unselected data", data)
		}
	}
	dial := func(c *http.Cookie, from string) (*websocket.Conn, error) {
		cfg, err := websocket.NewConfig("ws"+strings.TrimPrefix(origin, "http")+a.base+"/api/v1/live", from)
		if err != nil {
			t.Fatal(err)
		}
		if c != nil {
			cfg.Header.Set("Cookie", c.String())
		}
		return websocket.DialConfig(cfg)
	}
	if ws, err := dial(nil, origin); err == nil {
		ws.Close()
		t.Fatal("anonymous socket")
	}
	if ws, err := dial(one, "http://invalid.example"); err == nil {
		ws.Close()
		t.Fatal("wrong origin")
	}
	open := func(c *http.Cookie) *websocket.Conn {
		ws, err := dial(c, origin)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	read := func(ws *websocket.Conn, want uint64) {
		t.Helper()
		ws.SetReadDeadline(time.Now().Add(3 * time.Second))
		var got uint64
		err := websocket.JSON.Receive(ws, &got)
		if want == 0 {
			if e, ok := err.(net.Error); err == nil || ok && e.Timeout() {
				t.Fatal("stream still connected", err)
			}
		} else if err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	left, right := open(one), open(two)
	read(left, 1)
	read(right, 1)
	publish("new")
	read(left, 2)
	read(right, 2)
	var snap webbridge.Snapshot
	if err := json.Unmarshal([]byte(get(one, first, 200)), &snap); err != nil {
		t.Fatal(err)
	}
	b, ok := snap.Lookup(1, 2)
	if !ok || snap.Revision != 2 || b.Lines[0].Text != "new" || b.Members[0].Nick != "ann" || b.Topic != "topic" {
		t.Fatal(snap)
	}
	if raw := get(two, second, 200); !strings.Contains(raw, "elsewhere") || strings.Contains(raw, "ann") {
		t.Fatal(raw)
	}
	a.revoke(a.sessions[one.Value].id)
	read(left, 0)
	get(one, first, 401)
	if ws, err := dial(one, origin); err == nil {
		ws.Close()
		t.Fatal("revoked reconnect")
	}
	publish("still connected")
	read(right, 3)
	extra := open(two)
	read(extra, 3)
	if err := websocket.Message.Send(extra, strings.Repeat("x", 1024)); err != nil {
		t.Fatal(err)
	}
	read(extra, 0)
	if w := request(a, "/logout", origin, "", two); w.Code != 303 {
		t.Fatal(w.Code)
	}
	read(right, 0)
}
