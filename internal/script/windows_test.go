package script

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type windowHost struct {
	*fakeHost
	wmu sync.Mutex
	ops []string
}

func (h *windowHost) add(op string)          { h.wmu.Lock(); h.ops = append(h.ops, op); h.wmu.Unlock() }
func (h *windowHost) WindowOpen(s, t string) { h.add("open " + s + "/" + t) }
func (h *windowHost) WindowPrint(s, t, x string) {
	h.add("print " + s + "/" + t + " " + x)
}
func (h *windowHost) WindowClear(s, t string) { h.add("clear " + s + "/" + t) }
func (h *windowHost) WindowShow(s, t string)  { h.add("show " + s + "/" + t) }
func (h *windowHost) WindowClose(s, t string) { h.add("close " + s + "/" + t) }
func (h *windowHost) WindowsClosed(s string)  { h.add("dropped " + s) }

func windowSetup(t *testing.T, files map[string]string) (*Manager, *windowHost) {
	t.Helper()
	m, k := setup(t, files)
	_ = k
	h := &windowHost{fakeHost: newHost()}
	m.Host = h
	return m, h
}

func TestWindowOpensPrintsAndClosesUnderTheScriptsName(t *testing.T) {
	m, h := windowSetup(t, map[string]string{"urls.lua": `
local w = irkki.window("links")
w:print("one")
w:print("two")
w:clear()
w:show()
local again = irkki.window("links")
again:print("three")
w:close()`})
	loadAll(t, m, "urls")
	want := "open urls/links,print urls/links one,print urls/links two,clear urls/links,show urls/links,print urls/links three,close urls/links"
	if got := strings.Join(h.ops, ","); got != want {
		t.Fatalf("ops:\n got %s\nwant %s", got, want)
	}
}

func TestWindowsAreDroppedWhenTheScriptUnloads(t *testing.T) {
	m, h := windowSetup(t, map[string]string{"urls.lua": `irkki.window("a"):print("x")`})
	loadAll(t, m, "urls")
	m.Unload("urls")
	if last := h.ops[len(h.ops)-1]; last != "dropped urls" {
		t.Fatalf("ops = %v", h.ops)
	}
	m2, h2 := windowSetup(t, map[string]string{"quiet.lua": `irkki.print("no windows")`})
	loadAll(t, m2, "quiet")
	m2.Unload("quiet")
	if len(h2.ops) != 0 {
		t.Fatalf("a script without windows reported a drop: %v", h2.ops)
	}
}

func TestWindowRefusesBadUseAndLimits(t *testing.T) {
	for name, body := range map[string]string{
		"slash":   `irkki.window("a/b")`,
		"empty":   `irkki.window("")`,
		"long":    `irkki.window(string.rep("a", 41))`,
		"control": `irkki.window("a\tb")`,
		"dot":     `local w = irkki.window("a"); w.print("no colon")`,
		"multi":   `irkki.window("a"):print("one\ntwo")`,
		"closed":  `local w = irkki.window("a"); w:close(); w:print("x")`,
		"many":    `for i = 1, 6 do irkki.window("w" .. i) end`,
	} {
		m, _ := windowSetup(t, map[string]string{"c.lua": body})
		if err := m.Load("c"); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	m, _, _ := withHost(t, map[string]string{"c.lua": `irkki.window("a")`})
	if err := m.Load("c"); err == nil || !strings.Contains(err.Error(), "not available in this client") {
		t.Fatalf("no Windower: %v", err)
	}
}

func TestWindowPrintIsRateLimited(t *testing.T) {
	m, h := windowSetup(t, map[string]string{"c.lua": `local w = irkki.window("a")
for i = 1, 500 do w:print("line " .. i) end`})
	loadAll(t, m, "c")
	prints := 0
	for _, op := range h.ops {
		if strings.HasPrefix(op, "print ") {
			prints++
		}
	}
	if prints < 90 || prints > 120 {
		t.Fatalf("prints = %d, want about %d", prints, printBurst)
	}
}

func TestUrlsExampleCollectsLinksIntoAWindow(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(officialScripts(t), "urls.lua"))
	if err != nil {
		t.Fatal(err)
	}
	m, h := windowSetup(t, map[string]string{"urls.lua": string(b)})
	loadAll(t, m, "urls")
	if len(h.ops) != 0 {
		t.Fatalf("opened a window at load: %v", h.ops)
	}
	m.Message(msg("see https://example.org/a?b=1#c and (http://example.net) ok"))
	own := msg("my own https://example.com")
	own.Self = true
	m.Message(own)
	if err := m.RunCommand("/urls", "", CommandContext{Network: "libera", Buffer: "#go"}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(h.ops, "\n")
	for _, want := range []string{
		"open urls/links",
		"print urls/links libera #go <bob> https://example.org/a?b=1#c",
		"print urls/links libera #go <bob> http://example.net",
		"show urls/links",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "example.com") {
		t.Error("collected your own link")
	}
}
