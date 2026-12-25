//go:build cgo && !ci

package gioui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
)

func demoApp(t *testing.T) *App {
	t.Helper()
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	// The demo profiles carry real addresses, so keep connect requests inert.
	a.demo = true
	a.loadDemo()
	// Config writes run in the background; let them finish before the test's
	// directories go away.
	t.Cleanup(a.saves.wait)
	return a
}

func TestFlagCommandsAndIgnoreList(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	a.submit("/mute on")
	a.submit("/hideevents on")
	if !n.Muted("#irkki") || !n.Quiet("#irkki") {
		t.Fatalf("flags: muted=%v quiet=%v", n.Muted("#irkki"), n.Quiet("#irkki"))
	}
	a.submit("/mute off")
	if n.Muted("#irkki") {
		t.Error("/mute off did not clear the flag")
	}
	a.submit("/ignore spammer")
	if len(a.mgr.Prefs.IgnoreRules) != 1 {
		t.Fatalf("ignore rules: %v", a.mgr.Prefs.IgnoreRules)
	}
	a.submit("/unignore spammer")
	if len(a.mgr.Prefs.IgnoreRules) != 0 {
		t.Errorf("rule not removed: %v", a.mgr.Prefs.IgnoreRules)
	}
	a.submit("/typing send on")
	if !a.mgr.Prefs.SendTyping {
		t.Error("/typing send on had no effect")
	}
	a.submit("/hide")
	for _, name := range n.Buffers() {
		if name == "#irkki" {
			t.Error("/hide left the buffer in the sidebar")
		}
	}
}

func TestVaultPromptCreatesAndUnlocks(t *testing.T) {
	a := demoApp(t)
	v := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	var got []bool
	a.mgr.Lock()
	a.unlockVault(v, func(ok bool) { got = append(got, ok) })
	p := a.prompt
	a.mgr.Unlock()
	if p == nil || len(p.fields) != 2 {
		t.Fatalf("creating a vault asks for the password twice: %+v", p)
	}
	a.mgr.Lock()
	p.fields[0].editor.SetText("hunter2")
	p.fields[1].editor.SetText("different")
	a.submitPrompt()
	if p.err == "" || len(got) != 0 {
		t.Errorf("mismatched passwords accepted: err=%q done=%v", p.err, got)
	}
	p.fields[1].editor.SetText("hunter2")
	a.submitPrompt()
	a.mgr.Unlock()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		a.mgr.Lock()
		done := len(got) > 0
		a.mgr.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if len(got) != 1 || !got[0] || !v.Unlocked() || a.prompt != nil {
		t.Fatalf("create: done=%v unlocked=%v prompt=%v", got, v.Unlocked(), a.prompt)
	}
	// Locked again, a wrong password keeps the prompt open and cancel reports false.
	v.Lock()
	got = nil
	a.unlockVault(v, func(ok bool) { got = append(got, ok) })
	if len(a.prompt.fields) != 1 {
		t.Fatalf("unlocking asks once: %d", len(a.prompt.fields))
	}
	a.closePrompt(true)
	if len(got) != 1 || got[0] {
		t.Errorf("cancel: %v", got)
	}
}

func TestCrashNoticeShowsPath(t *testing.T) {
	a := demoApp(t)
	a.showCrash("panic: boom\n\ngoroutine 1 [running]:\nmain.main()\n", "/tmp/irkki/crash.log")
	if a.notice == nil || !strings.Contains(a.notice.text, "/tmp/irkki/crash.log.1") || !strings.Contains(a.notice.text, "panic: boom") || a.notice.copyText == "" {
		t.Errorf("notice: %+v", a.notice)
	}
}

func TestFocusKeepsBackgroundLinesUnread(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	a.mgr.SetFocused(false)
	b := n.State.Buffer("#irkki")
	b.Add(core.Entry{Text: "<bob> hello", At: time.Now().Add(48 * time.Hour), Unread: true})
	a.markSelectedRead()
	if b.Unread != 1 {
		t.Errorf("unfocused window read a new line: %d", b.Unread)
	}
	a.mgr.SetFocused(true)
	if b.Unread != 0 {
		t.Errorf("focus did not read it: %d", b.Unread)
	}
}

func TestSearchOverlayRunsInjectedSearcherAndFindsInBuffer(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	a.openSearch(false, "")
	a.search.ed.SetText("decaf")
	a.runFind()
	if len(a.search.rows) != 1 || !strings.Contains(a.search.rows[0].text, "Mira") {
		t.Fatalf("find in buffer: %+v", a.search.rows)
	}
	a.openSearchRow(a.search.rows[0])
	if a.search.open || a.sel.name != "#irkki" {
		t.Errorf("opening a hit: open=%v sel=%q", a.search.open, a.sel.name)
	}
	a.openSearch(true, "")
	a.mgr.Unlock()
	a.mgr.Lock()
	a.search.ed.SetText("from:Kai in:#irkki photos")
	a.runHistorySearch(a.search.ed.Text())
	a.mgr.Unlock()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		a.mgr.Lock()
		done := !a.search.busy
		a.mgr.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if len(a.search.rows) != 1 || !strings.Contains(a.search.rows[0].text, "<Kai>") || a.search.rows[0].net == nil {
		t.Errorf("history search rows: %+v status=%q", a.search.rows, a.search.status)
	}
	a.runHistorySearch("")
	if !strings.Contains(a.search.status, "Usage") {
		t.Errorf("empty search should explain itself: %q", a.search.status)
	}
}

func TestSettingsApplyThemeFontAndLayout(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	oldFace := monoTypeface
	defer func() { monoTypeface = oldFace }()
	before := a.col.Bg
	a.changeTheme("Dracula")
	if a.col.Bg == before || a.themeName != "Dracula" {
		t.Errorf("theme not applied: %v %q", a.col.Bg, a.themeName)
	}
	a.changeFont("Fira Code", 16)
	if monoTypeface != "Fira Code" || a.fontSize() != 16 {
		t.Errorf("font: %q %v", monoTypeface, a.fontSize())
	}
	a.changeFont("Not A Font", 16) // unknown faces are ignored
	if monoTypeface != "Fira Code" || a.fontSize() != 16 {
		t.Errorf("bad font accepted: %q %v", monoTypeface, a.fontSize())
	}
	a.applyConfig(core.Config{Theme: core.ThemeSettings{Name: "Irkki", HideNicks: true, HideEvents: true, ColorNicks: true}, Desktop: &core.DesktopSettings{FontSize: 12}})
	if a.showNicks || a.showEvents || !a.showBuffers || a.fontSize() != 12 {
		t.Errorf("config not applied: nicks=%v events=%v buffers=%v size=%v", a.showNicks, a.showEvents, a.showBuffers, a.fontSize())
	}
	a.openSettings("notif")
	if a.settings.tab != 3 || !a.overlayOpen() {
		t.Errorf("settings tab = %d", a.settings.tab)
	}
}

// A saved profile whose password lives in the locked file vault: connecting
// asks for the master password first, then dials with the stored password;
// cancelling connects nothing.
func TestConnectSavedUnlocksVaultFirst(t *testing.T) {
	srv := newFakeServer(t)
	a := demoApp(t)
	a.demo = false // connects to the fake server only
	v := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	p := core.Profile{ID: "saved1", Name: "Saved", Address: srv.ln.Addr().String(), Nick: "tester", SASLUser: "tester", DisableTLS: true, RememberPassword: true}
	if err := v.Create("master"); err != nil {
		t.Fatal(err)
	}
	if err := v.Set(core.CredentialKey(p, false), "stored-secret"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	a.mgr.Lock()
	a.store, a.vault = v, v
	n := a.netOf(a.mgr.Add(p))
	n.Profile = p
	a.connectSaved(n)
	a.mgr.Unlock()
	waitFor(t, a, "unlock prompt", func() bool { return a.prompt != nil })
	a.mgr.Lock()
	if n.Client != nil || n.Secret != "" {
		t.Error("connected before the vault was unlocked")
	}
	a.closePrompt(true)
	a.mgr.Unlock()
	time.Sleep(50 * time.Millisecond)
	a.mgr.Lock()
	if n.Secret != "" || n.Client != nil || v.Unlocked() {
		t.Errorf("cancel connected anyway: secret=%q", n.Secret)
	}
	a.connectSaved(n)
	a.mgr.Unlock()
	waitFor(t, a, "second prompt", func() bool { return a.prompt != nil })
	a.mgr.Lock()
	a.prompt.fields[0].editor.SetText("master")
	a.submitPrompt()
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(n); a.mgr.Unlock() })
	waitFor(t, a, "dial with the stored password", func() bool { return n.Secret == "stored-secret" })
}

func TestAlertsHonourModeFocusAndAway(t *testing.T) {
	srv := newFakeServer(t)
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	type alert struct{ mode, title, body string }
	var got []alert
	a.notifier = func(mode, title, body string) { got = append(got, alert{mode, title, body}) }
	p := core.Profile{ID: "t2", Name: "Test", Address: srv.ln.Addr().String(), Nick: "tester", DisableTLS: true, Channels: []string{"#go"}}
	a.mgr.Lock()
	a.connectProfile(p, "")
	n := a.networks()[0]
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(n); a.mgr.Unlock() })
	waitFor(t, a, "autojoin", func() bool { return len(n.State.Roster.Members("#go")) == 3 })
	count := func() int { a.mgr.Lock(); defer a.mgr.Unlock(); return len(got) }
	ping := func(text string) {
		srv.send(":bob!b@h PRIVMSG #go :" + text)
		waitFor(t, a, text, func() bool {
			for _, e := range n.State.Buffer("#go").Entries {
				if strings.Contains(e.Text, text) {
					return true
				}
			}
			return false
		})
	}

	// Off by default: nothing.
	a.mgr.Lock()
	a.selectBuffer(n, "Server")
	a.mgr.Unlock()
	ping("tester: first")
	if count() != 0 {
		t.Fatalf("alert while off: %v", got)
	}
	// Desktop mode alerts for a mention in a buffer that is not on screen.
	a.mgr.Lock()
	a.notifyMode = "desktop"
	n.lastAlert = time.Time{}
	a.mgr.Unlock()
	ping("tester: second")
	if count() != 1 || got[0].mode != "desktop" || !strings.Contains(got[0].title, "#go") || !strings.Contains(got[0].body, "second") {
		t.Fatalf("alerts: %+v", got)
	}
	// Plain chatter is not a mention.
	a.mgr.Lock()
	n.lastAlert = time.Time{}
	a.mgr.Unlock()
	ping("just chatting")
	if count() != 1 {
		t.Fatalf("chatter alerted: %+v", got)
	}
	// The focused, visible buffer never alerts...
	a.mgr.Lock()
	a.selectBuffer(n, "#go")
	n.lastAlert = time.Time{}
	a.mgr.Unlock()
	ping("tester: visible")
	if count() != 1 {
		t.Fatalf("alerted for the buffer on screen: %+v", got)
	}
	// ...but once the window loses focus it does.
	a.mgr.Lock()
	a.mgr.SetFocused(false)
	n.lastAlert = time.Time{}
	a.mgr.Unlock()
	ping("tester: unfocused")
	if count() != 2 {
		t.Fatalf("no alert for an unfocused window: %+v", got)
	}

	// /away and back.
	a.mgr.Lock()
	a.mgr.SetFocused(true)
	a.submit("/away gone fishing")
	a.mgr.Unlock()
	waitFor(t, a, "AWAY", func() bool { return srv.received("AWAY :gone fishing") })
	a.mgr.Lock()
	a.submit("/away")
	a.mgr.Unlock()
	waitFor(t, a, "back", func() bool { return srv.count("AWAY") == 2 })
	if !srv.received("AWAY") {
		t.Error("no AWAY sent")
	}
}

func TestGoCommandJumpsByNumberNameAndBack(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	refs := a.allBuffers()
	if len(refs) < 3 {
		t.Fatalf("demo has %d buffers", len(refs))
	}
	a.submit("/go 2")
	if a.sel.net != refs[1].net || a.sel.name != refs[1].name {
		t.Fatalf("/go 2 landed on %q", a.sel.name)
	}
	a.submit("/go 3")
	a.submit("/go")
	if a.sel.name != refs[1].name {
		t.Fatalf("/go back landed on %q, want %q", a.sel.name, refs[1].name)
	}
	a.submit("/go irkki")
	if a.sel.name != "#irkki" {
		t.Fatalf("/go irkki landed on %q", a.sel.name)
	}
	before := a.sel
	a.submit("/go 999")
	a.submit("/go zzzzqq")
	if a.sel != before {
		t.Fatal("a bad /go moved the selection")
	}
}
