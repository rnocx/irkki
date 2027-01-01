//go:build cgo && !ci

package gioui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/session"
)

// Lua scripting. One script.Manager serves every network. Scripts run on their
// own goroutines and never touch window state: they read an immutable snapshot
// (ctx) and everything they ask for goes back through Manager.Update. Message
// and input filters run on the connection's reader goroutine or on the `in`
// worker, so a slow script cannot freeze the window.

type scriptState struct {
	mgr     *script.Manager
	ctx     atomic.Pointer[script.Context]
	in      chan func() // input filters, commands and loads, one at a time, in order
	out     chan func() // script sends, one at a time, in order
	post    chan func() // window-side effects of scripts, delivered in order
	done    context.Context
	stop    context.CancelFunc
	busy    bool // a load, unload or similar is running on the in worker
	rows    []scripthost.Row
	cursor  string
	source  script.Source
	draft   string
	prev    *script.Source
	events  []scriptRecord
	lastCtx time.Time
	lastBuf [2]string
	ui      scriptsUI
	windows []*scriptWindow
	keys    map[string]string // script key bindings by action: "events" or "script command"
	hidden  bool              // hide the Lua status items
	status  string            // the status text scripts set
}

type scriptRecord struct{ name, title, detail string }

// scriptsDir is <config dir>/irkki/scripts, shared with the terminal client, so
// scripts, autoload choices and approvals carry over.
func scriptsDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "irkki", "scripts"), nil
}

func (a *App) startScripts() {
	if dir, err := scriptsDir(); err == nil {
		a.startScriptsIn(dir)
	}
}

// startScriptsIn creates the manager and loads every autoloaded script. It
// runs before any network connects. Caller holds the lock or is still alone.
func (a *App) startScriptsIn(dir string) {
	sc := &a.scripts
	sc.done, sc.stop = context.WithCancel(context.Background())
	sc.mgr = script.NewManager(dir, a.scriptReport)
	sc.mgr.Host = scriptHost{a}
	sc.mgr.Trace = a.traceScript
	sc.keys = map[string]string{"events": "F8"}
	if cfg, err := core.LoadConfig(); err == nil {
		if cfg.ScriptKeys != nil {
			sc.keys = cfg.ScriptKeys
		}
		sc.hidden = cfg.HideScriptStatus
	}
	sc.in = make(chan func(), 64)
	sc.out = make(chan func(), 256)
	sc.post = make(chan func(), 1024)
	go sc.poster(a)
	a.mgr.Hooks = scriptHooks{a}
	go sc.worker(sc.in)
	go sc.worker(sc.out)
	a.refreshScriptContext()
	sc.busy = true
	sc.in <- func() {
		sc.mgr.LoadEnabled()
		a.update(func() {
			sc.busy = false
			a.refreshScriptContext()
		})
	}
}

func (a *App) stopScripts() {
	sc := &a.scripts
	if sc.stop != nil {
		sc.stop()
	}
	if sc.mgr != nil {
		sc.mgr.Close()
	}
}

// poster delivers what scripts ask of the window in the order they asked, so
// a window's lines and buttons arrive as written. Scripts never wait on it.
func (sc *scriptState) poster(a *App) {
	for {
		select {
		case <-sc.done.Done():
			return
		case fn := <-sc.post:
			a.update(fn)
		}
	}
}

// later queues fn to run on the window in order; it never blocks the script.
func (a *App) later(fn func()) {
	select {
	case a.scripts.post <- fn:
	default:
	}
}

func (sc *scriptState) worker(q chan func()) {
	for {
		select {
		case <-sc.done.Done():
			return
		case fn := <-q:
			fn()
		}
	}
}

// ---- snapshot and hooks ----------------------------------------------------

// refreshScriptContext publishes a read-only snapshot for script goroutines.
// Caller holds the lock.
func (a *App) refreshScriptContext() {
	sc := &a.scripts
	if sc.mgr == nil {
		return
	}
	sc.lastCtx = time.Now()
	c := &script.Context{Ignores: append([]string(nil), a.mgr.Prefs.IgnoreRules...)}
	if n, _ := a.currentBuffer(); n != nil {
		c.Selected = script.BufferRef{Network: n.Profile.Name, Name: a.sel.name}
	}
	for _, n := range a.networks() {
		if n.Profile.ID == "" {
			continue
		}
		nc := script.NetContext{ID: n.Profile.ID, Name: n.Profile.Name, Nick: n.State.Nick,
			Words: append([]string(nil), a.mgr.Prefs.HighlightWords...), Buffers: append([]string(nil), n.Buffers()...),
			Flags: map[string]map[string]bool{}, Away: n.Away, Connected: n.Ready,
			Info: map[string]script.BufferInfo{}}
		for _, b := range n.State.Buffers {
			info := script.BufferInfo{Topic: b.Topic, Unread: b.Unread, Highlights: b.Highlights}
			// A snapshot is rebuilt about once a second, so a very large channel
			// is cut short instead of copied whole every time.
			for _, m := range n.State.Roster.Members(b.Name) {
				if len(info.Members) == maxScriptMembers {
					break
				}
				info.Members = append(info.Members, script.Member{Nick: m.Nick, Prefix: m.Prefix, Away: m.Away})
			}
			nc.Info[b.Name] = info
		}
		for _, name := range nc.Buffers {
			for _, f := range []string{core.FlagMute, core.FlagHideEvents} {
				if n.Profile.BufferFlag(n.State.Roster, name, f) {
					if nc.Flags[name] == nil {
						nc.Flags[name] = map[string]bool{}
					}
					nc.Flags[name][f] = true
				}
			}
		}
		if enc := n.OTR(); enc != nil {
			nc.OTR = enc
		}
		c.Networks = append(c.Networks, nc)
	}
	sc.ctx.Store(c)
}

// maxScriptMembers bounds how many nicknames one buffer adds to a snapshot.
const maxScriptMembers = 2000

// scriptTick keeps the snapshot fresh and reports buffer changes. Called every frame.
func (a *App) scriptTick() {
	sc := &a.scripts
	if sc.mgr == nil {
		return
	}
	now := [2]string{}
	if n, _ := a.currentBuffer(); n != nil {
		now = [2]string{n.Profile.Name, a.sel.name}
	}
	if now != sc.lastBuf {
		prev := sc.lastBuf
		sc.lastBuf = now
		a.refreshScriptContext()
		if prev[0] != "" && now[0] != "" {
			sc.mgr.Emit("buffer", map[string]any{"network": now[0], "buffer": now[1]})
		}
	} else if time.Since(sc.lastCtx) > time.Second {
		a.refreshScriptContext()
	}
}

// scriptHooks is the session layer's view of the engine.
type scriptHooks struct{ a *App }

func (h scriptHooks) FilterIRC(netID, network string, m irc.Message) (irc.Message, bool) {
	sc := &h.a.scripts
	if event, fields, ok := scripthost.MembershipFields(network, m); ok {
		sc.mgr.Emit(event, fields)
		return m, false
	}
	return scripthost.FilterIRC(sc.mgr, sc.ctx.Load().Net(netID), m)
}

func (h scriptHooks) FilterRelay(buffer session.RelayBuffer, r relay.Response) (relay.Response, bool) {
	sc := &h.a.scripts
	return scripthost.FilterRelay(sc.mgr, func(id relay.ID) (*script.NetContext, string, bool) {
		netID, name, ok := buffer(id)
		if !ok {
			return nil, "", false
		}
		nc := sc.ctx.Load().Net(netID)
		return nc, name, nc != nil
	}, r)
}

func (h scriptHooks) Emit(event string, fields map[string]any) { h.a.scripts.mgr.Emit(event, fields) }

// ---- host ------------------------------------------------------------------

// scriptHost is the frontend side of the scripting API. Scripts call it while
// holding their own lock, so nothing here waits on the window: every method
// hands its work to a goroutine that takes the window lock itself.
type scriptHost struct{ a *App }

func (h scriptHost) Context() *script.Context { return h.a.scripts.ctx.Load() }

func (h scriptHost) Notify(text string) {
	text = scripthost.Clean(text)
	h.a.later(func() { h.a.flashScript(text) })
}

// Print shows a line to the user only, in the buffer on screen, without an
// author, so a script cannot make it look like someone said it.
func (h scriptHost) Print(text string) {
	text = scripthost.Clean(text)
	h.a.later(func() { h.a.localNotice(text) })
}

// scriptNetwork finds a network by name. Call it with the window lock held.
func (a *App) scriptNetwork(name string) *network {
	for _, n := range a.networks() {
		if n.Profile.ID != "" && strings.EqualFold(n.Profile.Name, name) {
			return n
		}
	}
	return nil
}

// scriptDo runs fn against a connected network on a worker, the way the slash
// commands do, and reports a failure as a script notice. Call it with the
// window lock held.
func (a *App) scriptDo(n *network, fn func(c session.Client) error) {
	if n.Client == nil || !n.Ready {
		a.scriptReport("", n.Profile.Name+" is not connected")
		return
	}
	c, gen := n.Client, n.Gen
	go func() {
		if err := fn(c); err != nil {
			a.update(func() {
				if n.Gen == gen {
					a.scriptReport("", err.Error())
				}
			})
		}
	}()
}

// Join, Part, Query and Away follow /join, /part, /query and /away. Join does
// not move the window to the channel: a script should not take the focus.
func (h scriptHost) Join(network, channel, key string) {
	a := h.a
	go a.update(func() {
		if n := a.scriptNetwork(network); n != nil {
			for _, name := range strings.Split(channel, ",") {
				n.Reopen(name)
			}
			a.scriptDo(n, func(c session.Client) error { return c.JoinKey(channel, key) })
		}
	})
}

func (h scriptHost) Part(network, channel, reason string) {
	a := h.a
	go a.update(func() {
		if n := a.scriptNetwork(network); n != nil {
			a.scriptDo(n, func(c session.Client) error { return c.Part(channel, reason) })
		}
	})
}

func (h scriptHost) Query(network, nick string) {
	a := h.a
	go a.update(func() {
		if n := a.scriptNetwork(network); n != nil {
			n.Open(nick)
			a.offerUnasked(n, nick)
		}
	})
}

func (h scriptHost) Away(network, reason string) {
	a := h.a
	go a.update(func() {
		if n := a.scriptNetwork(network); n != nil {
			a.scriptDo(n, func(c session.Client) error { return c.Away(reason) })
		}
	})
}

func (h scriptHost) Switch(network, name string) {
	go h.a.update(func() {
		if n, target, ok := h.a.scriptTarget(network, name); ok {
			h.a.offerUnasked(n, target)
		}
	})
}

func (h scriptHost) Ignore(mask string, remove bool) {
	go h.a.update(func() { h.a.ignoreCommand(remove, mask) })
}

func (h scriptHost) SetFlag(network, name, flag string, on bool) {
	go h.a.update(func() {
		if n, target, ok := h.a.scriptTarget(network, name); ok && target != "Server" {
			n.SetFlag(target, flag, on)
		}
	})
}

func (h scriptHost) Send(netName, name, text string, action bool) {
	a := h.a
	sc := &a.scripts
	job := func() {
		var (
			n      *network
			target string
			c      session.Client
			gen    int
			fail   string
		)
		done := make(chan struct{})
		a.update(func() {
			defer close(done)
			n, target, c, gen, fail = a.prepareScriptSend(netName, name)
		})
		select {
		case <-done:
		case <-sc.done.Done():
			return
		}
		if fail != "" {
			a.scriptReport("", fail)
			return
		}
		echo, err := c.SendChat(target, text, action)
		a.update(func() {
			if n.Gen != gen {
				return
			}
			if err != nil {
				a.scriptReport("", err.Error())
				return
			}
			if !echo {
				line := "<" + n.State.Nick + "> " + text
				if action {
					line = "* " + n.State.Nick + " " + text
				}
				n.State.Buffer(target).Add(core.Entry{Text: line, At: time.Now()})
			}
		})
	}
	select {
	case sc.out <- job:
	default:
		a.scriptReport("", "too many queued sends, dropped one")
	}
}

// scriptTarget finds an existing buffer by network name and buffer name.
func (a *App) scriptTarget(netName, name string) (*network, string, bool) {
	for _, n := range a.networks() {
		if n.Profile.ID == "" || !strings.EqualFold(n.Profile.Name, netName) {
			continue
		}
		for _, b := range n.Buffers() {
			if n.State.Roster.Same(b, name) {
				return n, b, true
			}
		}
	}
	return nil, "", false
}

// prepareScriptSend runs under the lock: it checks the destination of a script's send.
func (a *App) prepareScriptSend(netName, name string) (n *network, target string, c session.Client, gen int, fail string) {
	n, target, found := a.scriptTarget(netName, name)
	switch {
	case !found:
		return nil, "", nil, 0, "no such buffer: " + netName + " " + name
	case n.IsHostWindow(target):
		return nil, "", nil, 0, "cannot send to the host's window"
	case target == "Server":
		return nil, "", nil, 0, "cannot send to the Server buffer"
	case n.Client == nil || !n.Ready:
		return nil, "", nil, 0, n.Profile.Name + " is not connected"
	case isChannel(target) && !n.State.Roster.Has(target):
		return nil, "", nil, 0, "not in " + target
	}
	return n, target, n.Client, n.Gen, ""
}

// scriptReport may be called from any goroutine.
func (a *App) scriptReport(name, msg string) {
	label := "[script]"
	if name != "" {
		label = "[script " + name + "]"
	}
	line := label + " " + strings.TrimSpace(scripthost.Clean(msg))
	go a.update(func() {
		if len(a.networks()) > 0 {
			if n := a.networks()[0]; a.flat(n) {
				a.consoleAdd(line)
			} else {
				n.Notice("Server", line)
			}
		}
		a.flashScript(line)
	})
}

// flashScript shows a one-line message in the Scripts window or the sidebar footer.
func (a *App) flashScript(text string) {
	a.scripts.ui.status = text
	a.flash = text
	a.flashAt = time.Now()
}

func (a *App) traceScript(name, event string, err error) {
	go a.update(func() { a.recordScript(name, event, "", err) })
}

func (a *App) recordScript(name, event, result string, err error) {
	sc := &a.scripts
	if err != nil {
		event = "! " + event
		result = err.Error()
	}
	if result == "" {
		result = "Completed"
	}
	detail := []rune(scripthost.Clean(result))
	rec := scriptRecord{name, fmt.Sprintf("%s   %s   %s", time.Now().Format("15:04:05"), name, event), string(detail[:min(len(detail), 4096)])}
	if len(sc.events) == 200 {
		sc.events = sc.events[1:]
	}
	sc.events = append(sc.events, rec)
}

// ---- input and commands ------------------------------------------------------

// scriptInput offers a typed chat line to the input handlers and reports
// whether it took the line. The handlers run on the input worker; the line is
// sent afterwards, once they have answered.
func (a *App) scriptInput(n *network, text string) bool {
	sc := &a.scripts
	if sc.mgr == nil || !scripthost.WantsInput(sc.mgr, text) {
		return false
	}
	origin := a.targetFor(n, a.sel.name)
	ev := script.InputEvent{Network: n.Profile.Name, Buffer: origin.name, Text: text}
	select {
	case sc.in <- func() {
		verdict := sc.mgr.Input(ev)
		a.update(func() { a.finishScriptInput(origin, text, verdict) })
	}:
		return true
	default:
		a.localNotice("Scripts are busy. Your message was not sent; try again in a moment.")
		return true
	}
}

func (a *App) finishScriptInput(t shareTarget, text string, v script.Verdict) {
	out, ok := scripthost.InputResult(v)
	if !ok {
		return // a script swallowed it
	}
	if t.n.Gen != t.gen || !t.same() {
		t.n.Notice(t.name, "The connection or chat changed while scripts were working; message not sent: "+text)
		return
	}
	if t.n.Guest() && t.n.Ready {
		a.guestSend(t.n, t.name, out, false, t.bound)
		return
	}
	a.sendTo(t.n, t.name, out, false)
}

// scriptCommandLine runs a command a script registered. Script commands cannot
// share a name with a registry command. /away is not in the registry, so a
// script's /away replaces the built-in one.
func (a *App) scriptCommandLine(n *network, name, args string) bool {
	sc := &a.scripts
	if sc.mgr == nil {
		return false
	}
	info, ok := sc.mgr.Command(name)
	if !ok {
		return false
	}
	ctx := script.CommandContext{Buffer: a.sel.name}
	if n != nil {
		ctx.Network = n.Profile.Name
	}
	select {
	case sc.in <- func() {
		if err := sc.mgr.RunOwnedCommand(info.Script, name, strings.TrimSpace(args), ctx); err != nil {
			a.update(func() { a.scriptMessage(name+": "+err.Error(), true) })
		}
	}:
	default:
		a.localNotice("Scripts are busy; " + name + " was not run.")
	}
	return true
}

// scriptMessage tells the user how an operation went.
func (a *App) scriptMessage(text string, isErr bool) {
	text = scripthost.Clean(text)
	a.scripts.ui.status = text
	if !a.scripts.ui.open {
		a.localNotice(text)
	}
}

// scriptJob runs work on the input worker, then done on the window.
func (a *App) scriptJob(work func() func()) {
	sc := &a.scripts
	if sc.busy {
		a.scriptMessage("Scripts are busy. Try again shortly.", true)
		return
	}
	sc.rows = scripthost.Rows(sc.mgr)
	sc.busy = true
	select {
	case sc.in <- func() {
		done := work()
		a.update(func() {
			sc.busy = false
			done()
			a.refreshScriptContext()
			a.refreshScriptRows()
		})
	}:
		a.scriptMessage("Working…", false)
	default:
		sc.busy = false
		a.scriptMessage("Script queue full", true)
	}
}

func (a *App) refreshScriptRows() {
	sc := &a.scripts
	if sc.mgr != nil && !sc.busy {
		sc.rows = scripthost.Rows(sc.mgr)
	}
}

// scriptCommand handles "/script ...".
func (a *App) scriptCommand(text string) {
	sc := &a.scripts
	if sc.mgr == nil {
		a.localNotice("Scripting is unavailable: no config folder.")
		return
	}
	cmd, _ := scripthost.ParseCommand(text)
	fields := strings.Fields(text)
	if len(fields) >= 2 {
		switch strings.ToLower(fields[1]) {
		case "weechat":
			if len(fields) == 2 && a.sel.net != nil && core.IsWeeChatBackend(a.sel.net.Profile.Backend) {
				a.openScripts("WeeChat")
				return
			}
		case "edit":
			if len(fields) == 3 {
				a.openScripts("Editor")
				a.editScript(fields[2])
				return
			}
		case "events":
			if len(fields) == 2 {
				a.openScripts("Events")
				return
			}
		case "settings":
			if len(fields) == 2 {
				a.openScripts("Settings")
				return
			}
		}
	}
	switch {
	case cmd.Open:
		a.openScripts("Local")
		if cmd.Verb != "available" {
			return
		}
		a.scripts.ui.tab = 1
	case cmd.Bad:
		a.scriptMessage(scripthost.Usage, true)
		return
	case sc.busy:
		a.scriptMessage("Scripts are busy; try again shortly.", true)
		return
	}
	verb, name := cmd.Verb, cmd.Name
	if verb == "view" {
		a.openScripts("Local")
	}
	sc.rows = scripthost.Rows(sc.mgr)
	sc.busy = true
	select {
	case sc.in <- func() {
		if verb == "view" {
			code, err := scripthost.View(sc.mgr, name)
			a.update(func() { sc.busy = false; a.finishScriptView(code, err) })
			return
		}
		note, err := scripthost.Run(sc.mgr, verb, name)
		a.update(func() { sc.busy = false; a.finishScriptCommand(verb, name, text, note, err) })
	}:
		a.scriptMessage("/script "+verb+": working", false)
	default:
		sc.busy = false
		a.scriptMessage("Scripts are busy; operation not queued.", true)
	}
}

func (a *App) finishScriptView(code scripthost.Code, err error) {
	defer a.refreshScriptRows()
	if err != nil {
		a.scriptMessage("/script view: "+err.Error(), true)
		return
	}
	title := scripthost.Clean(code.Name)
	if code.Version != "" {
		title += "  " + scripthost.Clean(code.Version)
	}
	where := scripthost.Clean(code.Where)
	if code.Note != "" {
		where += " · " + scripthost.Clean(code.Note)
	}
	var b strings.Builder
	width := len(fmt.Sprint(len(code.Lines)))
	for i, l := range code.Lines {
		fmt.Fprintf(&b, "%*d  %s\n", width, i+1, l)
	}
	d := &dialogState{title: title, width: 860, paras: []string{where}, preview: strings.TrimSuffix(b.String(), "\n"), tall: true}
	d.actions = []*dlgAction{{label: "Close", primary: true, run: a.closeDialog}, {label: "Copy", run: func() { a.copyText(code.Raw) }}}
	a.openDialog(d)
}

func (a *App) finishScriptCommand(verb, name, text, note string, err error) {
	a.refreshScriptContext()
	a.recordScript(name, verb, "", err)
	defer a.refreshScriptRows()
	var need *script.ApprovalError
	if errors.As(err, &need) {
		if name != "" {
			a.scriptApproval(need.Header, func() { a.scriptCommand(text) })
		} else {
			a.scriptMessage(fmt.Sprintf("/script %s: %v; run /script load %s to review it", verb, err, need.Header.Name), true)
		}
		return
	}
	switch {
	case err != nil:
		a.scriptMessage(fmt.Sprintf("/script %s: %v", verb, err), true)
	case note != "":
		a.scriptMessage(note, false)
	case name == "":
		a.scriptMessage("/script "+verb+": done", false)
	default:
		a.scriptMessage("/script "+verb+" "+name+": done", false)
	}
}

// scriptApproval asks whether a script may have what its header asks for.
// Cancel is the first button and the default; nothing is saved unless Allow is
// chosen, and what is saved is exactly the header shown.
func (a *App) scriptApproval(h script.Header, retry func()) {
	d := &dialogState{title: "Allow script?", width: 560, paras: []string{scripthost.ApprovalText(h)}}
	d.actions = []*dlgAction{
		{label: "Cancel", run: func() { a.closeDialog(); a.scriptMessage("Script not approved", false) }},
		{label: "Allow", primary: true, run: func() {
			a.closeDialog()
			if err := a.scripts.mgr.Approve(h); err != nil {
				a.scriptMessage("Approval failed: "+err.Error(), true)
				return
			}
			retry()
		}},
	}
	a.openDialog(d)
}

// ---- editing ---------------------------------------------------------------

func (a *App) editScript(name string) {
	sc := &a.scripts
	if sc.draft != sc.source.Text {
		a.openScripts("Editor")
		if name != sc.source.Name {
			a.scriptMessage("Apply or revert "+sc.source.Name+" first.", true)
		}
		return
	}
	a.scriptJob(func() func() {
		src, err := sc.mgr.LocalSource(name)
		return func() {
			switch {
			case err != nil:
				a.scriptMessage(err.Error(), true)
			case src.Truncated:
				a.scriptMessage("The file is too large to edit.", true)
			default:
				sc.source, sc.draft = src, src.Text
				sc.ui.editor.SetText(src.Text)
				a.openScripts("Editor")
			}
		}
	})
}

func (a *App) applyDraft() {
	sc := &a.scripts
	old, text := sc.source, sc.ui.editor.Text()
	sc.draft = text
	if old.Name == "" {
		return
	}
	a.scriptJob(func() func() {
		err := sc.mgr.ApplyEdit(old, text)
		return func() {
			var need *script.ApprovalError
			if errors.As(err, &need) {
				a.scriptApproval(need.Header, func() {
					if sc.source == old && sc.ui.editor.Text() == text {
						a.applyDraft()
					} else {
						a.scriptMessage("Draft changed. Apply again to review.", true)
					}
				})
				return
			}
			a.recordScript(old.Name, "apply", "", err)
			if err != nil {
				a.scriptMessage(err.Error(), true)
				return
			}
			sc.prev = &old
			sc.source.Text = text
			a.scriptMessage(old.Name+" reloaded", false)
		}
	})
}

var sampleEvents = []string{"reconnected", "reconnecting", "history_restored", "netsplit", "away_changed", "layout_changed", "shutdown", "topic", "kick", "mode", "ready", "message", "input", "join", "part", "quit", "buffer", "connect", "disconnect"}

// tryEvent runs the draft against a sample event in isolation.
func (a *App) tryEvent() {
	sc := &a.scripts
	if sc.source.Name == "" {
		return
	}
	event, name, text := sampleEvents[sc.ui.event], sc.source.Name, sc.ui.editor.Text()
	a.scriptJob(func() func() {
		result, err := script.TryEvent(text, event)
		return func() {
			a.recordScript(name, "trial "+event, result, err)
			if err != nil {
				result = err.Error()
			}
			a.scriptMessage("Trial · "+event+" · "+result, err != nil)
		}
	})
}

func (a *App) reviewInstall(name string, update bool) {
	sc := &a.scripts
	a.scriptJob(func() func() {
		plan, err := sc.mgr.InstallPlan(name)
		return func() {
			if err != nil {
				a.scriptMessage(err.Error(), true)
				return
			}
			var lines []string
			for _, e := range plan {
				lines = append(lines, scripthost.Clean(e.Name+" "+e.Version+"  "+strings.Join(e.Permissions, ", ")))
			}
			text := "Install in this order. New scripts stay off."
			if update {
				text += " Replaces " + name + " and reloads it if it is running."
			}
			d := &dialogState{title: "Review installation", width: 560, paras: []string{text}, preview: strings.Join(lines, "\n")}
			d.actions = []*dlgAction{
				{label: "Cancel", run: func() { a.closeDialog(); a.scriptMessage("Installation canceled", false) }},
				{label: "Confirm", primary: true, run: func() {
					a.closeDialog()
					a.scriptJob(func() func() {
						note, err := sc.mgr.InstallReviewed(sc.done, plan, update)
						return func() {
							if err == nil {
								sc.cursor = name
								sc.ui.tab = 0
							}
							verb := "install"
							if update {
								verb = "update"
							}
							a.finishScriptCommand(verb, name, "/script reload "+name, note, err)
						}
					})
				}},
			}
			a.openDialog(d)
		}
	})
}
