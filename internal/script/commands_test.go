package script

import (
	"strings"
	"testing"
)

func TestCommandRegisterAndRun(t *testing.T) {
	m, h, _ := withHost(t, map[string]string{"away.lua": `
irkki.command("/away", {usage = "[reason]", summary = "set an away reply"}, function(args, ctx)
  irkki.notify(table.concat({args, ctx.network, ctx.buffer, #ctx.argv, ctx.argv[1] or "-"}, "|"))
end)`})
	loadAll(t, m, "away")
	info, ok := m.Command("/away")
	if !ok || info.Usage != "[reason]" || info.Summary != "set an away reply" || info.Script != "away" {
		t.Fatalf("info = %+v %v", info, ok)
	}
	if err := m.RunCommand("/away", "gone  fishing", CommandContext{"libera", "#go"}); err != nil {
		t.Fatal(err)
	}
	if len(h.notes) != 1 || h.notes[0] != "gone  fishing|libera|#go|2|gone" {
		t.Fatalf("notes = %q", h.notes)
	}
	if err := m.RunCommand("/away", "", CommandContext{}); err != nil || h.notes[1] != "|||0|-" {
		t.Fatalf("empty args: %v %q", err, h.notes)
	}
}

func TestCommandsListIsSorted(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{
		"a.lua": `irkki.command("/zeta", {}, function() end) irkki.command("/alpha", {}, function() end)`,
	})
	loadAll(t, m, "a")
	var names []string
	for _, c := range m.Commands() {
		names = append(names, c.Name)
	}
	if strings.Join(names, ",") != "/alpha,/zeta" {
		t.Fatalf("names = %v", names)
	}
}

func TestCommandCannotReplaceBuiltinsOrAliasesOrOthers(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{
		"one.lua": `irkki.command("/mine", {}, function() end)`,
		"two.lua": `irkki.command("/mine", {}, function() end)`,
	})
	loadAll(t, m, "one")
	if err := m.Load("two"); err == nil || !strings.Contains(err.Error(), "already registered by script one") {
		t.Fatalf("collision: %v", err)
	}
	// Every registry name and alias is off limits.
	for _, spec := range commandRegistryNames() {
		m2, _, _ := withHost(t, map[string]string{"x.lua": `irkki.command("` + spec + `", {}, function() end)`})
		if err := m2.Load("x"); err == nil {
			t.Errorf("%s was accepted", spec)
		}
	}
	// A failed load must not leave names claimed.
	m3, _, _ := withHost(t, map[string]string{"bad.lua": `irkki.command("/temp", {}, function() end) error("late")`})
	if err := m3.Load("bad"); err == nil {
		t.Fatal("expected failure")
	}
	if _, ok := m3.Command("/temp"); ok {
		t.Fatal("name claimed by a script that failed to load")
	}
}

func TestCommandRejectsBadDefinitions(t *testing.T) {
	for _, body := range []string{
		`irkki.command("away", {}, function() end)`,
		`irkki.command("/Away", {}, function() end)`,
		`irkki.command("/", {}, function() end)`,
		`irkki.command("/a b", {}, function() end)`,
		`irkki.command("/" .. string.rep("a", 40), {}, function() end)`,
		`irkki.command("/ok", {summary = "x\ny"}, function() end)`,
		`irkki.command("/ok", {usage = 5}, function() end)`,
		`irkki.command("/ok", {summary = string.rep("x", 300)}, function() end)`,
		`irkki.command("/ok", {}, "nope")`,
		`irkki.command("/ok", {})`,
	} {
		m, _, _ := withHost(t, map[string]string{"a.lua": body})
		if err := m.Load("a"); err == nil {
			t.Errorf("accepted: %s", body)
		}
	}
}

func TestCommandsGoAwayOnUnloadAndReload(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"a.lua": `irkki.command("/hi", {}, function() end)`})
	loadAll(t, m, "a")
	if err := m.Reload("a"); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, ok := m.Command("/hi"); !ok {
		t.Fatal("command missing after reload")
	}
	m.Unload("a")
	if _, ok := m.Command("/hi"); ok {
		t.Fatal("command survived unload")
	}
	if err := m.RunCommand("/hi", "", CommandContext{}); err == nil {
		t.Fatal("ran an unloaded command")
	}
}

func TestCommandCountsTowardHandlerCap(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"a.lua": `
for i = 1, 64 do irkki.command("/c" .. i, {}, function() end) end
irkki.command("/overflow", {}, function() end)`})
	if err := m.Load("a"); err == nil || !strings.Contains(err.Error(), "too many handlers") {
		t.Fatalf("got %v", err)
	}
}

func TestFailingCommandIsReportedAndEventuallyStops(t *testing.T) {
	m, _, k := withHost(t, map[string]string{"a.lua": `irkki.command("/boom", {}, function() error("kaput") end)`})
	loadAll(t, m, "a")
	for i := 0; i < 3; i++ {
		if err := m.RunCommand("/boom", "", CommandContext{}); err != nil {
			t.Fatalf("handler failures are reported by the script, got %v", err)
		}
	}
	if !strings.Contains(k.all(), "kaput") {
		t.Fatalf("not reported:\n%s", k.all())
	}
	if err := m.RunCommand("/boom", "", CommandContext{}); err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("stopped script ran or gave %v", err)
	}
}

func TestCommandSlowHandlerIsCancelled(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"a.lua": `irkki.command("/spin", {}, function() while true do end end)`})
	loadAll(t, m, "a")
	m.RunCommand("/spin", "", CommandContext{}) // must return
}
