package script

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSysinfoNeedsPermission(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"p.lua": `irkki.sysinfo(function() end)`})
	if err := m.Load("p"); err == nil || !strings.Contains(err.Error(), `needs the "sysinfo" permission`) {
		t.Fatalf("got %v", err)
	}
}

func TestSysinfoAsyncAndUnload(t *testing.T) {
	for _, unload := range []bool{false, true} {
		t.Run(map[bool]string{false: "callback", true: "unload"}[unload], func(t *testing.T) {
			m, h, k := withHost(t, map[string]string{"p.lua": header(`"sysinfo"`, "") + `
irkki.command("/probe", {}, function()
  irkki.sysinfo(function(err, info) assert(err == nil); irkki.notify(info) end)
  assert(not pcall(irkki.sysinfo, function() end))
end)`})
			approve(t, m, "p")
			loadAll(t, m, "p")
			release, done := make(chan struct{}), make(chan struct{})
			m.Scripts()[0].collectSysinfo = func() string { defer close(done); <-release; return "OS: test | GPU: test" }
			if err := m.RunCommand("/probe", "", CommandContext{}); err != nil {
				t.Fatal(err)
			}
			if unload {
				m.Unload("p")
			}
			close(release)
			<-done
			if !unload {
				if got := waitNotes(t, h, 1); got[0] != "OS: test | GPU: test" {
					t.Fatalf("notes %v", got)
				}
			} else {
				time.Sleep(20 * time.Millisecond)
				h.mu.Lock()
				defer h.mu.Unlock()
				if len(h.notes) != 0 {
					t.Fatalf("late callback: %v", h.notes)
				}
			}
			if got := k.all(); got != "" {
				t.Fatal(got)
			}
		})
	}
}

func TestOfficialSysinfoScript(t *testing.T) {
	code, err := os.ReadFile(filepath.Join(officialScripts(t), "sysinfo.lua"))
	if err != nil {
		t.Fatal(err)
	}
	m, h, k := withHost(t, map[string]string{"sysinfo.lua": string(code)})
	approve(t, m, "sysinfo")
	loadAll(t, m, "sysinfo")
	s := m.Scripts()[0]
	s.collectSysinfo = func() string { return "OS: test | GPU: test" }
	c := CommandContext{Network: "libera", Buffer: "#original"}
	if err := m.RunCommand("/sysinfo", "show", c); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300 && s.sysinfoBusy.Load(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	h.mu.Lock()
	if len(h.sends) != 0 || len(h.prints) != 1 || h.prints[0] != "OS: test | GPU: test" {
		t.Fatalf("preview: %v, %v", h.sends, h.prints)
	}
	h.mu.Unlock()
	release := make(chan struct{})
	s.collectSysinfo = func() string { <-release; return "OS: test | GPU: test" }
	m.RunCommand("/sysinfo", "", c)
	// The selected buffer already differs from the command's destination.
	close(release)
	for i := 0; i < 300 && s.sysinfoBusy.Load(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	h.mu.Lock()
	if len(h.sends) != 1 || h.sends[0].name != "#original" || h.sends[0].network != "libera" {
		t.Fatalf("sends: %v", h.sends)
	}
	h.mu.Unlock()
	m.RunCommand("/sysinfo", "bad", c)
	m.RunCommand("/sysinfo", "", CommandContext{Network: "libera", Buffer: "Server"})
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.sends) != 1 || len(h.prints) != 3 {
		t.Fatalf("invalid input: sends %v prints %v", h.sends, h.prints)
	}
	if got := k.all(); got != "" {
		t.Fatal(got)
	}
}
