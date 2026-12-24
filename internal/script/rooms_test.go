package script

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// roomHost is a controlHost that also takes room calls.
type roomHost struct {
	*controlHost
	rmu   sync.Mutex
	calls []string
}

func (h *roomHost) note(s string) { h.rmu.Lock(); h.calls = append(h.calls, s); h.rmu.Unlock() }

func (h *roomHost) Join(network, channel, key string) {
	h.note("join " + network + " " + channel + " " + key)
}
func (h *roomHost) Part(network, channel, why string) {
	h.note("part " + network + " " + channel + " " + why)
}
func (h *roomHost) Query(network, nick string)  { h.note("query " + network + " " + nick) }
func (h *roomHost) Away(network, reason string) { h.note("away " + network + " " + reason) }

func roomSetup(t *testing.T, files map[string]string) (*Manager, *roomHost) {
	t.Helper()
	m, _ := setup(t, files)
	h := &roomHost{controlHost: &controlHost{fakeHost: newHost()}}
	h.ctx.Networks[0].Away = true
	h.ctx.Networks[0].Connected = true
	h.ctx.Networks[0].Info = map[string]BufferInfo{
		"#go": {Topic: "Go talk", Unread: 4, Highlights: 1, Members: []Member{{"al", "@", false}, {"bo", "", true}}},
	}
	m.Host = h
	return m, h
}

func TestReadingRoomStateNeedsNoPermission(t *testing.T) {
	m, h := roomSetup(t, map[string]string{"r.lua": `
local ms = irkki.members("#go")
irkki.print(#ms .. " " .. ms[1].nick .. ms[1].prefix .. " " .. tostring(ms[2].away))
irkki.print(irkki.topic("#go"))
local u = irkki.unread("#go")
irkki.print(u.unread .. "/" .. u.highlights)
irkki.print(tostring(irkki.topic({network="oftc", name="#x"})))
irkki.print(tostring(irkki.unread("#nope")))
irkki.print(#irkki.members("#nope") .. "")
irkki.print(tostring(irkki.is_away()) .. tostring(irkki.is_connected()))
irkki.print(tostring(irkki.is_away("oftc")))`})
	loadAll(t, m, "r")
	want := []string{"2 al@ true", "Go talk", "4/1", "nil", "nil", "0", "truetrue", "false"}
	if strings.Join(h.prints, "|") != strings.Join(want, "|") {
		t.Fatalf("prints = %q, want %q", h.prints, want)
	}
}

func TestRoomActionsNeedControl(t *testing.T) {
	for _, call := range []string{`irkki.join("#new")`, `irkki.part("#go")`, `irkki.query("bob")`, `irkki.away("brb")`} {
		m, h := roomSetup(t, map[string]string{"r.lua": call})
		err := m.Load("r")
		if err == nil || !strings.Contains(err.Error(), `needs the "control" permission`) {
			t.Errorf("%s: err = %v", call, err)
		}
		if len(h.calls) != 0 {
			t.Errorf("%s reached the host: %v", call, h.calls)
		}
	}
}

func TestRoomActionsReachTheHost(t *testing.T) {
	m, h := roomSetup(t, map[string]string{"r.lua": header(`"control"`, "") + `
irkki.join("#new", "sekrit")
irkki.join({network="oftc", name="#x"})
irkki.part("#go", "bye")
irkki.query({network="oftc", name="bob"})
irkki.away("", "oftc")`})
	approve(t, m, "r")
	loadAll(t, m, "r")
	want := []string{"join libera #new sekrit", "join oftc #x ", "part libera #go bye", "query oftc bob", "away oftc "}
	if strings.Join(h.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %q, want %q", h.calls, want)
	}
}

func TestAwayDefaultsToTheSelectedNetwork(t *testing.T) {
	m, h := roomSetup(t, map[string]string{"r.lua": header(`"control"`, "") + `irkki.away("lunch")`})
	approve(t, m, "r")
	loadAll(t, m, "r")
	if len(h.calls) != 1 || h.calls[0] != "away libera lunch" {
		t.Fatalf("calls = %q", h.calls)
	}
}

func TestRoomActionsRefuseBadArguments(t *testing.T) {
	for name, call := range map[string]string{
		"newline channel": `irkki.join("#a\r\nPRIVMSG x :hi")`,
		"nul channel":     `irkki.join("#a\0b")`,
		"not a channel":   `irkki.join("general")`,
		"comma channel":   `irkki.join("#a,#b")`,
		"long channel":    `irkki.join("#" .. string.rep("a", 80))`,
		"key newline":     `irkki.join("#a", "k\r\nJOIN #b")`,
		"key space":       `irkki.join("#a", "two words")`,
		"part newline":    `irkki.part("#go", "bye\nQUIT")`,
		"part unknown":    `irkki.part({network="oftc", name="#nope"})`,
		"part not chan":   `irkki.part("Server")`,
		"nick newline":    `irkki.query("bob\r\nQUIT")`,
		"nick channel":    `irkki.query("#go")`,
		"nick mask":       `irkki.query("bob!u@h")`,
		"away newline":    `irkki.away("x\r\nQUIT :y")`,
		"away long":       `irkki.away(string.rep("a", 400))`,
		"no network":      `irkki.join({network="nowhere", name="#a"})`,
		"away network":    `irkki.away("x", "nowhere")`,
	} {
		m, h := roomSetup(t, map[string]string{"r.lua": header(`"control"`, "") + call})
		approve(t, m, "r")
		if err := m.Load("r"); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if len(h.calls) != 0 {
			t.Errorf("%s: reached the host: %v", name, h.calls)
		}
	}
}

func TestRoomActionsShareTheSendRateLimit(t *testing.T) {
	m, h := roomSetup(t, map[string]string{"r.lua": header(`"control"`, "") + `
for i = 1, 20 do irkki.query("bob") end`})
	approve(t, m, "r")
	err := m.Load("r")
	if err == nil || !strings.Contains(err.Error(), "too fast") {
		t.Fatalf("err = %v", err)
	}
	if len(h.calls) != sendBurst {
		t.Fatalf("%d calls got through, want %d", len(h.calls), sendBurst)
	}
}

func TestRoomActionsAreUnavailableWithoutRooms(t *testing.T) {
	m, _, _ := controlSetup(t, map[string]string{"r.lua": header(`"control"`, "") + `irkki.join("#new")`})
	approve(t, m, "r")
	err := m.Load("r")
	if err == nil || !strings.Contains(err.Error(), "not available in this client") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewEventsRegisterAndDeliver(t *testing.T) {
	m, h := roomSetup(t, map[string]string{"e.lua": `
irkki.on("topic", function(ev) irkki.print("topic " .. ev.buffer .. " " .. ev.nick .. " " .. ev.text) end)
irkki.on("kick", function(ev) irkki.print("kick " .. ev.target .. " by " .. ev.nick .. " " .. ev.reason) end)
irkki.on("mode", function(ev) irkki.print("mode " .. ev.buffer .. " " .. ev.modes .. " " .. ev.args) end)`})
	loadAll(t, m, "e")
	m.Emit("topic", map[string]any{"network": "libera", "buffer": "#go", "nick": "al", "text": "new"})
	m.Emit("kick", map[string]any{"network": "libera", "buffer": "#go", "nick": "al", "target": "bo", "reason": "spam"})
	m.Emit("mode", map[string]any{"network": "libera", "buffer": "#go", "nick": "al", "modes": "+o", "args": "bo"})
	waitPrints(t, h.fakeHost, 3)
	want := "topic #go al new|kick bo by al spam|mode #go +o bo"
	if got := strings.Join(h.prints, "|"); got != want {
		t.Fatalf("prints = %q, want %q", got, want)
	}
}

func TestReadyFiresOncePerScriptAfterLoad(t *testing.T) {
	m, h := roomSetup(t, map[string]string{
		"a.lua": `irkki.on("ready", function() irkki.print("a ready") end)`,
		"b.lua": `irkki.on("ready", function() irkki.print("b ready") end)`,
	})
	loadAll(t, m, "a")
	waitPrints(t, h.fakeHost, 1)
	loadAll(t, m, "b")
	waitPrints(t, h.fakeHost, 2)
	time.Sleep(50 * time.Millisecond)
	if got := strings.Join(h.prints, "|"); got != "a ready|b ready" {
		t.Fatalf("prints = %q: a script should hear ready once, and only for itself", got)
	}
}

func waitPrints(t *testing.T, h *fakeHost, n int) {
	t.Helper()
	for i := 0; i < 200; i++ {
		h.mu.Lock()
		got := len(h.prints)
		h.mu.Unlock()
		if got >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("waited for %d prints, got %v", n, h.prints)
}
