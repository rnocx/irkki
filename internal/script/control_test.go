package script

import (
	"strings"
	"sync"
	"testing"
)

// controlHost is a fakeHost that also steers the client.
type controlHost struct {
	*fakeHost
	cmu      sync.Mutex
	switches []string
	ignores  []string
	flags    []string
}

func (h *controlHost) Switch(network, name string) {
	h.cmu.Lock()
	h.switches = append(h.switches, network+" "+name)
	h.cmu.Unlock()
}
func (h *controlHost) SetFlag(network, name, flag string, on bool) {
	h.cmu.Lock()
	h.flags = append(h.flags, network+" "+name+" "+flag+" "+map[bool]string{true: "on", false: "off"}[on])
	h.cmu.Unlock()
}
func (h *controlHost) Ignore(mask string, remove bool) {
	h.cmu.Lock()
	op := "+"
	if remove {
		op = "-"
	}
	h.ignores = append(h.ignores, op+mask)
	h.cmu.Unlock()
}

func controlSetup(t *testing.T, files map[string]string) (*Manager, *controlHost, *sink) {
	t.Helper()
	m, k := setup(t, files)
	h := &controlHost{fakeHost: newHost()}
	h.ctx.Ignores = []string{"spammer", "*!*@bad.example"}
	m.Host = h
	return m, h, k
}

func TestControlCallsNeedThePermission(t *testing.T) {
	m, h, _ := controlSetup(t, map[string]string{"c.lua": `irkki.switch("#x")`})
	err := m.Load("c")
	if err == nil || !strings.Contains(err.Error(), `needs the "control" permission`) {
		t.Fatalf("err = %v", err)
	}
	if len(h.switches) != 0 {
		t.Fatalf("switched without permission: %v", h.switches)
	}
}

func TestSwitchAndIgnoreReachTheHost(t *testing.T) {
	m, h, _ := controlSetup(t, map[string]string{"c.lua": header(`"control"`, "") + `
irkki.switch({network="oftc", name="#x"})
irkki.ignore("troll")
irkki.unignore("spammer")
n = #irkki.ignores()
irkki.print("rules " .. n)`})
	approve(t, m, "c")
	loadAll(t, m, "c")
	if len(h.switches) != 1 || h.switches[0] != "oftc #x" {
		t.Fatalf("switches = %v", h.switches)
	}
	if strings.Join(h.ignores, ",") != "+troll,-spammer" {
		t.Fatalf("ignores = %v", h.ignores)
	}
	if len(h.prints) != 1 || h.prints[0] != "rules 2" {
		t.Fatalf("prints = %v", h.prints)
	}
}

func TestSwitchRefusesUnknownBuffersAndBadMasks(t *testing.T) {
	for name, body := range map[string]string{
		"nobuf":   `irkki.switch({network="oftc", name="#missing"})`,
		"space":   `irkki.ignore("a b")`,
		"comma":   `irkki.ignore("a,b")`,
		"empty":   `irkki.ignore("  ")`,
		"toolong": `irkki.ignore(string.rep("a", 200))`,
	} {
		m, h, _ := controlSetup(t, map[string]string{"c.lua": header(`"control"`, "") + body})
		approve(t, m, "c")
		if err := m.Load("c"); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if len(h.switches)+len(h.ignores) != 0 {
			t.Errorf("%s: reached the host", name)
		}
	}
}

func TestControlIsUnavailableWithoutAController(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"c.lua": header(`"control"`, "") + `irkki.ignore("x")`})
	approve(t, m, "c")
	err := m.Load("c")
	if err == nil || !strings.Contains(err.Error(), "not available in this client") {
		t.Fatalf("err = %v", err)
	}
}

func TestSettingReadsFreelyAndWritesWithControl(t *testing.T) {
	m, h, _ := controlSetup(t, map[string]string{
		"r.lua": `local on = irkki.setting({network="libera", name="#go"}, "mute")
irkki.print("mute=" .. tostring(on))`,
		"w.lua": header(`"control"`, "") + `irkki.setting({network="libera", name="#go"}, "hide_events", true)
irkki.setting("#go", "mute", false)`,
	})
	h.ctx.Networks[0].Flags = map[string]map[string]bool{"#go": {"mute": true}}
	loadAll(t, m, "r")
	if len(h.prints) != 1 || h.prints[0] != "mute=true" {
		t.Fatalf("prints = %v", h.prints)
	}
	approve(t, m, "w")
	loadAll(t, m, "w")
	if strings.Join(h.flags, ",") != "libera #go hide_events on,libera #go mute off" {
		t.Fatalf("flags = %v", h.flags)
	}
}

func TestSettingRefusesBadInput(t *testing.T) {
	for name, body := range map[string]string{
		"key":    `irkki.setting("#go", "color", true)`,
		"value":  `irkki.setting("#go", "mute", "yes")`,
		"nobuf":  `irkki.setting({network="oftc", name="#nope"}, "mute", true)`,
		"server": `irkki.setting("Server", "mute", true)`,
	} {
		m, h, _ := controlSetup(t, map[string]string{"c.lua": header(`"control"`, "") + body})
		approve(t, m, "c")
		if err := m.Load("c"); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if len(h.flags) != 0 {
			t.Errorf("%s: reached the host", name)
		}
	}
	m, _, _ := controlSetup(t, map[string]string{"c.lua": `irkki.setting("#go", "mute", true)`})
	if err := m.Load("c"); err == nil || !strings.Contains(err.Error(), `"control"`) {
		t.Fatalf("write without permission: %v", err)
	}
}
