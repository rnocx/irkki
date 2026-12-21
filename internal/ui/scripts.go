package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
)

// One script manager serves every network window. Scripts run on their own
// goroutines and never touch Fyne objects: they read a snapshot of the
// workspace (ctx), and everything they ask for goes back through fyne.Do. The
// workspace is only ever touched from Fyne's UI goroutine.
type scriptState struct {
	scriptTools
	mgr     *script.Manager
	ctx     atomic.Pointer[script.Context] // read-only view for script goroutines
	in      chan func()                    // input filters, commands and loads, one at a time, in order
	out     chan func()                    // script sends, one at a time, in order
	done    context.Context
	stop    context.CancelFunc
	busy    bool // a load, unload or similar is running on the in worker
	rows    []scripthost.Row
	cursor  string
	dialog  *scriptsDialog
	windows []*scriptWindow // read-only windows scripts have opened
	lastBuf [2]string       // network and buffer last reported to scripts
}

// scriptBuffer says where a relay buffer id belongs. The reader goroutine can
// read it; the UI-only binding table it mirrors cannot be read there.
type scriptBuffer struct{ netID, name string }

// statusNotice remembers what the status line said before a script's notice.
type statusNotice struct {
	base, shown string
	seq         int
}

// scriptsDir is <config dir>/irkki/scripts, next to config.toml. The terminal
// client uses the same folder, so scripts, autoload choices and approvals are
// shared.
func scriptsDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "irkki", "scripts"), nil
}

// startScripts creates the script manager and loads every autoloaded script.
// It runs before any network connects.
func (s *workspace) startScripts() {
	dir, err := scriptsDir()
	if err != nil {
		return
	}
	s.startScriptsIn(dir)
}

func (s *workspace) startScriptsIn(dir string) {
	sc := &s.scripting
	sc.done, sc.stop = context.WithCancel(context.Background())
	sc.mgr = script.NewManager(dir, s.scriptReport)
	sc.mgr.Host = scriptHost{s}
	sc.mgr.Trace = s.traceScript
	sc.keys = map[string]string{"events": "F8"}
	if cfg, err := core.LoadConfig(); err == nil {
		if cfg.ScriptKeys != nil {
			sc.keys = cfg.ScriptKeys
		}
		sc.hidden = cfg.HideScriptStatus
	}
	if s.active != nil {
		s.active.view.installShortcuts()
	}
	sc.in = make(chan func(), 64)
	sc.out = make(chan func(), 256)
	go sc.worker(sc.in)
	go sc.worker(sc.out)
	s.refreshScriptContext()
	sc.busy = true
	sc.in <- func() {
		sc.mgr.LoadEnabled()
		fyne.Do(func() {
			sc.busy = false
			s.refreshScriptContext()
			s.refreshScriptsDialog()
		})
	}
}

// stopScripts ends the workers and every script.
func (s *workspace) stopScripts() {
	sc := &s.scripting
	if sc.stop != nil {
		sc.stop()
	}
	if sc.mgr != nil {
		sc.mgr.Close()
	}
}

// worker runs queued script work one item at a time, in order.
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

// refreshScriptContext publishes a read-only snapshot for script goroutines.
func (s *workspace) refreshScriptContext() {
	sc := &s.scripting
	if sc.mgr == nil {
		return
	}
	c := &script.Context{}
	if s.active != nil && s.active.view.profile.ID != "" {
		c.Selected = script.BufferRef{Network: s.active.view.profile.Name, Name: s.active.view.target}
	}
	for _, n := range s.networks {
		v := n.view
		if v.profile.ID == "" {
			continue
		}
		if c.Ignores == nil {
			c.Ignores = append([]string(nil), v.ignoreRules...)
		}
		var encryption script.OTRSession
		if rc, ok := v.client.(*relayCommands); ok {
			encryption = rc.otr()
		} else {
			encryption, _ = v.client.(script.OTRSession)
		}
		c.Networks = append(c.Networks, script.NetContext{OTR: encryption, ID: v.profile.ID, Name: v.profile.Name, Nick: v.nick,
			Words:   append([]string(nil), v.highlightWords...),
			Buffers: append([]string(nil), v.channels...), Flags: v.bufferFlagsForScripts()})
	}
	sc.ctx.Store(c)
}

// selectionChanged refreshes the snapshot and tells scripts when the buffer on
// screen is a different one. Several code paths change the selection (a click,
// a shortcut, a new tab); comparing with the last report counts each change once.
func (s *workspace) selectionChanged() {
	sc := &s.scripting
	if sc.mgr == nil {
		return
	}
	s.refreshScriptContext()
	if s.active == nil || s.active.view.profile.ID == "" {
		return
	}
	now := [2]string{s.active.view.profile.Name, s.active.view.target}
	prev := sc.lastBuf
	sc.lastBuf = now
	if prev != now && prev[0] != "" {
		s.emitScript("buffer", map[string]any{"network": now[0], "buffer": now[1]})
	}
}

// emitScript queues a notification event for scripts. Safe with none loaded.
func (s *workspace) emitScript(event string, fields map[string]any) {
	if s != nil && s.scripting.mgr != nil {
		s.scripting.mgr.Emit(event, fields)
	}
}

// scriptsChanged is for the view to call when something scripts can see moved.
func (v *view) scriptsChanged() {
	if v.workspace != nil {
		v.workspace.refreshScriptContext()
	}
}

func (v *view) emitScript(event string) {
	if v.workspace != nil && v.profile.ID != "" {
		v.workspace.emitScript(event, map[string]any{"network": v.profile.Name})
	}
}

// emitMembership tells scripts about someone joining, leaving or quitting.
func (v *view) emitMembership(e irc.Event) {
	if v.workspace == nil || v.workspace.scripting.mgr == nil || e.Status != "" || e.Err != nil || e.History != nil {
		return
	}
	if event, fields, ok := scripthost.MembershipFields(v.profile.Name, e.Message); ok {
		v.workspace.emitScript(event, fields)
	}
}

// filterIRC offers a live chat line to the message handlers. It runs on the
// connection's reader goroutine, never on the UI goroutine, so a slow script
// cannot freeze the window. It reports whether the line must be dropped.
func (s *workspace) filterIRC(netID string, m irc.Message) (irc.Message, bool) {
	if s == nil || s.scripting.mgr == nil {
		return m, false
	}
	return scripthost.FilterIRC(s.scripting.mgr, s.scripting.ctx.Load().Net(netID), m)
}

// filterRelay is filterIRC for a WeeChat relay or Injected session. names maps
// relay buffer ids to the window and buffer name they were bound to.
func (s *workspace) filterRelay(names *sync.Map, r relay.Response) (relay.Response, bool) {
	if s == nil || s.scripting.mgr == nil || names == nil {
		return r, false
	}
	return scripthost.FilterRelay(s.scripting.mgr, func(id relay.ID) (*script.NetContext, string, bool) {
		raw, ok := names.Load(id)
		if !ok {
			return nil, "", false
		}
		b := raw.(scriptBuffer)
		nc := s.scripting.ctx.Load().Net(b.netID)
		return nc, b.name, nc != nil
	}, r)
}

// scriptInput offers a typed chat line to the input handlers. It reports whether
// it took the line. The handlers run on the input worker, so the line is sent
// later, from the UI goroutine, once they have answered. Slash commands are
// never offered.
func (v *view) scriptInput(text string) bool {
	s := v.workspace
	if s == nil || !scripthost.WantsInput(s.scripting.mgr, text) {
		return false
	}
	sc := &s.scripting
	origin, generation := v.target, v.generation
	ev := script.InputEvent{Network: v.profile.Name, Buffer: origin, Text: text}
	job := func() {
		verdict := sc.mgr.Input(ev)
		fyne.Do(func() { v.finishScriptInput(origin, generation, text, verdict) })
	}
	select {
	case sc.in <- job:
		// Clear the entry now, so pressing Enter again cannot send it twice.
		if v.input.Text == text {
			v.input.setTextAtEnd("")
		}
		delete(v.drafts, origin)
		return true
	default:
		dialog.ShowInformation("Scripts are busy", "Your message was not sent. Try again in a moment.", v.w)
		return true
	}
}

func (v *view) finishScriptInput(origin string, generation int, text string, verdict script.Verdict) {
	out, ok := scripthost.InputResult(verdict)
	if !ok {
		v.recordInput(origin, text)
		return
	}
	known := false
	for _, ch := range v.channels {
		known = known || ch == origin
	}
	if v.generation != generation || !known {
		if v.target == origin && v.input.Text == "" {
			v.input.setTextAtEnd(text)
		}
		dialog.ShowInformation("Message not sent", "The connection changed while scripts were working. Review it and try again.", v.w)
		return
	}
	if v.target != origin {
		v.selectBuffer(origin)
	}
	// Put the text back in the entry for the send. A successful send clears it;
	// a refusal (Server buffer, not in the channel, a declined long-message
	// prompt, not connected) leaves it there, as it would without scripts.
	if v.target == origin && v.input.Text == "" {
		v.input.setTextAtEnd(out)
	}
	v.sendNow(out)
}

// scriptCommandLine runs a command a script registered. Script commands cannot
// share a name with a built-in, so this never shadows one. The handler runs on
// the input worker, in order with pending input filters.
func (v *view) scriptCommandLine(text string) bool {
	s := v.workspace
	if s == nil || s.scripting.mgr == nil || !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") {
		return false
	}
	name, rest, _ := strings.Cut(text, " ")
	name = strings.ToLower(name)
	if core.WeeChatOwnsCommand(v.backendKind(), name) {
		return false
	}
	info, ok := s.scripting.mgr.Command(name)
	if !ok {
		return false
	}
	sc := &s.scripting
	ctx := script.CommandContext{Network: v.profile.Name, Buffer: v.target}
	args := strings.TrimSpace(rest)
	origin := v.target
	job := func() {
		if err := sc.mgr.RunOwnedCommand(info.Script, name, args, ctx); err != nil {
			fyne.Do(func() { s.scriptMessage(name+": "+err.Error(), true) })
		}
	}
	select {
	case sc.in <- job:
		v.finishInput(origin, text)
	default:
		dialog.ShowInformation("Scripts are busy", name+" was not run. Try again in a moment.", v.w)
	}
	return true
}

// scriptHelp is the "Scripts" section of /help.
func (s *workspace) scriptHelp() string {
	if s == nil {
		return ""
	}
	return scripthost.Help(s.scripting.mgr)
}

func (s *workspace) scriptCommandDetail(name string) (string, bool) {
	if s == nil {
		return "", false
	}
	return scripthost.CommandDetail(s.scripting.mgr, name)
}

// completionCommands is every command Tab can complete: the built-in ones and
// those loaded scripts registered.
func (v *view) completionCommands() []string {
	if v.workspace == nil || v.workspace.scripting.mgr == nil {
		return commandNames
	}
	extra := scripthost.CommandNames(v.workspace.scripting.mgr)
	if len(extra) == 0 {
		return commandNames
	}
	return append(append([]string(nil), commandNames...), extra...)
}

// scriptCommand handles /script. It reports whether text was a /script line.
func (s *workspace) scriptCommand(text string) bool {
	cmd, ok := scripthost.ParseCommand(text)
	if !ok {
		return false
	}
	sc := &s.scripting
	switch {
	case sc.mgr == nil:
		s.scriptMessage("Scripting is unavailable: no config folder", true)
		return true
	case s.scriptToolCommand(strings.Fields(text)):
		return true
	case cmd.Open:
		s.showScripts()
		if cmd.Verb == "available" {
			s.scripting.dialog.showTab("Browse")
		} else {
			s.scripting.dialog.showTab("Local")
			return true
		}
		if sc.busy {
			return true
		}

	case cmd.Bad:
		s.scriptMessage(scripthost.Usage, true)
		return true
	case sc.busy:
		s.scriptMessage("Scripts are busy; try again shortly", true)
		return true
	}
	verb, name := cmd.Verb, cmd.Name
	sc.rows = s.scriptRows()
	sc.busy = true
	if verb == "view" {
		s.showScripts()
	}
	select {
	case sc.in <- func() {
		if verb == "view" {
			code, err := scripthost.View(sc.mgr, name)
			fyne.Do(func() {
				sc.busy = false
				s.finishScriptView(code, err)
			})
			return
		}
		note, err := scripthost.Run(sc.mgr, verb, name)
		fyne.Do(func() {
			sc.busy = false
			s.finishScriptCommand(verb, name, text, note, err)
		})
	}:
		s.refreshScriptsDialog()
		s.scriptMessage("/script "+verb+": working", false)
	default:
		sc.busy = false
		s.scriptMessage("Scripts are busy; operation not queued", true)
	}
	return true
}

// finishScriptView puts the code a /script view fetched into the Scripts window.
func (s *workspace) finishScriptView(code scripthost.Code, err error) {
	defer s.refreshScriptsDialog()
	if err != nil {
		s.scriptMessage("/script view: "+err.Error(), true)
		return
	}
	s.showScripts()
	if d := s.scripting.dialog; d != nil {
		d.showCode(code)
	}
}

func (s *workspace) finishScriptCommand(verb, name, text, note string, err error) {
	s.refreshScriptContext()
	s.recordScript(name, verb, "", err)
	defer s.refreshScriptsDialog()
	var need *script.ApprovalError
	if errors.As(err, &need) {
		if name != "" {
			s.scriptApproval(need.Header, func() { s.scriptCommand(text) })
		} else {
			s.scriptMessage(fmt.Sprintf("/script %s: %v; run /script load %s to review it", verb, err, need.Header.Name), true)
		}
		return
	}
	if err != nil {
		s.scriptMessage(fmt.Sprintf("/script %s: %v", verb, err), true)
		return
	}
	if note != "" {
		s.scriptMessage(note, false)
	} else if name == "" {
		s.scriptMessage("/script "+verb+": done", false)
	} else {
		s.scriptMessage("/script "+verb+" "+name+": done", false)
	}
}

// scriptMessage tells the user how a /script operation went: in the Scripts
// window when it is open, otherwise as an error dialog or a status notice.
func (s *workspace) scriptMessage(text string, isErr bool) {
	text = scripthost.Clean(text)
	if d := s.scripting.dialog; d != nil {
		d.status.SetText(text)
		return
	}
	if isErr {
		dialog.ShowError(errors.New(text), s.w)
		return
	}
	s.flash(text)
}

// scriptApproval asks the user whether a script may have what its header asks
// for. Cancel is the focused button so Enter alone never grants anything.
// Nothing is saved unless Allow is chosen, and what is saved is exactly the
// header shown here.
func (s *workspace) scriptApproval(h script.Header, retry func()) (cancel, allow *widget.Button) {
	text := widget.NewLabel(scripthost.ApprovalText(h))
	text.Wrapping = fyne.TextWrapWord
	var popup dialog.Dialog
	cancel = widget.NewButton("Cancel", func() { popup.Hide(); s.scriptMessage("Script not approved", false) })
	allow = widget.NewButton("Allow", func() {
		popup.Hide()
		if err := s.scripting.mgr.Approve(h); err != nil {
			s.scriptMessage("Approval failed: "+err.Error(), true)
			return
		}
		retry()
	})
	allow.Importance = widget.HighImportance
	popup = dialog.NewCustomWithoutButtons("Allow script?", container.NewBorder(nil, container.NewHBox(cancel, allow), nil, nil, text), s.w)
	popup.Resize(fyne.NewSize(480, 300))
	popup.Show()
	s.w.Canvas().Focus(cancel)
	return cancel, allow
}

// scriptReport may be called from any goroutine, so it hops to the UI first.
func (s *workspace) scriptReport(name, msg string) {
	label := "[script]"
	if name != "" {
		label = "[script " + name + "]"
	}
	line := label + " " + strings.TrimSpace(scripthost.Clean(msg))
	fyne.Do(func() {
		v := s.scriptView()
		if v == nil {
			return
		}
		v.addLine("Server", chatLine{Text: line, At: time.Now()}, false)
		v.flashStatus(line)
	})
}

// scriptView is the window scripts talk to: the one on screen, or the first.
func (s *workspace) scriptView() *view {
	if s.active != nil {
		return s.active.view
	}
	if len(s.networks) > 0 {
		return s.networks[0].view
	}
	return nil
}

// flash shows text in the status line for a few seconds.
func (s *workspace) flash(text string) {
	if v := s.scriptView(); v != nil {
		v.flashStatus(text)
	}
}

func (v *view) flashStatus(text string) {
	if v.status == nil {
		return
	}
	n := v.scriptNotice
	if n == nil {
		n = &statusNotice{}
		v.scriptNotice = n
	}
	if n.shown == "" {
		n.base = v.status.Text
	}
	n.seq++
	seq := n.seq
	n.shown = text
	v.status.SetText(text)
	time.AfterFunc(5*time.Second, func() {
		fyne.Do(func() {
			if n.seq != seq {
				return
			}
			if v.status.Text == n.shown {
				v.status.SetText(n.base)
			}
			n.shown = ""
		})
	})
}

// scriptHost is the frontend side of the scripting API. Nothing here may wait
// on the UI goroutine: scripts call it while holding their own lock.
type scriptHost struct{ s *workspace }

func (h scriptHost) Context() *script.Context { return h.s.scripting.ctx.Load() }

func (h scriptHost) Notify(text string) {
	fyne.Do(func() { h.s.flash(scripthost.Clean(text)) })
}

// Print shows a line to the user only, in the buffer on screen. It is added
// without an author, so a script cannot make it look like someone said it.
func (h scriptHost) Print(text string) {
	s := h.s
	fyne.Do(func() {
		v := s.scriptView()
		if v == nil {
			return
		}
		v.addLine(v.target, chatLine{Text: scripthost.Clean(text), At: time.Now()}, false)
	})
}

// Switch shows an existing buffer. The engine has already checked that it
// exists. This re-checks on the UI goroutine in case it closed since.
func (h scriptHost) Switch(network, name string) {
	s := h.s
	fyne.Do(func() {
		if v, target, ok := s.scriptTarget(network, name); ok {
			v.jumpBuffer(target)
		}
	})
}

// Ignore edits the ignore list, which every network shares.
func (h scriptHost) Ignore(mask string, remove bool) {
	s := h.s
	fyne.Do(func() {
		for _, n := range s.networks {
			if !n.view.editIgnoreRules(mask, remove) {
				s.flash("Ignore list is full: up to 100 rules")
				break
			}
		}
		s.refreshScriptContext()
	})
}

// SetFlag changes a per-buffer setting.
func (h scriptHost) SetFlag(network, name, flag string, on bool) {
	s := h.s
	fyne.Do(func() {
		if v, target, ok := s.scriptTarget(network, name); ok && target != "Server" {
			v.setBufferFlag(target, flag, on)
			s.refreshScriptContext()
		}
	})
}

func (h scriptHost) Send(network, name, text string, action bool) {
	s := h.s
	sc := &s.scripting
	job := func() {
		var (
			v      *view
			target string
			parts  []string
			write  func() error
			fail   string
		)
		done := make(chan struct{})
		fyne.Do(func() {
			defer close(done)
			v, target, parts, write, fail = s.prepareScriptSend(network, name, text, action)
		})
		select {
		case <-done:
		case <-sc.done.Done():
			return
		}
		if fail != "" {
			s.scriptReport("", fail)
			return
		}
		if err := write(); err != nil {
			fyne.Do(func() {
				for _, part := range parts {
					v.markPendingFailed(target, part, action)
				}
				s.scriptReport("", err.Error())
			})
		}
	}
	select {
	case sc.out <- job:
	default:
		s.scriptReport("", "too many queued sends, dropped one")
	}
}

// scriptTarget finds an existing buffer by network name and buffer name.
func (s *workspace) scriptTarget(network, name string) (*view, string, bool) {
	for _, n := range s.networks {
		v := n.view
		if v.profile.ID == "" || !strings.EqualFold(v.profile.Name, network) {
			continue
		}
		for _, ch := range v.channels {
			if v.roster.Same(ch, name) {
				return v, ch, true
			}
		}
	}
	return nil, "", false
}

// prepareScriptSend runs on the UI goroutine. It checks the destination, shows
// the line as pending, and returns the part that writes to the server, which
// must run off the UI goroutine. fail is non-empty when nothing can be sent.
func (s *workspace) prepareScriptSend(network, name, text string, action bool) (v *view, target string, sent []string, write func() error, fail string) {
	v, target, found := s.scriptTarget(network, name)
	switch {
	case !found:
		return nil, "", nil, nil, "no such buffer: " + network + " " + name
	case target == "Server":
		return nil, "", nil, nil, "cannot send to the Server buffer"
	case v.client == nil || !v.ready:
		return nil, "", nil, nil, v.profile.Name + " is not connected"
	case isChannel(target) && !v.roster.Has(target):
		return nil, "", nil, nil, "not in " + target
	}
	parts := []string{text}
	if splitter, ok := v.client.(interface {
		ChatParts(string, string, bool) ([]string, error)
	}); ok {
		var err error
		if parts, err = splitter.ChatParts(target, text, action); err != nil {
			return nil, "", nil, nil, err.Error()
		}
	}
	if len(parts) > irc.ConfirmChatParts {
		return nil, "", nil, nil, fmt.Sprintf("message to %s needs %d parts; scripts may not send that much at once", target, len(parts))
	}
	client := v.client
	v.addPendingChat(target, parts, action)
	return v, target, parts, func() error {
		for _, part := range parts {
			if _, err := client.SendChat(target, part, action); err != nil {
				return err
			}
		}
		return nil
	}, ""
}

// ---- Scripts window ----

// scriptRows is what the window shows. While an operation runs on the input
// worker the manager may be busy running a script's top level, so the rows from
// before it started stay on screen.
func (s *workspace) scriptRows() []scripthost.Row {
	sc := &s.scripting
	if sc.busy {
		return sc.rows
	}
	sc.rows = scripthost.Rows(sc.mgr)
	return sc.rows
}

type scriptsDialog struct {
	studioPane
	s      *workspace
	body   fyne.CanvasObject // the pane, stacked into the chat area while open
	host   *view             // the network whose chat area holds it
	list   *widget.List
	status *widget.Label
	toggle *widget.Button
	reload *widget.Button
	auto   *widget.Button
	revoke *widget.Button
	update *widget.Button
	view   *widget.Button
	hint   *widget.Label
	rows   []scripthost.Row
	quiet  bool // OnSelected should ignore selections the window makes itself

	// The code viewer takes the place of the list while a script is being read.
	code      *fyne.Container
	codeTitle *widget.Label
	codeBody  *widget.Label
	codeScrl  *container.Scroll
	codeRaw   string
	buttonBar *fyne.Container
}

// showScripts opens the Scripts buffer, or brings the open one up to date.
func (s *workspace) showScripts() {
	sc := &s.scripting
	if sc.mgr == nil {
		s.scriptMessage("Scripting is unavailable: no config folder", true)
		return
	}
	if sc.dialog != nil && s.pane == "scripts" {
		sc.dialog.refresh()
		return
	}
	d := &scriptsDialog{s: s}
	d.status = widget.NewLabel("")
	d.status.Wrapping = fyne.TextWrapWord
	d.list = widget.NewList(func() int { return len(d.rows) }, func() fyne.CanvasObject {
		name := widget.NewLabel("")
		name.TextStyle = fyne.TextStyle{Bold: true}
		detail := widget.NewLabel("")
		detail.Truncation = fyne.TextTruncateEllipsis
		name.Truncation = fyne.TextTruncateEllipsis
		return container.NewVBox(name, detail)
	}, func(i widget.ListItemID, o fyne.CanvasObject) {
		if i >= len(d.rows) {
			return
		}
		r := d.rows[i]
		texts := o.(*fyne.Container)
		title := scripthost.Clean(r.Name)
		if r.Version != "" {
			title += "  " + scripthost.Clean(r.Version)
		}

		texts.Objects[1].(*widget.Label).SetText(scriptDetail(r))
		state := r.Source + " · " + scripthost.State(r)
		if r.Enabled {
			state += " · autoload"
		}
		if r.Latest != "" {
			state += " · update " + scripthost.Clean(r.Latest)
		}
		texts.Objects[0].(*widget.Label).SetText(title + "    " + state)
	})
	d.list.OnSelected = func(i widget.ListItemID) {
		if d.quiet || i >= len(d.rows) {
			return
		}
		sc.cursor = d.rows[i].Name
		d.buttons()
	}
	run := func(verb string) func() {
		return func() {
			if r, ok := d.current(); ok {
				s.scriptCommand("/script " + verb + " " + r.Name)
			}
		}
	}
	d.toggle = widget.NewButton("Load", func() {
		if r, ok := d.current(); ok && r.Remote {
			s.reviewInstall(r.Name, false)
		} else if ok && r.Loaded {
			run("unload")()
		} else {
			run("load")()
		}
	})
	d.reload = widget.NewButton("Reload", run("reload"))
	d.auto = widget.NewButton("Autoload", func() {
		if r, ok := d.current(); ok && r.Enabled {
			run("unautoload")()
		} else {
			run("autoload")()
		}
	})
	d.revoke = widget.NewButton("Revoke approval", run("revoke"))
	d.update = widget.NewButton("Update", func() {
		if r, ok := d.current(); ok {
			s.reviewInstall(r.Name, true)
		}
	})
	d.view = widget.NewButton("View code", run("view"))
	upgrade := widget.NewButton("Update all", func() { s.scriptCommand("/script upgrade") })
	refresh := widget.NewButton("Refresh", func() {
		if d.tab == "Browse" {
			s.scriptCommand("/script available")
		}
		d.refresh()
	})
	d.edit = widget.NewButton("Edit", func() {
		if r, ok := d.current(); ok {
			s.editScript(r.Name)
		}
	})
	d.buttonBar = container.NewHBox(d.toggle, d.edit, d.view, d.update, d.reload, d.auto, d.revoke, upgrade, refresh)
	d.hint = widget.NewLabel("")
	d.hint.Wrapping = fyne.TextWrapWord
	d.codeTitle = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	d.codeTitle.Truncation = fyne.TextTruncateEllipsis
	d.codeBody = widget.NewLabel("")
	d.codeBody.TextStyle = fyne.TextStyle{Monospace: true}
	d.codeScrl = container.NewScroll(d.codeBody)
	back := widget.NewButton("Back to list", d.hideCode)
	copyCode := widget.NewButton("Copy", func() {
		if s.w != nil {
			s.w.Clipboard().SetContent(d.codeRaw)
		}
	})
	d.code = container.NewBorder(container.NewBorder(nil, nil, container.NewHBox(back, copyCode), nil, d.codeTitle), nil, nil, nil, d.codeScrl)
	d.code.Hide()
	d.buildStudio()
	sc.dialog = d
	d.refresh()
	s.openPane("scripts")
}

func scriptDetail(r scripthost.Row) string {
	var parts []string
	if r.Description != "" {
		parts = append(parts, scripthost.Clean(r.Description))
	}
	if len(r.Permissions) > 0 {
		parts = append(parts, "needs: "+scripthost.Clean(strings.Join(r.Permissions, ", ")))
	}
	if r.Err != "" {
		parts = append(parts, "! "+scripthost.Clean(r.Err))
	}
	return strings.Join(parts, " · ")
}

func (s *workspace) refreshScriptsDialog() {
	s.refreshScriptStatus()
	if d := s.scripting.dialog; d != nil {
		d.refresh()
	}
}

func (d *scriptsDialog) current() (scripthost.Row, bool) {
	for _, r := range d.rows {
		if r.Name == d.s.scripting.cursor {
			return r, true
		}
	}
	return scripthost.Row{}, false
}

func (d *scriptsDialog) refresh() {
	sc := &d.s.scripting
	d.rows = nil
	for _, r := range d.s.scriptRows() {
		if d.tab == "Browse" && (r.Remote || r.Latest != "") || d.tab != "Browse" && !r.Remote {
			d.rows = append(d.rows, r)
		}
	}
	hint := "Select an installed script to manage it."
	if len(d.rows) == 0 {
		hint = sc.mgr.Root
	}
	if d.tab == "Browse" {
		hint = "Review source and dependencies before installing."
	}
	if e := sc.mgr.OnlineError(); d.tab == "Browse" && e != "" {
		hint += " Online list unavailable: " + scripthost.Clean(e)
	}
	d.hint.SetText(hint)
	if len(d.rows) == 0 && d.tab == "Local" {
		d.status.SetText("No scripts yet. Put a .lua file in the folder above, then press Refresh.")
	} else if strings.HasPrefix(d.status.Text, "No scripts yet") {
		d.status.SetText("")
	}
	d.list.Refresh()
	d.quiet = true
	d.list.UnselectAll()
	for i, r := range d.rows {
		if r.Name == sc.cursor {
			d.list.Select(i)
		}
	}
	d.quiet = false
	d.buttons()
}

func (d *scriptsDialog) buttons() {
	r, ok := d.current()
	for _, b := range []*widget.Button{d.toggle, d.reload, d.auto, d.revoke, d.update, d.view, d.edit} {
		if !ok || d.s.scripting.busy {
			b.Disable()
		} else {
			b.Enable()
		}
	}
	if !ok {
		return
	}
	if r.Remote {
		for _, b := range []*widget.Button{d.reload, d.auto, d.revoke, d.edit} {
			b.Disable()
		}
	}
	if r.Latest == "" && !d.s.scripting.busy {
		d.update.Disable()
	}
	if r.Remote {
		d.toggle.SetText("Install")
	} else if r.Loaded {
		d.toggle.SetText("Unload")
	} else {
		d.toggle.SetText("Load")
	}
	if r.Enabled {
		d.auto.SetText("Stop autoloading")
	} else {
		d.auto.SetText("Autoload")
	}
}

// showCode swaps the script list for the code of one script.
func (d *scriptsDialog) showCode(c scripthost.Code) {
	if d.tab != "Local" && d.tab != "Browse" {
		d.showTab("Local")
	}
	title := scripthost.Clean(c.Name)
	if c.Version != "" {
		title += "  " + scripthost.Clean(c.Version)
	}
	title += "  ·  " + scripthost.Clean(c.Where)
	if c.Note != "" {
		title += "  ·  " + scripthost.Clean(c.Note)
	}
	width := len(fmt.Sprint(len(c.Lines)))
	var b strings.Builder
	for i, l := range c.Lines {
		fmt.Fprintf(&b, "%*d  %s\n", width, i+1, l)
	}
	d.codeTitle.SetText(title)
	d.codeBody.SetText(strings.TrimSuffix(b.String(), "\n"))
	d.codeRaw = c.Raw
	d.list.Hide()
	d.buttonBar.Hide()
	d.code.Show()
	d.codeScrl.ScrollToTop()
	d.codeScrl.Refresh()
}

// hideCode goes back from the code to the list.
func (d *scriptsDialog) hideCode() {
	d.code.Hide()
	d.codeBody.SetText("")
	d.codeRaw = ""
	d.list.Show()
	d.buttonBar.Show()
}
