//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/script"
)

const windowScript = `--[[irkki
name = "wins"
description = "window test"
]]

irkki.command("/wshow", { summary = "open the window" }, function(args, ctx)
  local w = irkki.window("urls")
  w:print("https://example.org/a")
  w:print("second line")
  w:button("Again", "/wshow")
  w:show()
end)
`

func TestScriptWindowsShowPrintAndClose(t *testing.T) {
	a, _, _ := scriptApp(t, map[string]string{"wins.lua": windowScript})
	waitFor(t, a, "scripts idle", func() bool { return !a.scripts.busy })
	a.mgr.Lock()
	a.scriptCommand("/script load wins")
	a.mgr.Unlock()
	waitFor(t, a, "loaded", func() bool {
		_, ok := a.scripts.mgr.Command("/wshow")
		return ok && !a.scripts.busy
	})
	a.mgr.Lock()
	a.submit("/wshow")
	a.mgr.Unlock()
	waitFor(t, a, "window shown", func() bool {
		return a.sel.net == nil && a.sel.name == windowPrefix+"wins/urls" && len(a.scripts.windows) == 1 && len(a.scripts.windows[0].lines) == 2
	})
	a.mgr.Lock()
	w := a.scripts.windows[0]
	if w.action != "Again" || w.command != "/wshow" || !strings.Contains(w.lines[0], "example.org") {
		t.Errorf("window %+v", w)
	}
	if title, sub := a.bufferTitle(); title != "urls" || !strings.Contains(sub, "wins") {
		t.Errorf("header %q %q", title, sub)
	}
	rows := a.sidebarRows()
	found := false
	for _, r := range rows {
		found = found || r.window == "wins/urls"
	}
	if !found {
		t.Error("no sidebar row for the window")
	}
	a.submit("/close")
	if len(a.scripts.windows) != 0 || a.sel.name == windowPrefix+"wins/urls" {
		t.Errorf("window not closed: %+v", a.sel)
	}
	a.mgr.Unlock()
}

func TestScriptKeyBindingsAreExclusive(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, _, _ := scriptApp(t, map[string]string{"filter.lua": filterScript})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.scripts.keys = map[string]string{"events": "F8"}
	a.setScriptKey("filter /hello", "F8")
	if _, ok := a.scripts.keys["events"]; ok || a.scripts.keys["filter /hello"] != "F8" {
		t.Errorf("keys %v", a.scripts.keys)
	}
	a.setScriptKey("filter /hello", "Off")
	if a.scripts.keys["filter /hello"] != "off" || len(a.scriptKeyShortcuts()) != 0 {
		t.Errorf("keys %v", a.scripts.keys)
	}
	a.setScriptKey("events", "F9")
	sc := a.scriptKeyShortcuts()
	if len(sc) != 1 || sc[0].name != "F9" {
		t.Errorf("shortcuts %+v", sc)
	}
}

type scriptOTR struct{ calls []string }

func (f *scriptOTR) OTRRequire(peer string) { f.calls = append(f.calls, "require "+peer) }
func (f *scriptOTR) OTRControl(peer, op, fp string) ([]string, error) {
	f.calls = append(f.calls, op+" "+peer)
	return []string{"Session is plaintext"}, nil
}

func TestScriptOTRHostRunsControlAndReportsInTheBuffer(t *testing.T) {
	a, n, _ := scriptApp(t, map[string]string{"filter.lua": filterScript})
	f := &scriptOTR{}
	a.mgr.Lock()
	a.scripts.ctx.Store(&script.Context{Networks: []script.NetContext{{Name: n.Profile.Name, OTR: f, Buffers: []string{"#go"}}}})
	a.mgr.Unlock()
	scriptHost{a}.OTR(n.Profile.Name, "#go", "start", "")
	waitFor(t, a, "otr notice", func() bool {
		for _, e := range n.State.Buffer("#go").Entries {
			if strings.Contains(e.Text, "[OTR] Session is plaintext") {
				return true
			}
		}
		return false
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if len(f.calls) != 2 || f.calls[0] != "require #go" || f.calls[1] != "start #go" {
		t.Errorf("calls %v", f.calls)
	}
	// With no session the host says so instead of acting.
	a.scripts.ctx.Store(&script.Context{})
	scriptHost{a}.OTR("nowhere", "alice", "status", "")
}
