package script

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// approve plays the user clicking Allow for whatever the script asks.
func approve(t *testing.T, m *Manager, name string) {
	t.Helper()
	err := m.Load(name)
	var ae *ApprovalError
	if !errors.As(err, &ae) {
		if err == nil {
			m.Unload(name)
		}
		t.Fatalf("%s: expected an approval prompt, got %v", name, err)
	}
	if err := m.Approve(ae.Header); err != nil {
		t.Fatal(err)
	}
}

func header(perms, hosts string) string {
	h := "--[[irkki\npermissions = [" + perms + "]\n"
	if hosts != "" {
		h += "hosts = [" + hosts + "]\n"
	}
	return h + "]]\n"
}

func TestApprovalIsRequiredAndSaved(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{
		"plain.lua":  `x = 1`,
		"logger.lua": header(`"log"`, "") + `x = 1`,
	})
	loadAll(t, m, "plain") // no permission, no prompt
	var ae *ApprovalError
	if err := m.Load("logger"); !errors.As(err, &ae) || ae.Header.Name != "logger" || ae.Header.Describe() != "log" {
		t.Fatalf("got %v", err)
	}
	if len(m.Scripts()) != 1 {
		t.Fatal("script ran without approval")
	}
	if err := m.Enable("logger"); !errors.As(err, &ae) {
		t.Fatalf("enable without approval: %v", err)
	}
	m2 := NewManager(m.Root, nil)
	m2.LoadEnabled()
	if len(m2.Scripts()) != 0 {
		t.Fatal("enable was saved before approval")
	}
	if err := m.Approve(ae.Header); err != nil {
		t.Fatal(err)
	}
	loadAll(t, m, "logger")
	st, err := os.Stat(filepath.Join(m.Root, "approvals.json"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("approvals file: %v %v", err, st)
	}
	m3 := NewManager(m.Root, nil)
	t.Cleanup(m3.Close)
	if err := m3.Load("logger"); err != nil {
		t.Fatalf("approval not remembered: %v", err)
	}
}

func TestApprovalIsAskedAgainForMore(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"s.lua": header(`"net"`, `"a.example"`) + `x = 1`})
	approve(t, m, "s")
	loadAll(t, m, "s")
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(m.Root, "s.lua"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		m.Unload("s")
	}
	// An extra host.
	write(header(`"net"`, `"a.example", "b.example"`) + `x = 1`)
	var ae *ApprovalError
	if err := m.Load("s"); !errors.As(err, &ae) {
		t.Fatalf("new host did not ask: %v", err)
	}
	// An extra permission.
	write(header(`"net", "log"`, `"a.example"`) + `x = 1`)
	if err := m.Load("s"); !errors.As(err, &ae) {
		t.Fatalf("new permission did not ask: %v", err)
	}
	// Less than before is fine.
	write(header(`"net"`, `"a.example"`) + `x = 1`)
	if err := m.Load("s"); err != nil {
		t.Fatalf("same request asked again: %v", err)
	}
	// A different host in place of the old one is more, not less.
	m.Unload("s")
	write(header(`"net"`, `"evil.example"`) + `x = 1`)
	if err := m.Load("s"); !errors.As(err, &ae) {
		t.Fatalf("swapped host did not ask: %v", err)
	}
}

func TestApproveRecordsExactlyWhatWasShown(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"s.lua": header(`"log"`, "") + `x = 1`})
	var ae *ApprovalError
	errors.As(m.Load("s"), &ae)
	shown := ae.Header
	// The file changes after the prompt but before the answer.
	os.WriteFile(filepath.Join(m.Root, "s.lua"), []byte(header(`"log", "net"`, `"x.example"`)+`x = 1`), 0o600)
	if err := m.Approve(shown); err != nil {
		t.Fatal(err)
	}
	if err := m.Load("s"); !errors.As(err, &ae) {
		t.Fatalf("approval for the old header covered the new one: %v", err)
	}
}

func TestApproveRejectsBogusHeaders(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"s.lua": `x = 1`})
	for _, h := range []Header{
		{Name: "../s", Permissions: []string{"log"}},
		{Name: "s", Permissions: []string{"exec"}},
		{Name: "s", Permissions: []string{"net"}},
		{Name: "missing", Permissions: []string{"log"}},
	} {
		if err := m.Approve(h); err == nil {
			t.Errorf("accepted %+v", h)
		}
	}
}

func TestRevoke(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"s.lua": header(`"log"`, "") + `x = 1`})
	approve(t, m, "s")
	loadAll(t, m, "s")
	if err := m.Revoke("s"); err != nil {
		t.Fatal(err)
	}
	if len(m.Scripts()) != 0 {
		t.Fatal("still running after revoke")
	}
	var ae *ApprovalError
	if err := m.Load("s"); !errors.As(err, &ae) {
		t.Fatalf("revoked script loaded: %v", err)
	}
	if err := m.Revoke("s"); err == nil {
		t.Fatal("revoking twice should fail")
	}
}

func TestListShowsPendingApproval(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"s.lua": header(`"log"`, "") + `x = 1`, "p.lua": `x = 1`})
	for _, i := range m.List() {
		if i.NeedsOK != (i.Name == "s") {
			t.Errorf("%s NeedsOK = %v", i.Name, i.NeedsOK)
		}
	}
}

func TestLoadEnabledSkipsUnapproved(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"s.lua": header(`"log"`, "") + `x = 1`})
	approve(t, m, "s")
	if err := m.Enable("s"); err != nil {
		t.Fatal(err)
	}
	m.Close()
	os.Remove(filepath.Join(m.Root, "approvals.json"))
	k := &sink{}
	m2 := NewManager(m.Root, k.report)
	t.Cleanup(m2.Close)
	m2.LoadEnabled()
	if len(m2.Scripts()) != 0 || !strings.Contains(k.all(), "needs approval") {
		t.Fatalf("scripts=%d report=%q", len(m2.Scripts()), k.all())
	}
}

// --- irkki.log ---

func logDir(m *Manager, name string) string { return filepath.Join(m.Root, "logs", name) }

func TestLogWritesInsideItsFolder(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"l.lua": header(`"log"`, "") + `
irkki.log("chat.log", "first")
irkki.log("chat.log", "second")
irkki.log("other-1.txt", "x")`})
	approve(t, m, "l")
	loadAll(t, m, "l")
	b, err := os.ReadFile(filepath.Join(logDir(m, "l"), "chat.log"))
	if err != nil || string(b) != "first\nsecond\n" {
		t.Fatalf("%q %v", b, err)
	}
	st, _ := os.Stat(filepath.Join(logDir(m, "l"), "chat.log"))
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
	if d, _ := os.Stat(logDir(m, "l")); d.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v", d.Mode())
	}
}

func TestLogNamesAndLinesAreChecked(t *testing.T) {
	bad := []string{`"../x", "l"`, `"a/b", "l"`, `"", "l"`, `".hidden", "l"`, `"a..b", "l"`, `"a\\b", "l"`,
		`"..", "l"`, `string.rep("a", 80), "l"`, `"x\0y", "l"`, `"/etc/passwd", "l"`, `"ok", "two\nlines"`, `"ok", "cr\r"`,
		`"ok", string.rep("x", 5000)`}
	for _, args := range bad {
		m, _, _ := withHost(t, map[string]string{"l.lua": header(`"log"`, "") + `irkki.log(` + args + `)`})
		approve(t, m, "l")
		if err := m.Load("l"); err == nil {
			t.Errorf("accepted irkki.log(%s)", args)
		}
	}
	// Nothing was written outside the script's folder.
	m, _, _ := withHost(t, map[string]string{"l.lua": header(`"log"`, "") + `pcall(irkki.log, "../escape", "x")`})
	approve(t, m, "l")
	loadAll(t, m, "l")
	if _, err := os.Stat(filepath.Join(m.Root, "logs", "escape")); err == nil {
		t.Fatal("escaped the folder")
	}
}

func TestLogRefusesSymlinks(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"l.lua": header(`"log"`, "") + `irkki.log("link", "pwned")`})
	approve(t, m, "l")
	outside := filepath.Join(t.TempDir(), "outside")
	os.WriteFile(outside, []byte("safe\n"), 0o600)
	os.MkdirAll(logDir(m, "l"), 0o700)
	if err := os.Symlink(outside, filepath.Join(logDir(m, "l"), "link")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := m.Load("l"); err == nil {
		t.Fatal("write through a symlink succeeded")
	}
	if b, _ := os.ReadFile(outside); string(b) != "safe\n" {
		t.Fatalf("outside file changed: %q", b)
	}
	// A symlinked log folder pointing elsewhere is no way out either.
	m2, _, _ := withHost(t, map[string]string{"l.lua": header(`"log"`, "") + `irkki.log("f", "pwned")`})
	approve(t, m2, "l")
	target := t.TempDir()
	os.MkdirAll(filepath.Join(m2.Root, "logs"), 0o700)
	if err := os.Symlink(target, filepath.Join(m2.Root, "logs", "l")); err == nil {
		m2.Load("l") // may follow the folder link the user themselves created; it must not escape upward
		if _, err := os.Stat(filepath.Join(target, "..", "f")); err == nil {
			t.Fatal("escaped upward")
		}
	}
}

func TestLogFileSizeCap(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"l.lua": header(`"log"`, "") + `irkki.log("big", "more")`})
	approve(t, m, "l")
	os.MkdirAll(logDir(m, "l"), 0o700)
	f, _ := os.Create(filepath.Join(logDir(m, "l"), "big"))
	f.Truncate(maxLogFile)
	f.Close()
	if err := m.Load("l"); err == nil || !strings.Contains(err.Error(), "full") {
		t.Fatalf("got %v", err)
	}
}

func TestPermissionedFunctionsRefuseWithoutPermission(t *testing.T) {
	for _, body := range []string{`irkki.log("a", "b")`, `irkki.http("http://x.example/", {}, function() end)`} {
		m, _, _ := withHost(t, map[string]string{"p.lua": body})
		err := m.Load("p")
		if err == nil || !strings.Contains(err.Error(), "needs the") {
			t.Errorf("%s: %v", body, err)
		}
	}
	// Having only one of the two permissions does not unlock the other.
	m, _, _ := withHost(t, map[string]string{"p.lua": header(`"log"`, "") + `irkki.http("http://x.example/", {}, function() end)`})
	approve(t, m, "p")
	if err := m.Load("p"); err == nil || !strings.Contains(err.Error(), "needs the") {
		t.Errorf("log granted http: %v", err)
	}
}

// --- irkki.http ---

func newManagerForHTTP(t *testing.T, hosts string, body string) (*Manager, *fakeHost) {
	t.Helper()
	m, h, _ := withHost(t, map[string]string{"h.lua": header(`"net"`, hosts) + body})
	m.allowAnyPort = true
	approve(t, m, "h")
	return m, h
}

func waitNotes(t *testing.T, h *fakeHost, n int) []string {
	t.Helper()
	for i := 0; i < 300; i++ {
		h.mu.Lock()
		got := append([]string(nil), h.notes...)
		h.mu.Unlock()
		if len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	t.Fatalf("waiting for %d notes, have %q", n, h.notes)
	return nil
}

func serve(t *testing.T, fn http.HandlerFunc) *url.URL {
	t.Helper()
	srv := httptest.NewServer(fn)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u
}

func TestHTTPGetAndPost(t *testing.T) {
	var gotBody, gotAuth, gotUA, gotMethod string
	u := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody, gotAuth, gotUA, gotMethod = string(b), r.Header.Get("Authorization"), r.Header.Get("User-Agent"), r.Method
		w.Header().Set("X-Thing", "a")
		w.WriteHeader(201)
		fmt.Fprint(w, "hello")
	})
	m, h := newManagerForHTTP(t, `"127.0.0.1"`, fmt.Sprintf(`
irkki.http(%q, {}, function(err, r)
  irkki.notify(table.concat({tostring(err), r.status, r.body, r.headers["x-thing"]}, "|"))
  irkki.http(%q, {method = "post", body = "payload", headers = {Authorization = "Bearer t"}}, function(err, r)
    irkki.notify("post " .. tostring(err) .. " " .. r.status)
  end)
end)`, u.String()+"/a", u.String()+"/b"))
	loadAll(t, m, "h")
	notes := waitNotes(t, h, 2)
	if notes[0] != "nil|201|hello|a" || notes[1] != "post nil 201" {
		t.Fatalf("notes = %q", notes)
	}
	if gotBody != "payload" || gotAuth != "Bearer t" || gotMethod != "POST" || !strings.HasPrefix(gotUA, "Irkki-script/") {
		t.Fatalf("server saw %q %q %q %q", gotBody, gotAuth, gotMethod, gotUA)
	}
}

func TestHTTPRefusesUnapprovedHostsAndBadURLs(t *testing.T) {
	var hits atomic.Int32
	u := serve(t, func(w http.ResponseWriter, r *http.Request) { hits.Add(1) })
	cases := map[string]string{
		"other host":  "http://localhost:" + u.Port() + "/",
		"userinfo":    "http://user:pw@127.0.0.1:" + u.Port() + "/",
		"ftp":         "ftp://127.0.0.1/",
		"file":        "file:///etc/passwd",
		"no host":     "http:///x",
		"garbage":     "::::",
		"ip variant":  "http://2130706433:" + u.Port() + "/",
		"suffix host": "http://127.0.0.1.evil.example:" + u.Port() + "/",
	}
	for name, target := range cases {
		m, h := newManagerForHTTP(t, `"127.0.0.1"`, fmt.Sprintf(`
irkki.http(%q, {}, function(err, r) irkki.notify(tostring(err) .. "|" .. tostring(r)) end)`, target))
		loadAll(t, m, "h")
		notes := waitNotes(t, h, 1)
		if !strings.HasSuffix(notes[0], "|nil") || strings.HasPrefix(notes[0], "nil") {
			t.Errorf("%s: %q", name, notes[0])
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests reached the server", hits.Load())
	}
}

func TestHTTPOnlyDefaultPorts(t *testing.T) {
	u := serve(t, func(w http.ResponseWriter, r *http.Request) {})
	m, h, _ := withHost(t, map[string]string{"h.lua": header(`"net"`, `"127.0.0.1"`) + fmt.Sprintf(
		`irkki.http(%q, {}, function(err) irkki.notify(tostring(err)) end)`, u.String())})
	approve(t, m, "h")
	loadAll(t, m, "h")
	if n := waitNotes(t, h, 1); !strings.Contains(n[0], "ports 80 and 443") {
		t.Fatalf("%q", n)
	}
}

func TestHTTPRedirectsStayInsideTheApprovedHosts(t *testing.T) {
	var evil atomic.Int32
	e := serve(t, func(w http.ResponseWriter, r *http.Request) { evil.Add(1) })
	ok := serve(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "landed") })
	r := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bad":
			http.Redirect(w, r, "http://localhost:"+e.Port()+"/x", 302)
		case "/good":
			http.Redirect(w, r, ok.String()+"/y", 302)
		case "/loop":
			http.Redirect(w, r, "/loop", 302)
		}
	})
	m, h := newManagerForHTTP(t, `"127.0.0.1"`, fmt.Sprintf(`
for _, p in ipairs{"/bad", "/good", "/loop"} do
  irkki.http(%q .. p, {}, function(err, r) irkki.notify(p .. " " .. tostring(err) .. " " .. (r and r.body or "-")) end)
end`, r.String()))
	loadAll(t, m, "h")
	notes := strings.Join(waitNotes(t, h, 3), "\n")
	if evil.Load() != 0 {
		t.Fatal("redirect reached an unapproved host")
	}
	for _, want := range []string{"/bad ", "not approved", "/good nil landed", "too many redirects"} {
		if !strings.Contains(notes, want) {
			t.Errorf("missing %q in\n%s", want, notes)
		}
	}
}

func TestHTTPResponseCap(t *testing.T) {
	u := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			w.Write(make([]byte, maxResponse))
			return
		}
		w.Write(make([]byte, maxResponse+1))
	})
	m, h := newManagerForHTTP(t, `"127.0.0.1"`, fmt.Sprintf(`
irkki.http(%q, {}, function(err, r) irkki.notify("ok " .. tostring(err) .. " " .. #r.body) end)
irkki.http(%q, {}, function(err, r) irkki.notify("big " .. tostring(err)) end)`, u.String()+"/ok", u.String()+"/big"))
	loadAll(t, m, "h")
	notes := strings.Join(waitNotes(t, h, 2), "\n")
	if !strings.Contains(notes, fmt.Sprintf("ok nil %d", maxResponse)) || !strings.Contains(notes, "big response is larger") {
		t.Fatalf("notes:\n%s", notes)
	}
}

func TestHTTPRejectsBadOptions(t *testing.T) {
	for _, opts := range []string{
		`{method = "TRACE"}`, `{method = 5}`, `{body = 5}`, `{headers = "x"}`,
		`{headers = {["X\r\nEvil"] = "1"}}`, `{headers = {A = "x\r\nB: 1"}}`, `{headers = {Host = "evil"}}`,
		`{headers = {["Content-Length"] = "5"}}`, `{headers = {[1] = "x"}}`, `{headers = {a = 1}}`,
		`{body = string.rep("x", 300000)}`,
	} {
		m, _ := newManagerForHTTP(t, `"127.0.0.1"`, `irkki.http("http://127.0.0.1/", `+opts+`, function() end)`)
		if err := m.Load("h"); err == nil {
			t.Errorf("accepted options %s", opts)
		}
	}
	m, _ := newManagerForHTTP(t, `"127.0.0.1"`, `irkki.http("http://127.0.0.1/", {})`)
	if err := m.Load("h"); err == nil {
		t.Error("accepted a call with no callback")
	}
}

func TestHTTPInFlightCap(t *testing.T) {
	release := make(chan struct{})
	u := serve(t, func(w http.ResponseWriter, r *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	m, _ := newManagerForHTTP(t, `"127.0.0.1"`, fmt.Sprintf(`
for i = 1, 4 do irkki.http(%q, {}, function() end) end
assert(not pcall(irkki.http, %q, {}, function() end))`, u.String(), u.String()))
	loadAll(t, m, "h")
}

func TestHTTPUnloadCancelsPendingRequests(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	u := serve(t, func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	t.Cleanup(func() { close(release) })
	m, h := newManagerForHTTP(t, `"127.0.0.1"`, fmt.Sprintf(
		`irkki.http(%q, {}, function(err) irkki.notify("late " .. tostring(err)) end)`, u.String()))
	loadAll(t, m, "h")
	<-started
	m.Unload("h")
	time.Sleep(150 * time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.notes) != 0 {
		t.Fatalf("callback ran after unload: %q", h.notes)
	}
}

func TestHTTPIgnoresProxyEnvironment(t *testing.T) {
	var proxied atomic.Int32
	proxy := serve(t, func(w http.ResponseWriter, r *http.Request) { proxied.Add(1) })
	t.Setenv("HTTP_PROXY", proxy.String())
	t.Setenv("http_proxy", proxy.String())
	t.Setenv("NO_PROXY", "")
	u := serve(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "direct") })
	m, h := newManagerForHTTP(t, `"127.0.0.1"`, fmt.Sprintf(
		`irkki.http(%q, {}, function(err, r) irkki.notify(tostring(err) .. (r and r.body or "")) end)`, u.String()))
	loadAll(t, m, "h")
	if n := waitNotes(t, h, 1); n[0] != "nildirect" || proxied.Load() != 0 {
		t.Fatalf("notes %q, proxied %d", n, proxied.Load())
	}
}

func TestHTTPPublicNamesCannotResolveInward(t *testing.T) {
	var hits atomic.Int32
	u := serve(t, func(w http.ResponseWriter, r *http.Request) { hits.Add(1) })
	for _, answer := range []string{"127.0.0.1", "10.1.2.3", "192.168.0.9", "169.254.169.254", "::1", "100.64.0.1", "::ffff:127.0.0.1", "0.0.0.0", "fd00::1"} {
		m, h := newManagerForHTTP(t, `"api.example"`, fmt.Sprintf(
			`irkki.http("http://api.example:%s/", {}, function(err) irkki.notify(tostring(err)) end)`, u.Port()))
		m.Resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr(answer)}, nil
		}
		loadAll(t, m, "h")
		if n := waitNotes(t, h, 1); !strings.Contains(n[0], "private or loopback") {
			t.Errorf("answer %s: %q", answer, n)
		}
	}
	if hits.Load() != 0 {
		t.Fatal("a public name reached a private address")
	}
}

func TestHTTPResolvedAddressIsTheOneDialed(t *testing.T) {
	u := serve(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, r.Host) })
	var lookups atomic.Int32
	// The approved local name resolves to the test server; the Host header keeps the name.
	m, h := newManagerForHTTP(t, `"app.local"`, fmt.Sprintf(
		`irkki.http("http://app.local:%s/", {}, function(err, r) irkki.notify(tostring(err) .. "|" .. (r and r.body or "")) end)`, u.Port()))
	m.Resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
		lookups.Add(1)
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	loadAll(t, m, "h")
	if n := waitNotes(t, h, 1); n[0] != "nil|app.local:"+u.Port() || lookups.Load() != 1 {
		t.Fatalf("%q lookups=%d", n, lookups.Load())
	}
}

func TestBlockedAddressTable(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "127.255.0.1": true, "::1": true, "10.0.0.1": true, "172.16.0.1": true, "172.31.255.1": true,
		"192.168.1.1": true, "169.254.1.1": true, "fe80::1": true, "fc00::1": true, "0.0.0.0": true, "0.1.2.3": true,
		"100.64.0.1": true, "100.127.255.255": true, "224.0.0.1": true, "ff02::1": true, "::": true,
		"::ffff:10.0.0.1": true, "198.18.0.1": true, "192.0.0.1": true, "64:ff9b::7f00:1": true,
		"93.184.216.34": false, "8.8.8.8": false, "172.32.0.1": false, "100.128.0.1": false, "2606:4700::1111": false,
	} {
		if got := blockedIP(netip.MustParseAddr(addr)); got != want {
			t.Errorf("blockedIP(%s) = %v, want %v", addr, got, want)
		}
	}
	for host, want := range map[string]bool{
		"localhost": true, "LOCALHOST": true, "a.localhost": true, "printer.local": true, "nas.lan": true, "x.internal": true,
		"router.home.arpa": true, "127.0.0.1": true, "192.168.1.5": true, "[::1]": false,
		"example.org": false, "8.8.8.8": false, "notlocal": false, "evil-localhost.com": false,
	} {
		if got := IsLocalHost(host); got != want {
			t.Errorf("IsLocalHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestHTTPFailingCallbackCounts(t *testing.T) {
	u := serve(t, func(w http.ResponseWriter, r *http.Request) {})
	m, _ := newManagerForHTTP(t, `"127.0.0.1"`, fmt.Sprintf(`
for i = 1, 3 do irkki.http(%q, {}, function() error("cb") end) end`, u.String()))
	loadAll(t, m, "h")
	s := m.Scripts()[0]
	for i := 0; i < 200 && !s.Disabled(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !s.Disabled() {
		t.Fatal("three failing callbacks did not disable the script")
	}
}

func TestHeaderHostsMustLookLikeHostnames(t *testing.T) {
	for _, host := range []string{"*", "a#b", "a?b", "-x.example", "x-.example", "a b", "a/b", "a:80", "a@b", "", "[::1]", "a_b.example", "é.example"} {
		h := Header{Name: "s", Permissions: []string{"net"}, Hosts: []string{host}}
		if err := h.Validate(); err == nil {
			t.Errorf("accepted host %q", host)
		}
	}
	h := Header{Name: "s", Permissions: []string{"net"}, Hosts: []string{"API.Example.org", "127.0.0.1", "localhost", "a-b.c1.example"}}
	if err := h.Validate(); err != nil || h.Hosts[0] != "api.example.org" {
		t.Fatalf("%v %v", err, h.Hosts)
	}
}
