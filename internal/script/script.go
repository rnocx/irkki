package script

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// Version is exposed to scripts as irkki.version.
const Version = "1"

// Events a script may subscribe to.
var events = map[string]bool{
	"reconnecting": true, "reconnected": true, "history_restored": true, "away_changed": true, "netsplit": true, "layout_changed": true, "shutdown": true,
	"message": true, "input": true,
	"join": true, "part": true, "quit": true,
	"connect": true, "disconnect": true, "buffer": true,
	"topic": true, "kick": true, "mode": true, "ready": true,
}

const (
	maxText   = 2000 // bytes of text a script may send or print at once
	sendBurst = 5    // sends a script may make back to back
	sendEvery = time.Second
)

type timer struct {
	fn    *lua.LFunction
	t     *time.Timer
	every time.Duration
}

// Script is one loaded script with its own Lua state.
type Script struct {
	Header  Header
	entry   string
	chunk   string
	limits  Limits
	report  func(script, msg string)
	host    Host
	mgr     *Manager
	dataDir string
	logDir  string
	// approved is true when the user's saved approval covers Header. Without it
	// the permissioned functions refuse to run.
	approved       bool
	anyPort        bool // tests only: allow ports other than 80 and 443
	resolve        func(ctx context.Context, host string) ([]netip.Addr, error)
	runCtx         context.Context
	cancel         context.CancelFunc
	inflight       atomic.Int32
	sysinfoBusy    atomic.Bool
	mediaBusy      atomic.Bool
	collectMedia   mediaCollector
	collectSysinfo func() string // nil uses the platform collector; injectable for lifecycle tests

	mu         sync.Mutex // serialises everything that touches L
	L          *lua.LState
	nhandler   int
	timers     map[int]*timer
	nextID     int
	fails      int
	lastErr    atomic.Value // string, the latest handler error
	store      map[string]any
	storeDirty bool
	tokens     float64
	tokensAt   time.Time
	windows    map[string]bool // titles of this script's open windows
	lineTokens float64
	lineTokenT time.Time

	status   atomic.Pointer[string]
	dead     atomic.Bool // unloaded
	disabled atomic.Bool // too many failures

	hmu      sync.RWMutex // guards handlers; never held across a Lua call
	handlers map[string][]*lua.LFunction
}

func newScript(src source, m *Manager) *Script {
	chunk := src.header.Name + ".lua"
	if src.dir != "" {
		chunk = src.header.Name + "/init.lua"
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Script{
		Header: src.header, entry: src.entry, chunk: chunk,
		limits: m.Limits, report: m.Report, host: m.Host, mgr: m,
		dataDir: m.dataDir(src.header.Name), logDir: m.logDir(src.header.Name),
		approved: !m.needsApproval(src.header), resolve: m.Resolve, anyPort: m.allowAnyPort,
		runCtx: ctx, cancel: cancel,
		handlers: map[string][]*lua.LFunction{},
		timers:   map[int]*timer{},
		tokens:   sendBurst,
	}
}

func (s *Script) say(format string, a ...any) {
	if s.report != nil {
		s.report(s.Header.Name, fmt.Sprintf(format, a...))
	}
}

// describe turns a Lua or guard error into one short line: no stack traceback,
// and a plain statement when a call ran out of time or memory.
func (s *Script) describe(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, "\nstack traceback"); i >= 0 {
		msg = msg[:i]
	}
	msg = strings.TrimSpace(msg)
	if strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "context canceled") {
		where := strings.TrimSpace(strings.SplitN(msg, ":", 3)[0])
		if i := strings.Index(msg, ": context"); i > 0 {
			where = msg[:i]
		}
		return fmt.Sprintf("%s: stopped, it ran longer than %v", where, s.limits.Call)
	}
	return msg
}

// run loads the script's top level.
func (s *Script) run() error {
	code, err := os.ReadFile(s.entry)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.L = newState()
	s.L.SetGlobal("irkki", s.api())
	fn, err := s.L.Load(bytes.NewReader(code), s.chunk)
	if err != nil {
		s.closeLocked()
		return err
	}
	err = guard(s.L, s.limits.Load, s.limits.HeapGrowT, func() error {
		s.L.Push(fn)
		return s.L.PCall(0, 0, nil)
	})
	if err != nil {
		s.closeLocked()
		return err
	}
	s.flushStore()
	return nil
}

var errNotRunning = errors.New("script is not running")

// Call runs fn with args under the call limits. It returns the first result.
func (s *Script) Call(fn *lua.LFunction, args ...lua.LValue) (lua.LValue, error) {
	return s.callWith(fn, func(*lua.LState) []lua.LValue { return args })
}

// callWith is Call with arguments built under the script's lock, because a Lua
// table can only be created on the state that will use it. Three failures in a
// row disable the script.
func (s *Script) callWith(fn *lua.LFunction, build func(*lua.LState) []lua.LValue) (lua.LValue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead.Load() || s.disabled.Load() {
		return lua.LNil, errNotRunning
	}
	args := build(s.L)
	var ret lua.LValue = lua.LNil
	err := guard(s.L, s.limits.Call, s.limits.HeapGrowT, func() error {
		s.L.Push(fn)
		for _, a := range args {
			s.L.Push(a)
		}
		if err := s.L.PCall(len(args), 1, nil); err != nil {
			return err
		}
		ret = s.L.Get(-1)
		s.L.Pop(1)
		return nil
	})
	if err != nil {
		s.fails++
		msg := s.describe(err)
		s.lastErr.Store(msg)
		s.say("%s", msg)
		if s.fails >= maxFailures {
			s.disabled.Store(true)
			s.stopTimersLocked()
			s.say("disabled after %d failures in a row", maxFailures)
		}
		return lua.LNil, err
	}
	s.fails = 0
	s.flushStore()
	return ret, nil
}

// LastError is the most recent handler error, or "".
func (s *Script) LastError() string {
	v, _ := s.lastErr.Load().(string)
	return v
}

// Disabled reports whether the script stopped itself after repeated failures.
func (s *Script) Disabled() bool { return s.disabled.Load() }

// Handlers returns the handlers registered for event, in registration order.
func (s *Script) Handlers(event string) []*lua.LFunction {
	if s.dead.Load() || s.disabled.Load() {
		return nil
	}
	s.hmu.RLock()
	defer s.hmu.RUnlock()
	return append([]*lua.LFunction(nil), s.handlers[event]...)
}

// Close stops timers, drops handlers and releases the Lua state.
func (s *Script) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
}

func (s *Script) closeLocked() {
	s.dead.Store(true)
	if w, ok := s.host.(Windower); ok && len(s.windows) > 0 {
		w.WindowsClosed(s.Header.Name)
	}
	s.windows = nil
	s.cancel()
	s.stopTimersLocked()
	s.hmu.Lock()
	s.handlers = map[string][]*lua.LFunction{}
	s.hmu.Unlock()
	s.nhandler = 0
	if s.mgr != nil {
		s.mgr.release(s)
	}
	if s.L != nil {
		s.L.Close()
		s.L = nil
	}
}

func (s *Script) stopTimersLocked() {
	for id, t := range s.timers {
		t.t.Stop()
		delete(s.timers, id)
	}
}

// allowSend takes a token from the script's send bucket.
func (s *Script) allowSend() bool {
	now := time.Now()
	if s.tokensAt.IsZero() {
		s.tokensAt = now
	}
	s.tokens += float64(now.Sub(s.tokensAt)) / float64(sendEvery)
	s.tokensAt = now
	if s.tokens > sendBurst {
		s.tokens = sendBurst
	}
	if s.tokens < 1 {
		return false
	}
	s.tokens--
	return true
}

// api builds the irkki table. Called with s.mu held.
func (s *Script) api() *lua.LTable {
	L := s.L
	h := L.NewTable()
	h.RawSetString("status", L.NewFunction(func(L *lua.LState) int {
		text := checkText(L, 1)
		if len(text) > 64 {
			L.ArgError(1, "status exceeds 64 bytes")
		}
		s.status.Store(&text)
		if host, ok := s.host.(interface{ StatusChanged() }); ok {
			host.StatusChanged()
		}
		return 0
	}))
	h.RawSetString("version", lua.LString(Version))
	h.RawSetString("sysinfo", L.NewFunction(s.apiSysinfo))
	h.RawSetString("nowplaying", L.NewFunction(s.apiNowPlaying))
	h.RawSetString("on", L.NewFunction(s.apiOn))
	h.RawSetString("timer", L.NewFunction(func(L *lua.LState) int { return s.apiTimer(L, false) }))
	h.RawSetString("interval", L.NewFunction(func(L *lua.LState) int { return s.apiTimer(L, true) }))
	h.RawSetString("cancel", L.NewFunction(s.apiCancel))
	h.RawSetString("send", L.NewFunction(func(L *lua.LState) int { return s.apiSend(L, false) }))
	h.RawSetString("action", L.NewFunction(func(L *lua.LState) int { return s.apiSend(L, true) }))
	h.RawSetString("say", L.NewFunction(s.apiSay))
	h.RawSetString("print", L.NewFunction(s.apiPrint))
	h.RawSetString("notify", L.NewFunction(s.apiNotify))
	h.RawSetString("nick", L.NewFunction(s.apiNick))
	h.RawSetString("network", L.NewFunction(s.apiNetwork))
	h.RawSetString("buffer", L.NewFunction(s.apiBuffer))
	h.RawSetString("networks", L.NewFunction(s.apiNetworks))
	h.RawSetString("buffers", L.NewFunction(s.apiBuffers))
	h.RawSetString("command", L.NewFunction(s.apiCommand))
	h.RawSetString("log", L.NewFunction(s.apiLog))
	h.RawSetString("http", L.NewFunction(s.apiHTTP))
	h.RawSetString("switch", L.NewFunction(s.apiSwitch))
	h.RawSetString("ignore", L.NewFunction(func(L *lua.LState) int { return s.apiIgnore(L, false) }))
	h.RawSetString("unignore", L.NewFunction(func(L *lua.LState) int { return s.apiIgnore(L, true) }))
	h.RawSetString("ignores", L.NewFunction(s.apiIgnores))
	h.RawSetString("setting", L.NewFunction(s.apiSetting))
	h.RawSetString("members", L.NewFunction(s.apiMembers))
	h.RawSetString("topic", L.NewFunction(s.apiTopic))
	h.RawSetString("unread", L.NewFunction(s.apiUnread))
	h.RawSetString("is_away", L.NewFunction(s.apiIsAway))
	h.RawSetString("is_connected", L.NewFunction(s.apiIsConnected))
	h.RawSetString("join", L.NewFunction(s.apiJoin))
	h.RawSetString("part", L.NewFunction(s.apiPart))
	h.RawSetString("query", L.NewFunction(s.apiQuery))
	h.RawSetString("away", L.NewFunction(s.apiAway))
	h.RawSetString("window", L.NewFunction(s.apiWindow))
	h.RawSetString("otr", L.NewFunction(s.apiOTR))
	h.RawSetString("store", s.storeTable(L))
	return h
}

func (s *Script) apiOn(L *lua.LState) int {
	ev := L.CheckString(1)
	fn := L.CheckFunction(2)
	if !events[ev] {
		L.ArgError(1, "unknown event "+ev)
	}
	if s.nhandler >= s.limits.Handlers {
		L.RaiseError("too many handlers (max %d)", s.limits.Handlers)
	}
	s.hmu.Lock()
	s.handlers[ev] = append(s.handlers[ev], fn)
	s.hmu.Unlock()
	s.nhandler++
	return 0
}

func (s *Script) apiTimer(L *lua.LState, repeat bool) int {
	secs := float64(L.CheckNumber(1))
	fn := L.CheckFunction(2)
	if secs < 0 || secs != secs {
		L.ArgError(1, "seconds must be a positive number")
	}
	if repeat && secs < 1 {
		L.ArgError(1, "interval must be at least 1 second")
	}
	if len(s.timers) >= s.limits.Timers {
		L.RaiseError("too many timers (max %d)", s.limits.Timers)
	}
	d := time.Duration(secs * float64(time.Second))
	s.nextID++
	id := s.nextID
	t := &timer{fn: fn}
	if repeat {
		t.every = d
	}
	t.t = time.AfterFunc(d, func() { s.fire(id) })
	s.timers[id] = t
	L.Push(lua.LNumber(id))
	return 1
}

func (s *Script) apiCancel(L *lua.LState) int {
	id := L.CheckInt(1)
	if t, ok := s.timers[id]; ok {
		t.t.Stop()
		delete(s.timers, id)
	}
	return 0
}

// fire runs a timer. It runs on the timer's own goroutine, never the UI's.
func (s *Script) fire(id int) {
	s.mu.Lock()
	t, ok := s.timers[id]
	if !ok || s.dead.Load() || s.disabled.Load() {
		s.mu.Unlock()
		return
	}
	if t.every > 0 {
		t.t.Reset(t.every)
	} else {
		delete(s.timers, id)
	}
	fn := t.fn
	s.mu.Unlock()
	s.Call(fn)
}

// text checks a string a script wants to send or show.
func checkText(L *lua.LState, n int) string {
	t := L.CheckString(n)
	if len(t) > maxText {
		L.ArgError(n, "text is too long")
	}
	if strings.ContainsAny(t, "\r\n\x00") {
		L.ArgError(n, "text must be a single line")
	}
	return t
}

func (s *Script) ctx() *Context {
	if s.host == nil {
		return nil
	}
	return s.host.Context()
}

// bufferArg reads a buffer given as {network=, name=} or as a plain name on the
// selected network.
func (s *Script) bufferArg(L *lua.LState, n int) (network, name string) {
	switch v := L.CheckAny(n).(type) {
	case lua.LString:
		name = string(v)
		if c := s.ctx(); c != nil {
			network = c.Selected.Network
		}
	case *lua.LTable:
		network = lua.LVAsString(v.RawGetString("network"))
		name = lua.LVAsString(v.RawGetString("name"))
		if network == "" {
			if c := s.ctx(); c != nil {
				network = c.Selected.Network
			}
		}
	default:
		L.ArgError(n, "buffer must be a name or a {network, name} table")
	}
	if name == "" || strings.ContainsAny(name, " \r\n\x00,") {
		L.ArgError(n, "invalid buffer name")
	}
	return network, name
}

func (s *Script) apiSend(L *lua.LState, action bool) int {
	network, name := s.bufferArg(L, 1)
	text := checkText(L, 2)
	s.send(L, network, name, text, action)
	return 0
}

func (s *Script) apiSay(L *lua.LState) int {
	text := checkText(L, 1)
	c := s.ctx()
	if c == nil || c.Selected.Name == "" || c.Selected.Name == "Server" {
		L.RaiseError("no chat buffer is selected")
	}
	s.send(L, c.Selected.Network, c.Selected.Name, text, false)
	return 0
}

func (s *Script) send(L *lua.LState, network, name, text string, action bool) {
	if s.host == nil {
		L.RaiseError("%v", errNoHost)
	}
	if text == "" {
		L.RaiseError("nothing to send")
	}
	if !s.allowSend() {
		L.RaiseError("sending too fast (limit %d, then one per second)", sendBurst)
	}
	s.host.Send(network, name, text, action)
}

func (s *Script) apiPrint(L *lua.LState) int {
	text := checkText(L, 1)
	if s.host != nil {
		s.host.Print(text)
	}
	return 0
}

func (s *Script) apiNotify(L *lua.LState) int {
	text := checkText(L, 1)
	if s.host != nil {
		s.host.Notify(text)
	}
	return 0
}

func (s *Script) apiNick(L *lua.LState) int {
	if n := s.ctx().Current(); n != nil {
		L.Push(lua.LString(n.Nick))
	} else {
		L.Push(lua.LNil)
	}
	return 1
}

func (s *Script) apiNetwork(L *lua.LState) int {
	if c := s.ctx(); c != nil && c.Selected.Network != "" {
		L.Push(lua.LString(c.Selected.Network))
	} else {
		L.Push(lua.LNil)
	}
	return 1
}

func bufferTable(L *lua.LState, network, name string) *lua.LTable {
	t := L.CreateTable(0, 2)
	t.RawSetString("network", lua.LString(network))
	t.RawSetString("name", lua.LString(name))
	return t
}

func (s *Script) apiBuffer(L *lua.LState) int {
	if c := s.ctx(); c != nil && c.Selected.Name != "" {
		L.Push(bufferTable(L, c.Selected.Network, c.Selected.Name))
	} else {
		L.Push(lua.LNil)
	}
	return 1
}

func (s *Script) apiNetworks(L *lua.LState) int {
	t := L.NewTable()
	if c := s.ctx(); c != nil {
		for _, n := range c.Networks {
			t.Append(lua.LString(n.Name))
		}
	}
	L.Push(t)
	return 1
}

func (s *Script) apiBuffers(L *lua.LState) int {
	t := L.NewTable()
	if c := s.ctx(); c != nil {
		for _, n := range c.Networks {
			for _, b := range n.Buffers {
				t.Append(bufferTable(L, n.Name, b))
			}
		}
	}
	L.Push(t)
	return 1
}
