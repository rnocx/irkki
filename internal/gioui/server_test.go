//go:build cgo && !ci && !noweb

package gioui

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/remote"
)

// serve types a /server line in the Irkki window and waits for its answer.
func serve(t *testing.T, a *App, line, want string) {
	t.Helper()
	a.mgr.Lock()
	a.selectBuffer(nil, consoleView)
	a.input.SetText("")
	a.submit(line)
	a.mgr.Unlock()
	if want == "" {
		return
	}
	until(t, a, want+" after "+line, func() bool { return strings.Contains(consoleText(a), want) })
}

func savedByName(t *testing.T, name string) (core.Profile, bool) {
	t.Helper()
	profiles, err := core.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(profiles, func(p core.Profile) bool { return p.Name == name })
	if i < 0 {
		return core.Profile{}, false
	}
	return profiles[i], true
}

// answer types a password into the open question.
func answer(t *testing.T, a *App, password string) {
	t.Helper()
	until(t, a, "the question", func() bool { return a.prompt != nil })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.prompt.fields[0].editor.SetText(password)
	a.submitPrompt()
}

func TestServerAddEditRemove(t *testing.T) {
	a, _, _ := relayApp(t)
	serve(t, a, "/server add one irc.example.org -nick=me", "Saved one on this computer")
	p, ok := savedByName(t, "one")
	if !ok || p.Address != "irc.example.org:6697" || p.RememberPassword {
		t.Fatal(ok, p)
	}
	serve(t, a, "/server list", "Servers on this computer")

	serve(t, a, "/server edit one -account=me", "")
	answer(t, a, "hunter2secret")
	until(t, a, "the save", func() bool { return !a.serverSaving })
	p, _ = savedByName(t, "one")
	key := core.CredentialKey(p, false)
	if got, err := a.store.Get(key); err != nil || got != "hunter2secret" || !p.RememberPassword {
		t.Fatal("password", got, err, p.RememberPassword)
	}
	// Another address is another server: the password doesn't go with it.
	serve(t, a, "/server edit one -address=irc2.example.org", "was not kept")
	if _, err := a.store.Get(key); !errors.Is(err, credentials.ErrNotFound) {
		t.Error("the old password stayed", err)
	}
	serve(t, a, "/server edit one -password", "")
	answer(t, a, "hunter2secret")
	until(t, a, "the save", func() bool { return !a.serverSaving })
	p, _ = savedByName(t, "one")
	key = core.CredentialKey(p, false)

	serve(t, a, "/server remove one", "")
	until(t, a, "the confirmation", func() bool { return a.dlg != nil })
	a.mgr.Lock()
	a.dlg.actions[1].run()
	a.mgr.Unlock()
	until(t, a, "the removal", func() bool { return strings.Contains(consoleText(a), "Removed one from this computer") })
	if _, ok := savedByName(t, "one"); ok {
		t.Error("still saved")
	}
	if _, err := a.store.Get(key); !errors.Is(err, credentials.ErrNotFound) {
		t.Error("its password stayed", err)
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	for _, n := range a.profileNetworks() {
		if n.edited().Name == "one" {
			t.Error("still listed")
		}
	}
	config, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	all := consoleText(a) + strings.Join(a.console.view.history, "\n") + string(config)
	if strings.Contains(all, "hunter2secret") {
		t.Error("the password was written down")
	}
}

func TestServerRefusals(t *testing.T) {
	a, _, s := relayApp(t)
	serve(t, a, "/server add one irc.example.org -nick=me", "Saved one")
	serve(t, a, "/server add one irc.example.org", "exists on this computer")
	serve(t, a, "/server edit nobody", "")
	serve(t, a, "/server remove nobody", "No server by that name")
	// A mistyped line stays to be corrected, out of history.
	a.mgr.Lock()
	a.selectBuffer(nil, consoleView)
	a.input.SetText("")
	line := "/server add two irc.example.org -password=hunter2secret"
	a.submit(line)
	if a.input.Text() != line || strings.Contains(consoleText(a)+strings.Join(a.console.view.history, "\n"), "hunter2secret") {
		t.Error("kept or repeated", consoleText(a))
	}
	a.input.SetText("")
	a.mgr.Unlock()
	// A relay's chat is the host's, so this computer's servers aren't changed
	// from there.
	alpha := openChannel(t, a, s.URL)
	before, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.selectBuffer(alpha, "#go")
	a.submit("/server remove one")
	if a.dlg != nil {
		t.Error("asked from a relay chat")
	}
	a.demo = true
	a.selectBuffer(nil, consoleView)
	a.submit("/server add three irc.example.org")
	a.demo = false
	a.mgr.Unlock()
	a.saves.wait()
	if after, _ := os.ReadFile(configPath(t)); string(after) != string(before) {
		t.Error("changed", string(after))
	}
}

// Typing to a host, /server is the host's.
func TestServerWhileTypingToAHost(t *testing.T) {
	a, h, _, _ := mergedApp(t)
	before, _ := os.ReadFile(configPath(t))
	a.mgr.Lock()
	enter(a, "/server add two irc.example.org")
	a.mgr.Unlock()
	if got := <-h.changes; got != "add  two irc.example.org" {
		t.Fatal(got)
	}
	until(t, a, "the answer", func() bool { return len(a.hostBusy) == 0 })
	a.saves.wait()
	if after, _ := os.ReadFile(configPath(t)); string(after) != string(before) {
		t.Error("changed here", string(after))
	}
}

// A server changed or removed while its question is open is not written over,
// and no password is left behind.
func TestServerChangedWhileAsked(t *testing.T) {
	a, _, _ := relayApp(t)
	serve(t, a, "/server add one irc.example.org -nick=me", "Saved one")
	serve(t, a, "/server edit one -account=me", "")
	until(t, a, "the question", func() bool { return a.prompt != nil })
	if err := core.UpdateConfig(func(cfg *core.Config) error {
		cfg.Profiles[0].Address = "other.example.org:6697"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	answer(t, a, "hunter2secret")
	until(t, a, "the refusal", func() bool { return strings.Contains(consoleText(a), "changed") && !a.serverSaving })
	p, _ := savedByName(t, "one")
	if p.Address != "other.example.org:6697" || p.RememberPassword || p.SASLUser != "" {
		t.Error("written over", p)
	}
	p.SASLUser = "me"
	p.Address = "irc.example.org:6697"
	if _, err := a.store.Get(core.CredentialKey(p, false)); !errors.Is(err, credentials.ErrNotFound) {
		t.Error("a password was left", err)
	}
}

// Losing the host must not turn a line meant for it into a change here.
func TestServerLineMeantForAHostIsHeld(t *testing.T) {
	a, _, _, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mergeIrkki = false
	a.syncMerged()
	a.mergeIrkki = true
	enter(a, "/server remove one")
	if a.input.Text() != "/server remove one" || a.dlg != nil || strings.Contains(consoleText(a), "> /server") {
		t.Error("ran here", consoleText(a))
	}
}

// Cancelling the unlock saves nothing, and unlocking saves.
func TestServerWithALockedStore(t *testing.T) {
	a, _, _ := relayApp(t)
	serve(t, a, "/server add one irc.example.org -nick=me", "Saved one")
	v := a.vault
	v.Lock()
	serve(t, a, "/server edit one -account=me", "")
	answer(t, a, "hunter2secret")
	until(t, a, "the unlock question", func() bool { return a.prompt != nil })
	a.mgr.Lock()
	a.closePrompt(true)
	a.mgr.Unlock()
	until(t, a, "the refusal", func() bool { return strings.Contains(consoleText(a), "locked") && !a.serverSaving })
	if p, _ := savedByName(t, "one"); p.RememberPassword || p.SASLUser != "" {
		t.Fatal("saved anyway", p)
	}
	serve(t, a, "/server edit one -account=me", "")
	answer(t, a, "hunter2secret")
	answer(t, a, "a long master password")
	until(t, a, "the save", func() bool { p, _ := savedByName(t, "one"); return p.RememberPassword })
}

// brokenStore can't be read.
type brokenStore struct{ credentials.Store }

func (brokenStore) Get(string) (string, error) { return "", errors.New("broken") }

func TestServerWithABrokenStore(t *testing.T) {
	a, _, _ := relayApp(t)
	serve(t, a, "/server add one irc.example.org -nick=me", "Saved one")
	serve(t, a, "/server edit one -account=me", "")
	answer(t, a, "hunter2secret")
	until(t, a, "the save", func() bool { return !a.serverSaving })
	before, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.store, a.vault = brokenStore{a.store}, nil
	a.mgr.Unlock()
	serve(t, a, "/server edit one -address=irc2.example.org", "read on this computer")
	serve(t, a, "/server remove one", "")
	until(t, a, "the confirmation", func() bool { return a.dlg != nil })
	a.mgr.Lock()
	a.console.buf.Entries, a.console.buf.Lines = nil, nil
	a.dlg.actions[1].run()
	a.mgr.Unlock()
	until(t, a, "the refusal", func() bool { return strings.Contains(consoleText(a), "read on this computer") })
	if after, _ := os.ReadFile(configPath(t)); string(after) != string(before) {
		t.Error("changed", string(after))
	}
}

// A connected server can be edited and removed, without moving someone who is
// looking at something else, and a half-typed form says it was reloaded.
func TestServerWhileConnectedAndTheFormOpen(t *testing.T) {
	a, _, s := relayApp(t)
	serve(t, a, "/server add one 127.0.0.1:1 -notls -nick=me", "Saved one")
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	var id string
	for _, n := range a.savedServers() {
		id = n.ID
		a.connectSaved(n)
	}
	a.openConnect(id)
	a.connect.form.nick.SetText("half")
	a.connect.open = false
	a.selectBuffer(nil, consoleView)
	a.submit("/server edit one -nick=other")
	a.mgr.Unlock()
	until(t, a, "the save", func() bool { return strings.Contains(consoleText(a), "applies after /disconnect") })
	a.mgr.Lock()
	n := a.netOf(a.mgr.Network(id))
	if n.edited().Nick != "other" {
		t.Error("not adopted", n.edited().Nick)
	}
	a.selectBuffer(nil, consoleView)
	a.submit("/server remove one")
	d := a.dlg
	a.selectBuffer(alpha, "#go")
	d.actions[1].run()
	a.mgr.Unlock()
	until(t, a, "the removal", func() bool { return a.mgr.Network(id) == nil && !a.serverSaving })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.sel.net != alpha || a.sel.name != "#go" {
		t.Error("moved to", a.sel.name)
	}
}

func TestServerTypes(t *testing.T) {
	a, _, _ := relayApp(t)
	for line, kind := range map[string]string{
		"/server add soju bouncer.example.org -type=soju -account=me -nick=me": "soju",
		"/server add wc wss://relay.example.org:9001/api -type=weechat":        "weechat",
		"/server add team -type=injected":                                      "injected",
	} {
		serve(t, a, line, "")
		answer(t, a, "hunter2secret")
		until(t, a, "the save", func() bool { return !a.serverSaving })
		p, ok := savedByName(t, strings.Fields(line)[2])
		if !ok || remote.ServerType(p) != kind || !p.RememberPassword {
			t.Error(kind, ok, p, consoleText(a))
		}
	}
}

// In a WeeChat buffer /server is WeeChat's, and /irkki server is this app's,
// with a line to correct kept as typed.
func TestServerInAWeeChatBuffer(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Add(core.Profile{ID: "wc", Name: "wc", Backend: "weechat", Address: "ws://127.0.0.1:1/api", Nick: "me"}))
	a.selectBuffer(n, "Server")
	a.input.SetText("")
	a.submit("/irkki server add x")
	if a.input.Text() != "/irkki server add x" {
		t.Error("kept", a.input.Text())
	}
	if !strings.Contains(consoleText(a), "/irkki server list") {
		t.Error("hint", consoleText(a))
	}
}

// A refused line is no draft, a guest's address is named when a password is
// asked for, and removing the last server leaves the keyboard where it was.
func TestServerOddEnds(t *testing.T) {
	a, _, _ := relayApp(t)
	serve(t, a, "/server add one irc.example.org -nick=me", "Saved one")
	a.mgr.Lock()
	for _, line := range []string{"/server add x host.example.org -pass=hunter2", "/server add x host.example.org hunter2"} {
		a.selectBuffer(nil, consoleView)
		a.input.SetText("")
		a.submit(line)
		a.selectBuffer(nil, "")
		if a.console.view.draft != "" {
			t.Error("kept", a.console.view.draft)
		}
	}
	n := a.savedServers()[0]
	n.Profile.PublicOnly = true
	a.selectBuffer(nil, consoleView)
	a.input.SetText("")
	a.submit("/server edit one -account=me")
	if a.prompt == nil || !strings.Contains(a.prompt.text, "relay guest chose") {
		t.Error("no warning")
	}
	a.closePrompt(true)
	n.Profile.PublicOnly = false
	a.openConnect(n.ID)
	a.connect.open = false
	a.selectBuffer(nil, consoleView)
	a.focusTag = nil
	a.submit("/server remove one")
	a.dlg.actions[1].run()
	a.mgr.Unlock()
	until(t, a, "the removal", func() bool { return !a.serverSaving })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.connect.draft != nil || a.focusTag == &a.connect.form.name {
		t.Error("the closed window took the keyboard")
	}
}

// Plain /server in a WeeChat buffer is WeeChat's, even with WeeChat away, and a
// chat line about a password option is still a draft.
func TestServerPlainInAWeeChatBuffer(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Add(core.Profile{ID: "wc", Name: "wc", Backend: "weechat", Address: "ws://127.0.0.1:1/api", Nick: "me"}))
	before, _ := os.ReadFile(configPath(t))
	for _, line := range []string{"/server add x host.example.org", "/server add x host.example.org -account=me", "/server remove wc"} {
		a.selectBuffer(n, "Server")
		a.input.SetText("")
		a.submit(line)
		if a.prompt != nil || a.dlg != nil {
			t.Error("asked here", line)
		}
	}
	a.saves.wait()
	if after, _ := os.ReadFile(configPath(t)); string(after) != string(before) {
		t.Error("changed here", string(after))
	}
	a.selectBuffer(n, "Server")
	const chat = "try -password=foo or -passive: yes"
	a.input.SetText(chat)
	a.selectBuffer(nil, consoleView)
	a.selectBuffer(n, "Server")
	if a.input.Text() != chat {
		t.Error("lost", a.input.Text())
	}
}
