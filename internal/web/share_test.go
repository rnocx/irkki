package web

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/webbridge"
)

func fakeSharing(t *testing.T, a *auth) *atomic.Int32 {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		data, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/script.php":
			if !strings.Contains(string(data), "fixture text") {
				t.Error("missing file bytes")
			}
			fmt.Fprint(w, "fixtureCode")
		case "/bin/":
			if strings.Contains(string(data), "fixture text") || !strings.Contains(string(data), "\"ct\"") {
				t.Error("expected encrypted paste")
			}
			fmt.Fprint(w, "{\"status\":0,\"id\":\"fixtureCode\",\"deletetoken\":\"secret\"}")
		case "/resources/internals/api.php":
			fmt.Fprint(w, "https://example.test/fixtureCode")
		default:
			t.Error("unexpected upload path", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	a.sharing = newSharing(core.SharingDefaults{Service: "Jirafeau", Jirafeau: server.URL, Litterbox: server.URL, PrivateBin: server.URL + "/bin"})
	a.sharing.client = server.Client()
	return &calls
}

func TestBrowserSharing(t *testing.T) {
	a := newAuth("http://127.0.0.1:8080", testVerifier(t))
	defer a.close()
	calls := fakeSharing(t, a)
	backend := &recordingSender{Feed: webbridge.NewFeed()}
	defer backend.Close()
	backend.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{{ID: 2, Target: 3}}}})
	a.source = backend
	cookie := request(a, "/login", a.origin, password, nil).Result().Cookies()[0]
	id := a.ids()[0]
	post := func(key, session, metadata string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", a.origin+a.base+"/api/v1/upload", strings.NewReader(metadata+"\nfixture text"))
		r.AddCookie(cookie)
		r.Header.Set("Origin", a.origin)
		r.Header.Set("Content-Type", "application/octet-stream")
		r.Header.Set("X-Irkki-Session", session)
		r.Header.Set("Idempotency-Key", "fixture-request-"+key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "secret") || (want == 200 && !strings.Contains(w.Body.String(), "fixtureCode")) {
			t.Fatalf("%s: got %d %s, want %d", key, w.Code, w.Body, want)
		}
	}
	file := "{\"Network\":1,\"Buffer\":2,\"Target\":3,\"Name\":\"file.txt\",\"Service\":\"Jirafeau\",\"Expiry\":\"day\"}"
	post("no-session", "", file, 401)
	post("stale", id, strings.Replace(file, "3", "4", 1), 409)
	post("path", id, strings.Replace(file, "file.txt", "../file.txt", 1), 400)
	post("url", id, strings.Replace(file, "{", "{\"Endpoint\":\"https://example.org\",", 1), 400)
	post("expiry", id, strings.Replace(file, "day", "never", 1), 400)
	if calls.Load() != 0 {
		t.Fatal("invalid request reached service")
	}
	post("ok", id, file, 200)
	post("ok", id, file, 409)
	post("litter", id, strings.NewReplacer("Jirafeau", "Litterbox", "day", "24h").Replace(file), 200)
	post("paste", id, "{\"Network\":1,\"Buffer\":2,\"Target\":3,\"Service\":\"PrivateBin\",\"Expiry\":\"1day\",\"Burn\":true}", 200)
	if calls.Load() != 3 || len(backend.sent) > 0 {
		t.Fatal("unexpected upload or chat send")
	}
}
