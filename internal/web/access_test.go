package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

func TestLoginBackoffAndHistory(t *testing.T) {
	a := newAuth("http://127.0.0.1:8080", testVerifier(t))
	defer a.close()
	server := &Server{auth: a}
	now := time.Unix(100, 0)
	a.now = func() time.Time { return now }
	login := func(ip, secret string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", a.origin+a.base+"/login", strings.NewReader(url.Values{"password": {secret}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", a.origin)
		r.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh) Chrome/133.0 Safari/537.36 [red]private-agent")
		r.RemoteAddr = ip + ":1234"
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("status %d, want %d", w.Code, want)
		}
		return w
	}
	const ip = "127.0.0.1"
	for range 3 {
		login(ip, "private-guess", 401)
	}
	if got := login(ip, password, 429).Header().Get("Retry-After"); got != "2" {
		t.Fatal(got)
	}
	login(ip, password, 429)
	login("127.0.0.2", password, 303)
	now = now.Add(2 * time.Second)
	if got := login(ip, "private-guess", 401).Header().Get("Retry-After"); got != "4" {
		t.Fatal(got)
	}
	now = now.Add(4 * time.Second)
	c := login(ip, password, 303).Result().Cookies()[0]
	if c.Path != "/irkki/8080/" || c.Name != "irkki_web_8080" {
		t.Fatal("unexpected cookie scope")
	}
	now = now.Add(time.Minute)
	request(a, "/", "", "", c)
	rows := server.SessionDetails()
	if len(rows) != 2 || rows[0].Source != ip || rows[0].Client != "Chrome / macOS" || !rows[0].Last.Equal(now) || rows[0].Last.Sub(rows[0].At) != time.Minute {
		t.Fatal(rows)
	}
	events := server.Logins()
	if len(events) != 7 || events[0].ID != rows[0].ID || events[1].Result != "Incorrect password" || events[3].Result != "Throttled" {
		t.Fatal(events)
	}
	for _, secret := range []string{"private-guess", "private-agent", password, c.Value} {
		if strings.Contains(fmt.Sprint(events, rows), secret) {
			t.Fatal("sensitive value in access records")
		}
	}
	if _, ok := a.failures[ip]; ok {
		t.Fatal("successful login did not clear failures")
	}
	if server.Revoke(rows[0].ID) != 1 || len(server.SessionDetails()) != 1 || len(server.Logins()) != 7 {
		t.Fatal("revocation changed history or other sessions")
	}
	a.close()
	if len(server.Logins()) != 0 {
		t.Fatal("login history survived shutdown")
	}
}

func TestLoginBounds(t *testing.T) {
	a := newAuth("https://chat.example", Verifier{})
	now := time.Unix(100, 0)
	for i, want := range []time.Duration{0, 0, 2, 4, 8, 16, 32, 60, 60} {
		if got := a.failed("source", now); got != want*time.Second {
			t.Fatal(i, got)
		}
		now = now.Add(want * time.Second)
	}
	if a.failed("source", now.Add(failureWindow)) != 0 {
		t.Fatal("failures did not expire")
	}
	for i := range 400 {
		a.record(Access{Result: "Incorrect password", At: now, Source: fmt.Sprint(i)})
		a.failed(fmt.Sprint(i), now)
	}
	if len(a.events) != maxEvents || a.events[0].Source != "300" || len(a.failures) > maxSources {
		t.Fatal("unbounded access history")
	}
}

func TestProxyIPOptIn(t *testing.T) {
	if _, _, err := endpoint(core.WebSettings{Listen: "127.0.0.1", Port: 8080, TrustProxyIP: true}); err == nil {
		t.Fatal("trusted forwarded IP on plain HTTP")
	}
	a := newAuth("https://chat.example:8443", Verifier{})
	if a.cookie != "__Host-irkki_web_8443" || a.base != "" {
		t.Fatal("unexpected HTTPS scope")
	}
	r := httptest.NewRequest(http.MethodPost, a.origin+"/login", nil)
	r.RemoteAddr = "127.0.0.1:9000"
	r.Header.Set("X-Forwarded-For", "100.64.0.2")
	if a.sourceIP(r) != "127.0.0.1" {
		t.Fatal("trusted header by default")
	}
	a.proxyIP = true
	if a.sourceIP(r) != "100.64.0.2" {
		t.Fatal("missing proxy address")
	}
	for _, bad := range []string{"100.64.0.2, 100.64.0.3", "[red]tag", "fe80::1%scope", "example.org"} {
		r.Header.Set("X-Forwarded-For", bad)
		if a.sourceIP(r) != "127.0.0.1" {
			t.Fatal("accepted ambiguous address")
		}
	}
	r.Header.Set("X-Forwarded-For", "100.64.0.2")
	r.Header.Add("X-Forwarded-For", "100.64.0.3")
	if a.sourceIP(r) != "127.0.0.1" {
		t.Fatal("accepted duplicate headers")
	}
}

func TestListenerCookiePaths(t *testing.T) {
	a := newAuth("http://127.0.0.1:8080", Verifier{})
	other := newAuth("http://127.0.0.1:8081", Verifier{})
	if a.cookie == other.cookie || a.base == other.base {
		t.Fatal("listener collision")
	}
	for path, want := range map[string]int{"/": 307, "/irkki/8080/": 200, "/irkki/8081/": 404, "/api/v1/state": 404} {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", a.origin+path, nil))
		if w.Code != want || (want == 307 && w.Header().Get("Location") != "/irkki/8080/") {
			t.Fatal(path, w.Code)
		}
	}
}
