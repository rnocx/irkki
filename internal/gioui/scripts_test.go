//go:build cgo && !ci

package gioui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/script"
)

const filterScript = `--[[irkki
name = "filter"
description = "test filter"
]]

irkki.command("/hello", { summary = "greet" }, function(args, ctx)
  irkki.print("Hello, " .. args)
end)

irkki.on("message", function(ev)
  if ev.text:find("spam") then return false end
  if ev.text:find("foo") then return (ev.text:gsub("foo", "bar")) end
end)

irkki.on("input", function(ev)
  if ev.text == "shout" then return "SHOUT" end
end)
`

func scriptApp(t *testing.T, files map[string]string) (*App, *network, *fakeServer) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	srv := newFakeServer(t)
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.startScriptsIn(dir)
	a.mgr.Unlock()
	t.Cleanup(a.stopScripts)
	p := coreProfile(srv)
	a.mgr.Lock()
	a.connectProfile(p, "")
	n := a.networks()[0]
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(n); a.mgr.Unlock() })
	waitFor(t, a, "autojoin", func() bool { return len(n.State.Roster.Members("#go")) == 3 })
	a.mgr.Lock()
	a.selectBuffer(n, "#go")
	a.mgr.Unlock()
	return a, n, srv
}

func TestScriptFiltersInputCommandsAndEditor(t *testing.T) {
	a, n, srv := scriptApp(t, map[string]string{"filter.lua": filterScript})
	waitFor(t, a, "scripts idle", func() bool { return !a.scripts.busy })
	a.mgr.Lock()
	a.scriptCommand("/script load filter")
	a.mgr.Unlock()
	waitFor(t, a, "filter loaded", func() bool {
		return !a.scripts.busy && func() bool {
			for _, r := range a.scripts.rows {
				if r.Name == "filter" && r.Loaded {
					return true
				}
			}
			return false
		}()
	})
	if a.scripts.rows[0].NeedsOK {
		t.Fatal("approval pending")
	}

	// Incoming lines: one dropped, one rewritten.
	srv.send(":bob!b@h PRIVMSG #go :buy spam here")
	srv.send(":bob!b@h PRIVMSG #go :a foo line")
	srv.send(":bob!b@h PRIVMSG #go :marker")
	waitFor(t, a, "marker", func() bool {
		for _, e := range n.State.Buffer("#go").Entries {
			if strings.Contains(e.Text, "marker") {
				return true
			}
		}
		return false
	})
	a.mgr.Lock()
	var all []string
	for _, e := range n.State.Buffer("#go").Entries {
		all = append(all, e.Text)
	}
	a.mgr.Unlock()
	joined := strings.Join(all, "|")
	if strings.Contains(joined, "spam") || strings.Contains(joined, "foo") || !strings.Contains(joined, "<bob> a bar line") {
		t.Errorf("message filter: %q", joined)
	}

	// Input filter rewrites what I type before it is sent.
	a.mgr.Lock()
	a.submit("shout")
	a.mgr.Unlock()
	waitFor(t, a, "rewritten input", func() bool { return srv.received("PRIVMSG #go :SHOUT") })

	// A script's own command runs on the worker and prints locally.
	a.mgr.Lock()
	a.submit("/hello world")
	a.mgr.Unlock()
	waitFor(t, a, "command output", func() bool {
		for _, e := range n.State.Buffer("#go").Entries {
			if strings.Contains(e.Text, "Hello, world") {
				return true
			}
		}
		return false
	})

	// The editor: open, change, apply & reload, and run a sample event.
	a.mgr.Lock()
	a.scriptCommand("/script edit filter")
	a.mgr.Unlock()
	waitFor(t, a, "source open", func() bool { return a.scripts.source.Name == "filter" && a.scripts.ui.open && a.scripts.ui.tab == 2 })
	a.mgr.Lock()
	text := a.scripts.ui.editor.Text()
	if !strings.Contains(text, "irkki.on(\"message\"") {
		t.Fatalf("editor text: %q", text)
	}
	a.scripts.ui.editor.SetText(strings.Replace(text, "SHOUT", "YELL", 1))
	a.applyDraft()
	a.mgr.Unlock()
	waitFor(t, a, "applied", func() bool { return !a.scripts.busy && a.scripts.prev != nil })
	a.mgr.Lock()
	a.submit("shout")
	a.mgr.Unlock()
	waitFor(t, a, "new behaviour", func() bool { return srv.received("PRIVMSG #go :YELL") })

	a.mgr.Lock()
	a.scripts.ui.event = 0
	a.tryEvent()
	a.mgr.Unlock()
	waitFor(t, a, "trial recorded", func() bool {
		for _, ev := range a.scripts.events {
			if strings.Contains(ev.title, "trial reconnected") {
				return true
			}
		}
		return false
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if sc := &a.scripts; sc.draft != sc.ui.editor.Text() {
		t.Error("draft not kept")
	}
	// Disk was written by Apply.
	data, _ := os.ReadFile(a.scripts.source.Path)
	if !strings.Contains(string(data), "YELL") {
		t.Error("apply did not save the file")
	}
	// Events were recorded for the Events tab.
	if len(a.scripts.events) == 0 {
		t.Error("no callbacks recorded")
	}
	_ = script.Source{}
	_ = time.Second
}

func TestScriptCommandWithoutManagerIsQuiet(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.submit("/script")
	if a.scripts.ui.open {
		t.Error("opened without a manager")
	}
}

func coreProfile(srv *fakeServer) core.Profile {
	return core.Profile{ID: "scr", Name: "Test", Address: srv.ln.Addr().String(), Nick: "tester", DisableTLS: true, Channels: []string{"#go"}}
}
