package script

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type sent struct {
	network, name, text string
	action              bool
}

type fakeHost struct {
	mu     sync.Mutex
	ctx    *Context
	sends  []sent
	prints []string
	notes  []string
}

func (h *fakeHost) Context() *Context { return h.ctx }
func (h *fakeHost) Send(n, b, t string, a bool) {
	h.mu.Lock()
	h.sends = append(h.sends, sent{n, b, t, a})
	h.mu.Unlock()
}
func (h *fakeHost) Print(t string)  { h.mu.Lock(); h.prints = append(h.prints, t); h.mu.Unlock() }
func (h *fakeHost) Notify(t string) { h.mu.Lock(); h.notes = append(h.notes, t); h.mu.Unlock() }

func newHost() *fakeHost {
	return &fakeHost{ctx: &Context{
		Selected: BufferRef{"libera", "#go"},
		Networks: []NetContext{
			{ID: "1", Name: "libera", Nick: "me", Buffers: []string{"Server", "#go"}},
			{ID: "2", Name: "oftc", Nick: "me2", Buffers: []string{"#x"}},
		},
	}}
}

func withHost(t *testing.T, files map[string]string) (*Manager, *fakeHost, *sink) {
	t.Helper()
	m, k := setup(t, files)
	h := newHost()
	m.Host = h
	return m, h, k
}

func loadAll(t *testing.T, m *Manager, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := m.Load(n); err != nil {
			t.Fatalf("load %s: %v", n, err)
		}
	}
}

func msg(text string) MessageEvent {
	return MessageEvent{Network: "libera", Buffer: "#go", Nick: "bob", Text: text, Time: time.Unix(100, 0)}
}

func TestMessageChainOrderAndRewrite(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{
		"a.lua": `irkki.on("message", function(ev) return ev.text .. " A" end)`,
		"b.lua": `irkki.on("message", function(ev) return ev.text .. " B" end)`,
		"c.lua": `irkki.on("message", function(ev) end)`,
	})
	loadAll(t, m, "a", "b", "c")
	v := m.Message(msg("hi"))
	if v.Hide || !v.Changed || v.Text != "hi A B" {
		t.Fatalf("got %+v", v)
	}
}

func TestMessageFalseStopsTheChain(t *testing.T) {
	m, h, _ := withHost(t, map[string]string{
		"a.lua": `irkki.on("message", function(ev) if ev.text:find("spam") then return false end end)`,
		"b.lua": `irkki.on("message", function(ev) irkki.notify("b saw " .. ev.text) end)`,
	})
	loadAll(t, m, "a", "b")
	if v := m.Message(msg("buy spam")); !v.Hide {
		t.Fatalf("not hidden: %+v", v)
	}
	if len(h.notes) != 0 {
		t.Fatalf("later handler ran after false: %v", h.notes)
	}
	if v := m.Message(msg("hello")); v.Hide || v.Changed || len(h.notes) != 1 {
		t.Fatalf("clean line mishandled: %+v %v", v, h.notes)
	}
}

func TestMessageFieldsAndNoCrossTalk(t *testing.T) {
	m, h, _ := withHost(t, map[string]string{
		"a.lua": `irkki.on("message", function(ev)
  ev.nick = "mallory"
  irkki.notify(table.concat({ev.network, ev.buffer, ev.nick, ev.text, tostring(ev.action), tostring(ev.self), tostring(ev.highlight), ev.time}, "|"))
end)`,
		"b.lua": `irkki.on("message", function(ev) irkki.notify(ev.nick) end)`,
	})
	loadAll(t, m, "a", "b")
	e := msg("yo")
	e.Highlight = true
	m.Message(e)
	if len(h.notes) != 2 || h.notes[0] != "libera|#go|mallory|yo|false|false|true|100" || h.notes[1] != "bob" {
		t.Fatalf("notes = %q", h.notes)
	}
}

func TestMessageRewriteIsSingleLine(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"a.lua": `irkki.on("message", function(ev) return "x\r\nPRIVMSG #a :y" end)`})
	loadAll(t, m, "a")
	if v := m.Message(msg("hi")); strings.ContainsAny(v.Text, "\r\n") {
		t.Fatalf("newline survived: %q", v.Text)
	}
}

func TestFailingHandlerDoesNotBlockTheChain(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{
		"a.lua": `irkki.on("message", function(ev) error("boom") end)`,
		"b.lua": `irkki.on("message", function(ev) return "ok" end)`,
	})
	loadAll(t, m, "a", "b")
	if v := m.Message(msg("hi")); v.Text != "ok" {
		t.Fatalf("got %+v", v)
	}
}

func TestInputFilter(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"a.lua": `irkki.on("input", function(ev)
  if ev.text == "secret" then return false end
  return ev.text:upper()
end)`})
	loadAll(t, m, "a")
	if !m.Wants("input") || m.Wants("message") {
		t.Fatal("Wants wrong")
	}
	if v := m.Input(InputEvent{"libera", "#go", "secret"}); !v.Hide {
		t.Fatal("not swallowed")
	}
	if v := m.Input(InputEvent{"libera", "#go", "hi"}); v.Text != "HI" {
		t.Fatalf("got %+v", v)
	}
}

func TestWantsFollowsUnload(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"a.lua": `irkki.on("message", function() end)`})
	loadAll(t, m, "a")
	if !m.Wants("message") {
		t.Fatal("expected handler")
	}
	m.Unload("a")
	if m.Wants("message") {
		t.Fatal("handler survived unload")
	}
}

func TestActions(t *testing.T) {
	m, h, _ := withHost(t, map[string]string{"a.lua": `
irkki.send({network = "oftc", name = "#x"}, "one")
irkki.send("#other", "two")
irkki.action("#go", "waves")
irkki.say("three")
irkki.print("shown")
irkki.notify("status")`})
	loadAll(t, m, "a")
	want := []sent{{"oftc", "#x", "one", false}, {"libera", "#other", "two", false}, {"libera", "#go", "waves", true}, {"libera", "#go", "three", false}}
	if len(h.sends) != len(want) {
		t.Fatalf("sends = %+v", h.sends)
	}
	for i := range want {
		if h.sends[i] != want[i] {
			t.Errorf("send %d = %+v, want %+v", i, h.sends[i], want[i])
		}
	}
	if len(h.prints) != 1 || h.prints[0] != "shown" || len(h.notes) != 1 {
		t.Fatalf("prints=%v notes=%v", h.prints, h.notes)
	}
}

func TestSendRejectsBadInput(t *testing.T) {
	for _, body := range []string{
		`irkki.send("#a", "x\nQUIT")`, `irkki.send("#a", "x\r")`, `irkki.send("#a b", "x")`,
		`irkki.send("", "x")`, `irkki.send("#a", "")`, `irkki.send("#a", string.rep("x", 5000))`,
		`irkki.send({}, "x")`, `irkki.send(5, "x")`, `irkki.print("a\nb")`,
	} {
		m, h, _ := withHost(t, map[string]string{"a.lua": body})
		if err := m.Load("a"); err == nil {
			t.Errorf("%s: accepted", body)
		}
		if len(h.sends)+len(h.prints) != 0 {
			t.Errorf("%s: effect leaked", body)
		}
	}
}

func TestSayNeedsAChatBuffer(t *testing.T) {
	m, h, _ := withHost(t, map[string]string{"a.lua": `irkki.say("x")`})
	h.ctx.Selected = BufferRef{"libera", "Server"}
	if err := m.Load("a"); err == nil {
		t.Fatal("say to Server accepted")
	}
}

func TestSendRateLimit(t *testing.T) {
	m, h, _ := withHost(t, map[string]string{"a.lua": `
for i = 1, 20 do pcall(irkki.send, "#go", "m" .. i) end`})
	loadAll(t, m, "a")
	if len(h.sends) != sendBurst {
		t.Fatalf("%d sends went through, want burst of %d", len(h.sends), sendBurst)
	}
}

func TestContextAPI(t *testing.T) {
	m, h, _ := withHost(t, map[string]string{"a.lua": `
assert(irkki.nick() == "me")
assert(irkki.network() == "libera")
assert(irkki.buffer().name == "#go" and irkki.buffer().network == "libera")
local nets = irkki.networks()
assert(#nets == 2 and nets[2] == "oftc")
local bufs = irkki.buffers()
assert(#bufs == 3 and bufs[3].network == "oftc" and bufs[3].name == "#x")
bufs[1].name = "changed"
assert(irkki.buffers()[1].name == "Server")`})
	loadAll(t, m, "a")
	_ = h
	m2, _ := setup(t, map[string]string{"b.lua": `assert(irkki.nick() == nil and irkki.buffer() == nil and #irkki.networks() == 0)`})
	loadAll(t, m2, "b")
}

func TestStorePersists(t *testing.T) {
	files := map[string]string{"s.lua": `
irkki.on("message", function(ev)
  local n = irkki.store.get("count") or 0
  irkki.store.set("count", n + 1)
  irkki.store.set("seen", {nick = ev.nick, list = {1, 2, 3}, ok = true})
end)
irkki.on("input", function(ev) irkki.store.delete("count") end)`}
	m, _, _ := withHost(t, files)
	loadAll(t, m, "s")
	m.Message(msg("a"))
	m.Message(msg("b"))
	b, err := os.ReadFile(filepath.Join(m.Root, "data", "s", "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"count":2`) || !strings.Contains(string(b), `"nick":"bob"`) {
		t.Fatalf("store = %s", b)
	}
	if st, _ := os.Stat(filepath.Join(m.Root, "data", "s", "store.json")); st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
	m.Reload("s")
	m.Message(msg("c"))
	b, _ = os.ReadFile(filepath.Join(m.Root, "data", "s", "store.json"))
	if !strings.Contains(string(b), `"count":3`) {
		t.Fatalf("store did not survive reload: %s", b)
	}
	m.Input(InputEvent{Text: "x"})
	b, _ = os.ReadFile(filepath.Join(m.Root, "data", "s", "store.json"))
	if strings.Contains(string(b), "count") {
		t.Fatalf("delete not saved: %s", b)
	}
}

func TestStoreRejectsFunctionsAndCycles(t *testing.T) {
	for _, body := range []string{
		`irkki.store.set("k", function() end)`,
		`local t = {} t.t = t irkki.store.set("k", t)`,
		`irkki.store.set("k", {[1.5] = "x"})`,
		`irkki.store.set("k", nil)`,
	} {
		m, _, _ := withHost(t, map[string]string{"a.lua": body})
		if err := m.Load("a"); err == nil {
			t.Errorf("%s: accepted", body)
		}
	}
}

func TestStoreIsPerScript(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{
		"a.lua": `irkki.store.set("k", "a")`,
		"b.lua": `assert(irkki.store.get("k") == nil)`,
	})
	loadAll(t, m, "a", "b")
}

func TestReservedNames(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"data/init.lua": `x=1`})
	for _, n := range []string{"data", "logs", "state"} {
		if err := m.Load(n); err == nil {
			t.Errorf("%s accepted", n)
		}
	}
}

func TestEmit(t *testing.T) {
	m, h, _ := withHost(t, map[string]string{"j.lua": `
irkki.on("join", function(ev) irkki.notify(ev.nick .. "@" .. ev.buffer) end)
irkki.on("quit", function(ev) error("boom") end)`})
	loadAll(t, m, "j")
	m.Emit("join", map[string]any{"network": "libera", "buffer": "#go", "nick": "al", "reason": ""})
	m.Emit("part", map[string]any{}) // nobody listens: ignored
	for i := 0; i < 100; i++ {
		h.mu.Lock()
		n := len(h.notes)
		h.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(h.notes) != 1 || h.notes[0] != "al@#go" {
		t.Fatalf("notes = %v", h.notes)
	}
}

func TestEmitDoesNotBlockOnASlowScript(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"j.lua": `irkki.on("join", function() while true do end end)`})
	loadAll(t, m, "j")
	start := time.Now()
	for i := 0; i < 500; i++ {
		m.Emit("join", map[string]any{})
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatalf("Emit blocked for %v", time.Since(start))
	}
}

func TestMessageHandlerTimeoutDoesNotHang(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"a.lua": `irkki.on("message", function() while true do end end)`})
	loadAll(t, m, "a")
	start := time.Now()
	v := m.Message(msg("hi"))
	if v.Hide || v.Changed || time.Since(start) > time.Second {
		t.Fatalf("%+v after %v", v, time.Since(start))
	}
}
