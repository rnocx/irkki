package web

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

const password = "fixture password"

func testVerifier(t *testing.T) Verifier {
	t.Helper()
	raw, err := NewPassword(password)
	if err != nil || strings.Contains(raw, password) {
		t.Fatal("password encoding", err)
	}
	v, err := ParseVerifier(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestWebSettings(t *testing.T) {
	for _, c := range []core.WebSettings{
		{Listen: "0.0.0.0", Port: 80}, {Listen: "localhost", Port: 80}, {Listen: "::", Port: 80},
		{Listen: "127.0.0.1", Port: 0}, {Listen: "127.0.0.1", Port: 65536},
		{Listen: "127.0.0.1", Port: 80, HTTPSOrigin: "http://example.org"},
		{Listen: "127.0.0.1", Port: 80, HTTPSOrigin: "https://example.org/path"},
	} {
		if _, _, err := endpoint(c); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	if _, origin, err := endpoint(core.WebSettings{Listen: "::1", Port: 8080}); err != nil || origin != "http://[::1]:8080" {
		t.Fatal(origin, err)
	}
	if _, err := NewPassword("short"); err == nil {
		t.Fatal("accepted short password")
	}
	if _, err := ParseVerifier(prefix + "bad$record"); err == nil {
		t.Fatal("accepted malformed verifier")
	}
	if _, err := Start(core.DefaultWebSettings(), Verifier{}, nil); err == nil {
		t.Fatal("started without a verifier")
	}
}

func TestServerLifecycle(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c := core.DefaultWebSettings()
	c.Port = l.Addr().(*net.TCPAddr).Port
	v := testVerifier(t)
	if s, err := Start(c, v, nil); err == nil {
		s.Stop()
		t.Fatal("occupied port")
	}
	l.Close()
	for range 2 {
		s, err := Start(c, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Stop()
		if !s.Running() || s.Origin != "http://"+l.Addr().String() {
			t.Fatal(s.Origin)
		}
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get(s.Origin + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || !strings.Contains(string(body), "Sign in") || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal(string(body), err)
		}
		conn, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(conn, "POST /login HTTP/1.1\r\nHost: "+l.Addr().String()+"\r\n")
		s.Stop()
		s.Stop()
		conn.SetReadDeadline(time.Now().Add(time.Second))
		_, err = conn.Read(make([]byte, 1))
		conn.Close()
		if e, ok := err.(net.Error); err == nil || ok && e.Timeout() || s.Running() {
			t.Fatal("connection not closed", err)
		}
	}
}

func request(a *auth, path, origin, secret string, cookie *http.Cookie) *httptest.ResponseRecorder {
	method := "POST"
	if path == "/" {
		method = "GET"
	}
	r := httptest.NewRequest(method, a.origin+a.base+path, strings.NewReader(url.Values{"password": {secret}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func TestBrowserSessions(t *testing.T) {
	a := newAuth("https://chat.example", testVerifier(t))
	now := time.Unix(100, 0)
	a.now = func() time.Time { return now }
	login := func() *http.Cookie {
		w := request(a, "/login", a.origin, password, nil)
		if w.Code != 303 {
			t.Fatal(w.Code, w.Body)
		}
		c := w.Result().Cookies()[0]
		if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
			t.Fatal("cookie flags")
		}
		return c
	}
	signedIn := func(c *http.Cookie) bool {
		return strings.Contains(request(a, "/", "", "", c).Body.String(), "Signed in")
	}
	for _, origin := range []string{"", "null", "https://other.example"} {
		if w := request(a, "/login", origin, password, nil); w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
	r := httptest.NewRequest("GET", "http://other.example/", nil)
	r.Header.Set("X-Forwarded-Host", a.host)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("trusted forwarded host")
	}
	if request(a, "/login", a.origin, "wrong", nil).Code != 401 {
		t.Fatal("password accepted")
	}
	one, two := login(), login()
	if signedIn(nil) || signedIn(&http.Cookie{Name: a.cookie, Value: "forged"}) || !signedIn(one) || !signedIn(two) {
		t.Fatal("cookie validation")
	}
	if request(a, "/logout", "", "", two).Code != 403 || !signedIn(two) {
		t.Fatal("cross-origin logout")
	}
	id := a.sessions[one.Value].id
	if len(a.ids()) != 2 || strings.Contains(strings.Join(a.ids(), ""), one.Value) || a.revoke(id) != 1 || signedIn(one) || !signedIn(two) {
		t.Fatal("selective revocation")
	}
	if request(a, "/logout", a.origin, "", two).Code != 303 || signedIn(two) {
		t.Fatal("logout")
	}
	idle := login()
	now = now.Add(idleLimit)
	if signedIn(idle) {
		t.Fatal("idle expiry")
	}
	active := login()
	for range 95 {
		now = now.Add(15 * time.Minute)
		if !signedIn(active) {
			t.Fatal("premature expiry")
		}
	}
	now = now.Add(15 * time.Minute)
	if signedIn(active) {
		t.Fatal("absolute expiry")
	}
	last := login()
	if a.revoke("all") != 1 || signedIn(last) {
		t.Fatal("revoke all")
	}
	a.attempts = 10
	if request(a, "/login", a.origin, password, nil).Code != 429 {
		t.Fatal("throttle")
	}
	now = now.Add(time.Minute)
	final := login()
	a.close()
	if signedIn(final) || len(a.ids()) != 0 {
		t.Fatal("shutdown")
	}
}
