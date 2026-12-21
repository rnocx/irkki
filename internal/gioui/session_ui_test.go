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
	a.loadDemo()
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
	deadline := time.Now().Add(5 * time.Second)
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
