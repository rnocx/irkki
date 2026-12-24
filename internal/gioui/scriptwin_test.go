//go:build cgo && !ci

package gioui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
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

func TestScriptHooksFilterRelayLines(t *testing.T) {
	a, n, _ := scriptApp(t, map[string]string{"filter.lua": filterScript})
	waitFor(t, a, "scripts idle", func() bool { return !a.scripts.busy })
	a.mgr.Lock()
	a.scriptCommand("/script load filter")
	a.mgr.Unlock()
	waitFor(t, a, "loaded", func() bool { return !a.scripts.busy && a.scripts.mgr.Wants("message") })
	a.mgr.Lock()
	a.refreshScriptContext()
	a.mgr.Unlock()
	lookup := func(relay.ID) (string, string, bool) { return n.Profile.ID, "#go", true }
	send := func(text string) (relay.Response, bool) {
		line := relay.Line{Date: time.Now().Format(time.RFC3339Nano), Prefix: "bob", Message: text, Displayed: true, Tags: []string{"irc_privmsg", "nick_bob"}}
		body, _ := json.Marshal(line)
		return scriptHooks{a}.FilterRelay(lookup, relay.Response{Type: "line", Event: "buffer_line_added", BufferID: 2, Body: body})
	}
	if _, drop := send("buy spam"); !drop {
		t.Error("spam from the relay should be dropped")
	}
	r, drop := send("a foo line")
	var line relay.Line
	_ = json.Unmarshal(r.Body, &line)
	if drop || !strings.Contains(line.Message, "a bar line") {
		t.Errorf("rewrite: drop=%v message=%q", drop, line.Message)
	}
}

func TestScriptSnapshotCarriesRoomState(t *testing.T) {
	a, n, _ := scriptApp(t, map[string]string{"filter.lua": filterScript})
	a.mgr.Lock()
	b := n.State.Buffer("#go")
	b.Topic = "Go talk"
	b.Unread, b.Highlights = 4, 2
	n.Away = true
	a.refreshScriptContext()
	nc := a.scripts.ctx.Load().Net(n.Profile.ID)
	a.mgr.Unlock()
	info, ok := nc.Info["#go"]
	if !ok || info.Topic != "Go talk" || info.Unread != 4 || info.Highlights != 2 {
		t.Fatalf("info = %+v %v", info, ok)
	}
	if !nc.Away {
		t.Error("away state missing from the snapshot")
	}
}

func TestScriptQueryOpensAndShowsTheBuffer(t *testing.T) {
	a, n, _ := scriptApp(t, map[string]string{"filter.lua": filterScript})
	scriptHost{a}.Query(n.Profile.Name, "bob")
	waitFor(t, a, "query shown", func() bool { return a.sel.name == "bob" })
}

func TestScriptHooksDeliverTopicKickAndMode(t *testing.T) {
	a, n, _ := scriptApp(t, map[string]string{"filter.lua": filterScript})
	var got []string
	var mu sync.Mutex
	a.scripts.mgr.Host = recordingHost{scriptHost{a}, func(s string) { mu.Lock(); got = append(got, s); mu.Unlock() }}
	f := `
irkki.on("topic", function(ev) irkki.notify("topic " .. ev.text) end)
irkki.on("kick", function(ev) irkki.notify("kick " .. ev.target) end)
irkki.on("mode", function(ev) irkki.notify("mode " .. ev.modes) end)`
	dir := a.scripts.mgr.Root
	if err := os.WriteFile(filepath.Join(dir, "ev.lua"), []byte(f), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.scripts.mgr.Load("ev"); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{":al!u@h TOPIC #go :new", ":al!u@h KICK #go bob :x", ":al!u@h MODE #go +o bob"} {
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		scriptHooks{a}.FilterIRC(n.Profile.ID, n.Profile.Name, m)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := len(got) == 3
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(got, "|") != "topic new|kick bob|mode +o" {
		t.Fatalf("got %q", got)
	}
}

// recordingHost reports Notify calls to a callback so a test can watch events arrive.
type recordingHost struct {
	scriptHost
	on func(string)
}

func (h recordingHost) Notify(text string) { h.on(text) }
