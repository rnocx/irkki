package script

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Windows exposes read-only attributes through Mode, rather than POSIX modes.
// Check existence everywhere, and permission bits on systems that implement them.
func checkPermissions(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != want {
		t.Errorf("%s: mode %v, want %v", path, info.Mode().Perm(), want)
	}
}

type sink struct {
	mu   sync.Mutex
	msgs []string
}

func (k *sink) report(script, msg string) {
	k.mu.Lock()
	k.msgs = append(k.msgs, script+": "+msg)
	k.mu.Unlock()
}

func (k *sink) all() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return strings.Join(k.msgs, "\n")
}

func setup(t *testing.T, files map[string]string) (*Manager, *sink) {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	k := &sink{}
	m := NewManager(root, k.report)
	m.Limits.Call = 100 * time.Millisecond
	m.Limits.Load = 200 * time.Millisecond
	t.Cleanup(m.Close)
	return m, k
}

func TestSandboxEscapesAreUnavailable(t *testing.T) {
	probes := []string{
		`os.execute("true")`, `io.open("/etc/passwd")`, `debug.traceback()`,
		`require("os")`, `package.loaded.os.exit()`, `dofile("x.lua")`,
		`loadfile("x.lua")`, `load("return 1")()`, `loadstring("return 1")()`,
		`_G["o".."s"].execute("true")`, `_G["lo".."ad"]("return 1")`,
		`getfenv(0).os.exit()`, `string.dump(function() end)`, `print("x")`,
		`collectgarbage()`, `module("m")`,
	}
	for _, p := range probes {
		m, _ := setup(t, map[string]string{"probe.lua": p})
		if err := m.Load("probe"); err == nil {
			t.Errorf("%s: script ran, expected failure", p)
		}
	}
}

func TestEscapeGlobalsAreNil(t *testing.T) {
	m, _ := setup(t, map[string]string{"g.lua": `
for _, n in ipairs{"os","io","debug","package","dofile","loadfile","load","require"} do
  assert(_G[n] == nil, n)
end
assert(irkki.version ~= nil)`})
	if err := m.Load("g"); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalsDoNotLeakBetweenScripts(t *testing.T) {
	m, _ := setup(t, map[string]string{
		"a.lua": `shared = 42`,
		"b.lua": `assert(shared == nil)`,
	})
	if err := m.Load("a"); err != nil {
		t.Fatal(err)
	}
	if err := m.Load("b"); err != nil {
		t.Fatal(err)
	}
}

func TestRunawayLoopIsCancelled(t *testing.T) {
	m, _ := setup(t, map[string]string{"loop.lua": `while true do end`})
	start := time.Now()
	if err := m.Load("loop"); err == nil {
		t.Fatal("expected load to fail")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestMemoryBombIsCancelled(t *testing.T) {
	m, _ := setup(t, map[string]string{"bomb.lua": `local s = "xxxxxxxx" while true do s = s .. s end`})
	m.Limits.HeapGrowT = 32 << 20
	m.Limits.Load = 5 * time.Second
	if err := m.Load("bomb"); err == nil {
		t.Fatal("expected failure")
	}
}

func TestStringRepIsCapped(t *testing.T) {
	m, _ := setup(t, map[string]string{"rep.lua": `string.rep("x", 1e9)`})
	if err := m.Load("rep"); err == nil {
		t.Fatal("expected failure")
	}
	m, _ = setup(t, map[string]string{"rep.lua": `assert(#string.rep("ab", 3) == 6)`})
	if err := m.Load("rep"); err != nil {
		t.Fatal(err)
	}
}

func TestDeepRecursionFailsCleanly(t *testing.T) {
	m, _ := setup(t, map[string]string{"rec.lua": `local function f() return 1 + f() end f()`})
	if err := m.Load("rec"); err == nil {
		t.Fatal("expected failure")
	}
}

func TestHandlerCap(t *testing.T) {
	m, _ := setup(t, map[string]string{"h.lua": `
for i = 1, 64 do irkki.on("message", function() end) end
irkki.on("message", function() end)`})
	err := m.Load("h")
	if err == nil || !strings.Contains(err.Error(), "too many handlers") {
		t.Fatalf("got %v", err)
	}
}

func TestTimerCapAndCancel(t *testing.T) {
	m, _ := setup(t, map[string]string{"t.lua": `
local ids = {}
for i = 1, 16 do ids[i] = irkki.interval(60, function() end) end
assert(not pcall(irkki.timer, 60, function() end))
irkki.cancel(ids[1])
irkki.timer(60, function() end)`})
	if err := m.Load("t"); err != nil {
		t.Fatal(err)
	}
}

func TestIntervalMinimum(t *testing.T) {
	m, _ := setup(t, map[string]string{"i.lua": `irkki.interval(0.5, function() end)`})
	if err := m.Load("i"); err == nil {
		t.Fatal("expected failure")
	}
}

func TestUnknownEvent(t *testing.T) {
	m, _ := setup(t, map[string]string{"e.lua": `irkki.on("nope", function() end)`})
	if err := m.Load("e"); err == nil {
		t.Fatal("expected failure")
	}
}

func TestTimerFiresAndUnloadStopsIt(t *testing.T) {
	m, _ := setup(t, map[string]string{"tick.lua": `
n = 0
irkki.timer(0, function() n = n + 1; irkki.timer(0, function() n = n + 1 end) end)`})
	if err := m.Load("tick"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	s := m.Scripts()[0]
	s.mu.Lock()
	n := s.L.GetGlobal("n").String()
	s.mu.Unlock()
	if n != "2" {
		t.Fatalf("n = %s", n)
	}
	m.Unload("tick")
	if len(m.Scripts()) != 0 {
		t.Fatal("still loaded")
	}
}

func TestThreeFailuresInARowDisable(t *testing.T) {
	m, k := setup(t, map[string]string{"bad.lua": `
irkki.on("message", function(ev) if ev == "bad" then error("boom") end end)`})
	if err := m.Load("bad"); err != nil {
		t.Fatal(err)
	}
	s := m.Scripts()[0]
	fn := s.Handlers("message")[0]
	call := func(arg string) error { _, err := s.Call(fn, luaString(arg)); return err }
	call("bad")
	call("bad")
	call("ok") // resets the streak
	call("bad")
	call("bad")
	if s.Disabled() {
		t.Fatal("disabled too early")
	}
	call("bad")
	if !s.Disabled() {
		t.Fatal("expected disabled")
	}
	if err := call("ok"); err == nil {
		t.Fatal("disabled script still ran")
	}
	if !strings.Contains(k.all(), "bad.lua:2:") {
		t.Fatalf("error lacks script name and line:\n%s", k.all())
	}
}

func TestLoadEnableDisableReload(t *testing.T) {
	m, _ := setup(t, map[string]string{"one.lua": `x = 1`, "two/init.lua": `x = 2`})
	if err := m.Enable("one"); err != nil {
		t.Fatal(err)
	}
	if err := m.Load("one"); err == nil {
		t.Fatal("double load allowed")
	}
	if err := m.Load("two"); err != nil {
		t.Fatal(err)
	}
	m2 := NewManager(m.Root, nil)
	t.Cleanup(m2.Close)
	m2.LoadEnabled()
	if got := len(m2.Scripts()); got != 1 {
		t.Fatalf("startup loaded %d scripts, want only the enabled one", got)
	}
	if err := m.Reload("two"); err != nil {
		t.Fatal(err)
	}
	if err := m.Disable("one"); err != nil {
		t.Fatal(err)
	}
	m3 := NewManager(m.Root, nil)
	m3.LoadEnabled()
	if len(m3.Scripts()) != 0 {
		t.Fatal("disable did not persist")
	}
	var names []string
	for _, i := range m.List() {
		names = append(names, i.Name)
	}
	if strings.Join(names, ",") != "one,two" {
		t.Fatalf("list = %v", names)
	}
}

func TestLoadOrderIsStable(t *testing.T) {
	m, _ := setup(t, map[string]string{"b.lua": ``, "a.lua": ``, "c.lua": ``})
	for _, n := range []string{"c", "a", "b"} {
		if err := m.Load(n); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, s := range m.Scripts() {
		got = append(got, s.Header.Name)
	}
	if strings.Join(got, "") != "cab" {
		t.Fatalf("order = %v", got)
	}
}

func TestHeaderParsing(t *testing.T) {
	m, _ := setup(t, map[string]string{
		"away.lua":     "--[[irkki\nname = \"away\"\nversion = \"1.0\"\npermissions = [\"log\"]\n]]\nx = 1",
		"bad.lua":      "--[[irkki\nname = \"other\"\n]]",
		"net.lua":      "--[[irkki\npermissions = [\"net\"]\n]]",
		"net2.lua":     "--[[irkki\npermissions = [\"net\"]\nhosts = [\"API.Example.org\"]\n]]",
		"exec.lua":     "--[[irkki\npermissions = [\"exec\"]\n]]",
		"host.lua":     "--[[irkki\nhosts = [\"a.example\"]\n]]",
		"dir/init.lua": `x = 1`, "dir/script.toml": "version = \"2\"\npermissions = [\"log\"]",
	})
	approve(t, m, "away")
	if err := m.Load("away"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"bad", "net", "exec", "host"} {
		if err := m.Load(n); err == nil {
			t.Errorf("%s: expected header error", n)
		}
	}
	approve(t, m, "net2")
	if err := m.Load("net2"); err != nil {
		t.Fatal(err)
	}
	for _, s := range m.Scripts() {
		if s.Header.Name == "net2" && s.Header.Hosts[0] != "api.example.org" {
			t.Errorf("host not normalised: %v", s.Header.Hosts)
		}
	}
	approve(t, m, "dir")
	if err := m.Load("dir"); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidNamesAreRejected(t *testing.T) {
	m, _ := setup(t, nil)
	for _, n := range []string{"../x", "a/b", "", ".hidden", "a b"} {
		if err := m.Load(n); err == nil {
			t.Errorf("%q accepted", n)
		}
		if err := m.Enable(n); err == nil {
			t.Errorf("enable %q accepted", n)
		}
	}
}

func TestSyntaxErrorReportsLine(t *testing.T) {
	m, _ := setup(t, map[string]string{"syn.lua": "x = 1\nx = = 2"})
	err := m.Load("syn")
	if err == nil || !strings.Contains(err.Error(), "syn.lua line:2") {
		t.Fatalf("got %v", err)
	}
}

func TestErrorsAreShortAndFailuresAreListed(t *testing.T) {
	m, k := setup(t, map[string]string{"r.lua": `irkki.on("join", function() while true do end end)`})
	if err := m.Load("r"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		m.Emit("join", map[string]any{"network": "n", "buffer": "#b", "nick": "x", "reason": ""})
		time.Sleep(300 * time.Millisecond)
	}
	out := k.all()
	if strings.Contains(out, "traceback") || !strings.Contains(out, "ran longer") {
		t.Fatalf("reports %q", out)
	}
	var info Info
	for _, i := range m.List() {
		if i.Name == "r" {
			info = i
		}
	}
	if !info.Failed || !strings.Contains(info.Err, "ran longer") {
		t.Fatalf("%+v", info)
	}
}

func TestAutoloadFolder(t *testing.T) {
	m, _ := setup(t, map[string]string{
		"autoload/a.lua":        `irkki.command("/aa", {}, function() end)`,
		"autoload/dir/init.lua": `irkki.command("/dd", {}, function() end)`,
		"b.lua":                 `x = 1`,
		"folder/init.lua":       `x = 2`,
	})
	m.LoadEnabled()
	if _, ok := m.Command("/aa"); !ok {
		t.Error("autoload/a.lua did not load")
	}
	if _, ok := m.Command("/dd"); !ok {
		t.Error("autoload/dir did not load")
	}
	var infos = map[string]Info{}
	for _, i := range m.List() {
		infos[i.Name] = i
	}
	if len(infos) != 4 || !infos["a"].Enabled || !infos["dir"].Enabled || infos["b"].Enabled || infos["b"].Loaded {
		t.Fatalf("%+v", infos)
	}
	// Moving in and out never loads, and keeps folder scripts whole.
	for _, n := range []string{"b", "folder"} {
		if err := m.Autoload(n); err != nil {
			t.Fatal(n, err)
		}
	}
	if _, err := os.Stat(filepath.Join(m.Root, "autoload", "b.lua")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(m.Root, "autoload", "folder", "init.lua")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(m.Root, "b.lua")); err == nil {
		t.Error("b.lua still in the scripts folder")
	}
	if err := m.Autoload("b"); err != nil {
		t.Errorf("second Autoload should be a no-op: %v", err)
	}
	if err := m.Unautoload("b"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.Root, "b.lua")); err != nil {
		t.Error(err)
	}
	// The same name in both places is refused, and nothing is overwritten.
	os.WriteFile(filepath.Join(m.Root, "a.lua"), []byte("y = 1"), 0o600)
	if err := m.Reload("a"); err == nil || !strings.Contains(err.Error(), "both") {
		t.Errorf("duplicate: %v", err)
	}
	os.Remove(filepath.Join(m.Root, "a.lua"))
	os.WriteFile(filepath.Join(m.Root, "b.lua"), []byte("y = 1"), 0o600)
	os.WriteFile(filepath.Join(m.Root, "autoload", "b.lua"), []byte("y = 2"), 0o600)
	if err := m.Unautoload("b"); err == nil {
		t.Error("overwrote a script")
	}
	// A script called autoload would shadow the folder.
	if ValidName("autoload") {
		t.Error("autoload is a valid script name")
	}
}
