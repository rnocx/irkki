//go:build !noweb

package tui

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/web"
	"github.com/rnocx/irkki/internal/webbridge"
)

func TestWebCommandsStayLocal(t *testing.T) {
	a, n := scriptFixture(t, nil)
	for _, backend := range []string{"irc", "weechat", "injected-api"} {
		n.profile.Backend = backend
		for _, cmd := range []string{"/web status", "/irkki web status", "/IRKKI /WEB STATUS", "/web password never-save-this"} {
			a.input.SetText(cmd)
			a.input.done(tcell.KeyEnter)
			if !strings.HasPrefix(a.statusBase, "Web access stopped") && !strings.HasPrefix(a.statusBase, "/web [") {
				t.Fatalf("%s %q: %s", backend, cmd, a.statusBase)
			}
			if len(a.view(a.selected).Inputs) != 0 || len(a.scriptIn) != 0 || len(a.scriptOut) != 0 ||
				a.pages.HasPage("dialog") || strings.Contains(a.statusBase, "never-save-this") {
				t.Fatal("web command escaped local handler")
			}
		}
	}
	a.dispatch("/web start")
	if a.browser.starting || !strings.Contains(a.statusBase, "directly") {
		t.Fatal("script dispatched a local command")
	}
}

func TestWebTerminalLifecycle(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	settings := core.DefaultWebSettings()
	settings.Port = l.Addr().(*net.TCPAddr).Port
	l.Close()
	if err := core.SaveConfig(core.Config{Web: &settings}); err != nil {
		t.Fatal(err)
	}
	a, v := vaultApp(t)
	a.send("/web start")
	if a.browser.starting || !strings.Contains(a.statusBase, "unlock") {
		t.Fatal("accepted locked storage")
	}
	if err := v.Create("vault fixture"); err != nil {
		t.Fatal(err)
	}
	runSim(t, a)
	send := func(text string) { a.ui.QueueUpdateDraw(func() { a.send(text) }) }
	send("/web start")
	waitSim(t, a, func() bool { return !a.browser.starting })
	a.ui.QueueUpdate(func() {
		if a.browser.server != nil || !strings.Contains(a.statusBase, "/web password") {
			t.Error(a.statusBase)
		}
	})
	save := func(secret string) {
		t.Helper()
		a.ui.QueueUpdateDraw(func() {
			a.send("/web password")
			f := a.frontForm()
			if f == nil {
				t.Error(a.statusBase)
				return
			}
			for i := range 2 {
				f.GetFormItem(i).(*tview.InputField).SetText(secret)
			}
			pressButton(f, "Save")
		})
		waitSim(t, a, func() bool { return !a.browser.saving })
		raw, err := v.Get(webPasswordKey)
		if err != nil || strings.Contains(raw, secret) || !strings.HasPrefix(raw, "$argon2id$") {
			t.Fatal("invalid vault record", err)
		}
	}
	start := func(command string) *web.Server {
		t.Helper()
		send(command)
		waitSim(t, a, func() bool { return !a.browser.starting })
		var s *web.Server
		a.ui.QueueUpdate(func() {
			s = a.browser.server
			if !s.Running() {
				t.Error(a.statusBase)
			}
		})
		if s == nil {
			t.Fatal("no server")
		}
		return s
	}
	const old = "first test password"
	save(old)
	s := start("/web start")
	if start("/web start") != s {
		t.Fatal("duplicate start replaced server")
	}
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	base := fmt.Sprintf("/irkki/%d", settings.Port)
	login := func(secret string, want int) *http.Cookie {
		t.Helper()
		body := url.Values{"password": {secret}}.Encode()
		r, err := http.NewRequest("POST", s.Origin+base+"/login", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", s.Origin)
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatal(resp.Status)
		}
		if want != 303 {
			return nil
		}
		c := resp.Cookies()[0]
		if c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
			t.Fatal("loopback cookie flags")
		}
		return c
	}
	cookie := login(old, 303)
	waitSim(t, a, func() bool {
		return strings.Contains(a.statusBase, "Web login") && strings.Contains(a.statusBase, "127.0.0.1")
	})
	send("/web logins")
	a.ui.QueueUpdateDraw(func() {
		if a.frontForm() == nil {
			t.Error("missing login history")
			return
		}
		pressButton(a.frontForm(), "Close")
	})
	// Exercise the real HTTP handler against a TUI update with a different
	// terminal selection. Browser reads must not acknowledge or focus the buffer.
	n := &network{profile: core.Profile{Name: "Libera", Password: "private-value"}, state: core.NewState("me"), status: "connected"}
	a.ui.QueueUpdateDraw(func() {
		a.networks = []*network{n}
		a.selected = selection{n, "Server"}
		n.state.Buffer("alice").Append("private-value")
		n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "ann", Prefix: "@", UserInfo: irc.UserInfo{Host: "private-value"}}})
		a.ircMessage(n, live("ann", "#go", "hello"))
		a.render()
	})
	req, err := http.NewRequest("GET", s.Origin+base+"/api/v1/state?network=1&buffer=2", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(response.Body)
	response.Body.Close()
	var snap webbridge.Snapshot
	if err != nil || json.Unmarshal(raw, &snap) != nil || strings.Contains(string(raw), "private-value") {
		t.Fatal("unexpected response", err)
	}
	b, ok := snap.Lookup(1, 2)
	if !ok || b.Name != "#go" || len(b.Lines) != 1 || b.Lines[0].Text != "<ann> hello" || len(b.Members) != 1 || b.Members[0].Nick != "ann" {
		t.Fatal(snap)
	}
	a.ui.QueueUpdate(func() {
		if a.selected.name != "Server" || n.state.Buffer("#go").Unread != 1 {
			t.Error("browser changed terminal state")
		}
	})
	send("/web sessions")
	a.ui.QueueUpdateDraw(func() {
		if a.frontForm() == nil {
			t.Error("missing session list")
			return
		}
		pressButton(a.frontForm(), "Close")
	})
	send("/web revoke " + s.Sessions()[0])
	if len(s.Sessions()) != 0 {
		t.Fatal("revoke failed")
	}
	login(old, 303)
	save("second test password")
	if s.Running() || len(s.Sessions()) != 0 {
		t.Fatal("rotation left sessions open")
	}
	s = start("/web start")
	login(old, 401)
	login("second test password", 303)
	r, err := http.NewRequest("GET", s.Origin+base+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.AddCookie(cookie)
	resp, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || strings.Contains(string(body), "Signed in") {
		t.Fatal("old session restored")
	}
	previous := s
	s = start("/web restart")
	if previous.Running() || len(s.Sessions()) != 0 {
		t.Fatal("restart retained access")
	}
	send("/vault lock")
	if s.Running() {
		t.Fatal("vault lock left server open")
	}
	path, _ := core.ConfigPath()
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "test password") || strings.Contains(string(data), "argon2id") {
		t.Fatal("credential in configuration", err)
	}
}
