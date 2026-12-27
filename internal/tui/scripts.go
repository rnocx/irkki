package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
)

// scriptsDir is <config dir>/irkki/scripts, next to config.toml.
func scriptsDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "irkki", "scripts"), nil
}

// startScripts creates the script manager and loads every enabled script. It
// runs before any network connects.
func (a *app) startScripts() {
	dir, err := scriptsDir()
	if err != nil {
		return
	}
	a.startScriptsIn(dir)
}

func (a *app) startScriptsIn(dir string) {
	a.scripts = script.NewManager(dir, a.scriptReport)
	a.scripts.Host = scriptHost{a}
	a.scripts.Trace = a.traceScript
	a.scriptIn = make(chan func(), 64)
	a.scriptOut = make(chan func(), 256)
	a.scriptUI = make(chan func(), 256)
	go a.scriptWorker(a.scriptIn)
	go a.scriptWorker(a.scriptOut)
	go a.scriptUIWorker()
	a.refreshScriptContext()
	a.scriptBusy = true
	a.scriptIn <- func() {
		a.scripts.LoadEnabled()
		a.scriptResult(func() { a.scriptBusy = false; a.refreshScriptContext(); a.refreshStudio(); a.render() })
	}
}

// scriptPost hands fn to the UI without waiting for it. a.post blocks until the
// UI loop has run fn, and a script holds its own lock while it reports or
// prints, so calling a.post from a script (or before the UI loop starts) can
// freeze Irkki. This queue is drained by a goroutine that holds no script lock;
// when it is full the line is dropped.
func (a *app) scriptPost(fn func()) {
	select {
	case a.scriptUI <- fn:
	default:
	}
}

// Control results cannot be dropped: they release the busy state. Manager
// locks have been released before this waits for space in the UI queue.
func (a *app) scriptResult(fn func()) {
	select {
	case a.scriptUI <- fn:
	case <-a.ctx.Done():
	}
}

// scriptWorker runs queued script work one item at a time, in order.
func (a *app) scriptWorker(q chan func()) {
	for {
		select {
		case <-a.ctx.Done():
			return
		case fn := <-q:
			fn()
		}
	}
}

func (a *app) scriptUIWorker() {
	for {
		select {
		case <-a.ctx.Done():
			return
		case fn := <-a.scriptUI:
			// Coalesce bursts of callback traces and window output into one frame.
			a.post(func() {
				fn()
				for range len(a.scriptUI) {
					(<-a.scriptUI)()
				}
			})
		}
	}
}

// scriptMemberInterval is how often render copies channel member lists into the
// snapshot. Copying and sorting them on every frame makes large channels slow.
// The desktop client refreshes about once a second too.
const scriptMemberInterval = time.Second

// refreshScriptContext publishes a read-only snapshot for script goroutines.
// It runs on the UI goroutine; scripts never read UI state directly.
func (a *app) refreshScriptContext() {
	if a.scripts == nil {
		return
	}
	a.scriptMembersAt = time.Now()
	a.publishScriptContext(nil)
}

// refreshScriptContextOnRender is the refresh render does. It does nothing while
// no script is loaded, so loading one has to call refreshScriptContext first.
// Member lists younger than scriptMemberInterval are reused, and a deferred
// refresh picks up the changes even if nothing renders again.
func (a *app) refreshScriptContextOnRender() {
	if a.scripts == nil || len(a.scripts.Scripts()) == 0 {
		return
	}
	wait := scriptMemberInterval - time.Since(a.scriptMembersAt)
	if wait <= 0 {
		a.refreshScriptContext()
		return
	}
	a.publishScriptContext(a.scriptCtx.Load())
	if a.scriptMembersDue {
		return
	}
	a.scriptMembersDue = true
	time.AfterFunc(wait, func() {
		a.scriptResult(func() {
			a.scriptMembersDue = false
			a.refreshScriptContext()
		})
	})
}

// publishScriptContext builds and stores the snapshot. Member lists are taken
// from previous where it has the buffer, and copied from the roster otherwise.
func (a *app) publishScriptContext(previous *script.Context) {
	c := &script.Context{Ignores: append([]string(nil), a.visual.IgnoreRules...)}
	if a.selected.n != nil && !isVirtual(a.selected) {
		c.Selected = script.BufferRef{Network: a.selected.n.profile.Name, Name: a.selected.name}
	}
	for _, n := range a.networks {
		nc := script.NetContext{ID: n.profile.ID, Name: n.profile.Name, Nick: n.state.Nick,
			Words: append([]string(nil), n.state.HighlightWords...),
			Away:  n.away, Connected: n.status == "connected"}
		if n.irc != nil {
			nc.OTR = n.irc
		} else if s, ok := n.relay.(relay.OTRBuffers); ok {
			ids := make(map[string]relay.ID, len(n.remote))
			for name, id := range n.remote {
				ids[name] = id
			}
			nc.OTR = relay.OTRByName{Session: s, Find: func(name string) (relay.ID, error) {
				return relay.PickBuffer(name, ids)
			}}
		}
		old := previous.Net(n.profile.ID)
		for _, b := range n.state.Buffers {
			info := a.scriptBufferInfo(n, b, old)
			if nc.Info == nil {
				nc.Info = map[string]script.BufferInfo{}
			}
			nc.Info[b.Name] = info
			nc.Buffers = append(nc.Buffers, b.Name)
			// Relay buffers carry raw names like irc.libera.alice. Scripts that
			// take a nickname, OTR among them, are given the short one too.
			if label := n.bufferLabel(b.Name); label != b.Name && label != "Server" {
				nc.Buffers = append(nc.Buffers, label)
				nc.Info[label] = info
			}
			for _, flag := range []string{core.FlagMute, core.FlagHideEvents} {
				if n.profile.BufferFlag(n.state.Roster, b.Name, flag) {
					if nc.Flags == nil {
						nc.Flags = map[string]map[string]bool{}
					}
					if nc.Flags[b.Name] == nil {
						nc.Flags[b.Name] = map[string]bool{}
					}
					nc.Flags[b.Name][flag] = true
				}
			}
		}
		c.Networks = append(c.Networks, nc)
	}
	a.scriptCtx.Store(c)
}

// maxScriptMembers bounds how many nicknames one buffer adds to a snapshot.
const maxScriptMembers = 2000

// scriptBufferInfo copies what scripts may read about one buffer.
func (a *app) scriptBufferInfo(n *network, b *core.Buffer, old *script.NetContext) script.BufferInfo {
	info := script.BufferInfo{Topic: b.Topic, Unread: b.Unread, Highlights: b.Highlights}
	if n.irc == nil || b.Name == "Server" {
		return info
	}
	if old != nil {
		if cached, ok := old.Info[b.Name]; ok {
			info.Members = cached.Members
			return info
		}
	}
	for _, m := range n.state.Roster.Members(b.Name) {
		if len(info.Members) == maxScriptMembers {
			break
		}
		info.Members = append(info.Members, script.Member{Nick: m.Nick, Prefix: m.Prefix, Away: m.Away})
	}
	return info
}

// emit queues a notification event for scripts. Safe with no scripts loaded.
func (a *app) emit(event string, fields map[string]any) {
	if a.scripts != nil {
		a.scripts.Emit(event, fields)
	}
}

func (a *app) emitMembership(n *network, m irc.Message) {
	if a.scripts == nil {
		return
	}
	if event, fields, ok := scripthost.MembershipFields(n.profile.Name, m); ok {
		a.emit(event, fields)
	}
}

const replayWindow = scripthost.ReplayWindow

// filterIRC offers a live chat line to the message handlers. It runs on the
// reader goroutine and reports whether the line must be dropped.
func (a *app) filterIRC(netID string, m irc.Message) (irc.Message, bool) {
	if a.scripts == nil {
		return m, false
	}
	return scripthost.FilterIRC(a.scripts, a.scriptCtx.Load().Net(netID), m)
}

// filterRelay offers a live chat line from a WeeChat relay or Injected session to
// the message handlers. It runs on the reader goroutine, so buffer names come
// from ids, a copy of the network's buffer table that is safe to read there.
func (a *app) filterRelay(netID string, ids *sync.Map, r relay.Response) (relay.Response, bool) {
	if a.scripts == nil || ids == nil {
		return r, false
	}
	return scripthost.FilterRelay(a.scripts, func(id relay.ID) (*script.NetContext, string, bool) {
		nc := a.scriptCtx.Load().Net(netID)
		name, ok := ids.Load(id)
		if !ok || nc == nil {
			return nil, "", false
		}
		return nc, name.(string), true
	}, r)
}

// scriptInput offers a typed chat line to the input handlers. It reports
// whether it took the line; the line is dispatched later, from the UI goroutine,
// once the handlers have answered. Slash commands are never offered.
func (a *app) scriptInput(text string) bool {
	if a.selected.n == nil || isVirtual(a.selected) || !scripthost.WantsInput(a.scripts, text) {
		return false
	}
	if _, ok := pastedImagePath(text); ok {
		return false
	}
	sel := a.selected
	generation := sel.n.generation
	ev := script.InputEvent{Network: sel.n.profile.Name, Buffer: sel.name, Text: text}
	job := func() {
		v := a.scripts.Input(ev)
		a.post(func() {
			out, ok := inputResult(v)
			if !ok {
				return
			}
			if sel.n.generation != generation || !a.selectionExists(sel) {
				if a.selected == sel && a.input.GetText() == "" {
					a.input.SetText(text)
				} else if draft := a.view(sel); draft.Draft == "" {
					draft.Draft = text
				}
				a.message("Message not sent: the connection or buffer changed while scripts were working")
				return
			}
			if a.selected != sel {
				if !a.selectionExists(sel) {
					return
				}
				a.selectBuffer(sel)
			}
			a.dispatch(out)
		})
	}
	select {
	case a.scriptIn <- job:
	default:
		a.message("Scripts are busy; message not sent")
		a.input.SetText(text)
	}
	return true
}

func inputResult(v script.Verdict) (string, bool) { return scripthost.InputResult(v) }

// scriptHost is the frontend side of the scripting API. Nothing here may wait
// on the UI goroutine: scripts call it while holding their own lock.
type scriptHost struct{ a *app }

func (h scriptHost) Context() *script.Context { return h.a.scriptCtx.Load() }

func (h scriptHost) Notify(text string) {
	h.a.scriptPost(func() { h.a.message(clean(text)) })
}

// Switch shows an existing buffer.
func (h scriptHost) Switch(network, name string) {
	a := h.a
	a.scriptPost(func() {
		if sel, ok := a.scriptTarget(network, name); ok {
			a.selectBuffer(sel)
		}
	})
}

// SetFlag changes a per-buffer setting.
func (h scriptHost) SetFlag(network, name, flag string, on bool) {
	a := h.a
	a.scriptPost(func() {
		if sel, ok := a.scriptTarget(network, name); ok && sel.name != "Server" {
			a.setBufferFlag(sel.n, sel.name, flag, on)
			a.refreshScriptContext()
		}
	})
}

// Ignore edits the ignore list.
func (h scriptHost) Ignore(mask string, remove bool) {
	a := h.a
	a.scriptPost(func() {
		if msg := a.editIgnore(mask, remove); msg != "" {
			a.message(msg)
		}
		a.refreshScriptContext()
	})
}

// Join, Part, Query and Away run the same paths as the slash commands. They
// post to the UI goroutine and return at once.
func (h scriptHost) Join(network, channel, key string) {
	a := h.a
	a.scriptPost(func() {
		n := a.scriptNetwork(network)
		switch {
		case n == nil:
		case n.irc != nil:
			a.reopenClosedBuffer(n, channel)
			a.scriptIRC(n, func(c *irc.Client) error {
				if key == "" {
					return c.Join(channel)
				}
				a.post(func() { a.rememberJoinKeys(n, channel, key) })
				return c.JoinKey(channel, key)
			})
		case n.relay != nil:
			from := a.relayCommandBuffer(n)
			a.reopenRelayChannels(n, from, channel)
			a.scriptRelayInput(n, from, strings.TrimSpace("/join "+channel+" "+key))
		}
	})
}

func (h scriptHost) Part(network, channel, reason string) {
	a := h.a
	a.scriptPost(func() {
		n := a.scriptNetwork(network)
		switch {
		case n == nil:
		case n.irc != nil:
			a.scriptIRC(n, func(c *irc.Client) error { return c.Part(channel, reason) })
		case n.relay != nil:
			a.scriptRelayPart(n, channel, reason)
		}
	})
}

func (h scriptHost) Query(network, nick string) {
	a := h.a
	a.scriptPost(func() {
		n := a.scriptNetwork(network)
		switch {
		case n == nil:
		case n.irc != nil:
			a.reopenClosedBuffer(n, nick)
			n.state.Buffer(nick)
			a.selectBuffer(selection{n, nick})
		case n.relay != nil:
			buffer := a.relayCommandBuffer(n)
			if a.scriptRelayInput(n, buffer, "/query "+nick) {
				a.showRelayQuery(n, serverOf(n.metadata[buffer]), nick)
			}
		}
	})
}

func (h scriptHost) Away(network, reason string) {
	a := h.a
	a.scriptPost(func() {
		n := a.scriptNetwork(network)
		switch {
		case n == nil:
		case n.irc != nil:
			a.scriptIRC(n, func(c *irc.Client) error { return c.Away(reason) })
		case n.relay != nil:
			a.scriptRelayInput(n, a.relayCommandBuffer(n), strings.TrimSpace("/away "+reason))
		}
	})
}

// scriptNetwork finds a network by name on the UI goroutine.
func (a *app) scriptNetwork(name string) *network {
	for _, n := range a.networks {
		if strings.EqualFold(n.profile.Name, name) {
			return n
		}
	}
	return nil
}

// scriptIRC runs fn on a worker so a slow socket never stalls the UI, and
// reports its error as a script notice.
func (a *app) scriptIRC(n *network, fn func(*irc.Client) error) {
	c, gen := n.irc, n.generation
	go func() {
		if err := fn(c); err != nil {
			a.post(func() {
				if gen == n.generation {
					a.scriptReport("", err.Error())
				}
			})
		}
	}()
}

// relayCommandBuffer is the buffer a script's /join, /query or /away runs in.
// The buffer on screen decides which server, as it does for a typed command.
// When that buffer has no server, the relay's only server is used. It is "" when
// there is nothing to choose.
func (a *app) relayCommandBuffer(n *network) string {
	selected := ""
	if a.selected.n == n && !isVirtual(a.selected) {
		if _, ok := n.remote[a.selected.name]; ok {
			selected = a.selected.name
		}
	}
	if serverOf(n.metadata[selected]) != "" {
		return selected
	}
	servers := map[string]string{} // server to one of its buffers
	for name := range n.remote {
		meta := n.metadata[name]
		id := serverOf(meta)
		if id == "" {
			continue
		}
		have, ok := servers[id]
		if !ok || meta.Local["type"] == "server" || (n.metadata[have].Local["type"] != "server" && name < have) {
			servers[id] = name
		}
	}
	if len(servers) == 1 {
		for _, name := range servers {
			return name
		}
	}
	return selected
}

// scriptRelayPart runs /part in the channel's own buffer. Scripts name channels
// without their server, so when two servers have the channel the one on screen
// wins.
func (a *app) scriptRelayPart(n *network, channel, reason string) {
	var found []string
	for name := range n.remote {
		if n.state.Roster.Same(name, channel) || n.state.Roster.Same(n.bufferLabel(name), channel) {
			found = append(found, name)
		}
	}
	if len(found) > 1 && a.selected.n == n {
		server := serverOf(n.metadata[a.selected.name])
		for _, name := range found {
			if server != "" && serverOf(n.metadata[name]) == server {
				found = []string{name}
				break
			}
		}
	}
	switch {
	case len(found) == 0:
		a.scriptReport("", "no relay buffer for "+channel)
	case len(found) > 1:
		a.scriptReport("", "several servers have "+channel+"; select a buffer on the one to leave")
	default:
		// Injected only reads a channel argument that starts with # or &. The
		// buffer already says which channel it is.
		if core.IsInjectedBackend(n.profile.Backend) && !strings.ContainsAny(channel[:1], "#&") {
			channel = ""
		}
		a.scriptRelayInput(n, found[0], strings.TrimSpace(strings.TrimSpace("/part "+channel)+" "+reason))
	}
}

// queryWait is how long a script's /query waits for the relay to open the buffer.
const queryWait = 10 * time.Second

type awaitedQuery struct {
	server, nick string
	at           time.Time
}

// showRelayQuery switches to the conversation with nick, now if the relay
// already has the buffer and otherwise when it arrives.
func (a *app) showRelayQuery(n *network, server, nick string) {
	n.awaited = &awaitedQuery{server, nick, time.Now()}
	for name := range n.remote {
		a.showAwaitedQuery(n, name)
	}
}

func (a *app) showAwaitedQuery(n *network, name string) {
	q := n.awaited
	if q == nil || serverOf(n.metadata[name]) != q.server || !n.state.Roster.Same(n.bufferLabel(name), q.nick) {
		return
	}
	n.awaited = nil
	if time.Since(q.at) < queryWait {
		a.restoreQuery(n, n.remote[name])
		a.reopenClosedBuffer(n, name)
		a.selectBuffer(selection{n, name})
	}
}

// scriptRelayInput sends a command line to a buffer of a relay or Injected
// session. It reports whether the line was handed over.
func (a *app) scriptRelayInput(n *network, buffer, text string) bool {
	id, ok := n.remote[buffer]
	if !ok {
		a.scriptReport("", "no relay buffer to run "+strings.Fields(text)[0]+" in; select a buffer on the server")
		return false
	}
	if err := core.BackendCommandError(n.profile.Backend, text); err != nil {
		a.scriptReport("", err.Error())
		return false
	}
	c, gen := n.relay, n.generation
	go func() {
		if err := c.Input(id, text); err != nil {
			a.post(func() {
				if gen == n.generation {
					a.scriptReport("", err.Error())
				}
			})
		}
	}()
	return true
}

func (h scriptHost) Print(text string) {
	a := h.a
	a.scriptPost(func() {
		if a.selected.n == nil || isVirtual(a.selected) {
			a.message(text)
			return
		}
		a.selected.n.state.Buffer(a.selected.name).Add(core.Entry{Text: clean(text), At: time.Now()})
		a.render()
	})
}

func (h scriptHost) Send(network, name, text string, action bool) {
	a := h.a
	job := func() {
		var send func(string) error
		var err error
		done := make(chan struct{})
		a.post(func() {
			defer close(done)
			sel, found := a.scriptTarget(network, name)
			if !found {
				err = fmt.Errorf("no such buffer: %s %s", network, name)
				return
			}
			send, err = a.chatSender(sel, action)
		})
		select {
		case <-done:
		case <-a.ctx.Done():
			return
		}
		if err == nil {
			err = send(text)
		}
		if err != nil {
			a.scriptReport("", err.Error())
		}
	}
	select {
	case a.scriptOut <- job:
	default:
		a.scriptReport("", "too many queued sends, dropped one")
	}
}

// scriptTarget finds an existing buffer by network name and buffer name.
func (a *app) scriptTarget(network, name string) (selection, bool) {
	for _, n := range a.networks {
		if !strings.EqualFold(n.profile.Name, network) {
			continue
		}
		for _, b := range n.state.Buffers {
			if n.state.Roster.Same(b.Name, name) || (n.grouped() && n.state.Roster.Same(n.bufferLabel(b.Name), name)) {
				return selection{n, b.Name}, true
			}
		}
	}
	return selection{}, false
}

// scriptReport may be called from any goroutine, so it hops to the UI first.
func (a *app) scriptReport(name, msg string) {
	label := "[script]"
	if name != "" {
		label = "[script " + name + "]"
	}
	line := label + " " + strings.TrimSpace(msg)
	a.scriptPost(func() {
		if a.studio.open && a.studio.tab == "Local" {
			a.refreshStudio()
		}
		a.message(line)
		if a.selected.n != nil && a.selected.n.state != nil {
			a.selected.n.state.Buffer("Server").Append(line)
		} else if len(a.networks) > 0 {
			a.networks[0].state.Buffer("Server").Append(line)
		}
		a.render()
	})
}

// scriptCommand handles /script. It reports whether text was a /script line.
func (a *app) scriptCommand(text string) bool {
	if n := a.selected.n; n != nil && core.IsWeeChatBackend(n.profile.Backend) && strings.EqualFold(strings.TrimSpace(text), "/script weechat") {
		if a.classic() {
			a.showStudio("WeeChat")
		} else {
			a.loadWeeChatScripts()
		}
		return true
	}
	cmd, ok := scripthost.ParseCommand(text)
	if !ok {
		return false
	}
	if a.scripts == nil {
		a.message("Scripting is unavailable: no config folder")
		return true
	}
	if a.classic() && a.studioCommand(strings.Fields(text)) {
		return true
	}
	if cmd.Open {
		a.openScripts()
		if a.classic() && cmd.Verb == "available" {
			a.showStudio("Browse")
		}
		if cmd.Verb == "" {
			if a.classic() || a.scriptBusy || !a.scripts.OnlineStale() {
				return true
			}
			cmd.Verb = "available"
		}
	}
	if cmd.Bad {
		a.message(scripthost.Usage)
		return true
	}
	verb, name := cmd.Verb, cmd.Name
	if a.scriptBusy {
		a.message("Scripts are busy; try again shortly")
		return true
	}
	a.scriptRowsCache = a.scriptRows()
	a.scriptBusy = true
	a.refreshScriptContext() // a script reads it as soon as it loads
	if verb == "view" && !a.classic() {
		a.openScripts()
	}
	select {
	case a.scriptIn <- func() {
		if verb == "view" {
			code, err := scripthost.View(a.scripts, name)
			a.scriptResult(func() {
				a.scriptBusy = false
				a.finishScriptView(code, err)
			})
			return
		}
		note, err := scripthost.Run(a.scripts, verb, name)
		a.scriptResult(func() {
			a.scriptBusy = false
			a.finishScriptCommand(verb, name, text, note, err)
		})
	}:
		a.message("/script " + verb + ": working")
	default:
		a.scriptBusy = false
		a.message("Scripts are busy; operation not queued")
	}
	return true
}

func (a *app) finishScriptCommand(verb, name, text, note string, err error) bool {
	a.refreshScriptContext()
	a.recordScript(name, verb, err)
	a.refreshStudio()
	if isScripts(a.selected) {
		a.render()
	}
	var need *script.ApprovalError
	if errors.As(err, &need) {
		if name != "" {
			a.scriptApproval(need.Header, func() { a.scriptCommand(text) })
		} else {
			a.message(fmt.Sprintf("/script %s: %v; run /script load %s to review it", verb, err, need.Header.Name))
		}
		return true
	}
	if err != nil {
		a.message(fmt.Sprintf("/script %s: %v", verb, err))
		return true
	}
	if note != "" {
		a.message(scripthost.Clean(note))
	} else if name == "" {
		a.message("/script " + verb + ": done")
	} else {
		a.message("/script " + verb + " " + name + ": done")
	}
	return true
}

// scriptRunCommand runs a command a script registered. Script commands can't
// share a name with a built-in, so this never shadows one. The handler runs on
// the input worker, in order with pending input filters.
func (a *app) scriptRunCommand(text string) bool {
	if a.scripts == nil || !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") {
		return false
	}
	name, rest, _ := strings.Cut(text, " ")
	name = strings.ToLower(name)
	if a.selected.n != nil && core.WeeChatOwnsCommand(a.selected.n.profile.Backend, name) {
		return false
	}
	info, ok := a.scripts.Command(name)
	if !ok {
		return false
	}
	ctx := script.CommandContext{}
	if a.selected.n != nil && !isVirtual(a.selected) {
		ctx = script.CommandContext{Network: a.selected.n.profile.Name, Buffer: a.selected.name}
		// /otr needs a nickname, and a relay buffer's raw name is not one.
		if name == "/otr" && a.selected.n.grouped() {
			ctx.Buffer = a.selected.n.bufferLabel(a.selected.name)
		}
	}
	args := strings.TrimSpace(rest)
	job := func() {
		if err := a.scripts.RunOwnedCommand(info.Script, name, args, ctx); err != nil {
			a.post(func() { a.message(name + ": " + err.Error()) })
		}
	}
	select {
	case a.scriptIn <- job:
	default:
		a.message("Scripts are busy; " + name + " not run")
	}
	return true
}

// scriptHelp is the "Scripts" section of /help.
func (a *app) scriptHelp() string { return scripthost.Help(a.scripts) }

// scriptCommandDetail answers /help /name for a script command.
func (a *app) scriptCommandDetail(name string) (string, bool) {
	return scripthost.CommandDetail(a.scripts, name)
}

func (a *app) scriptCommandNames() []string { return scripthost.CommandNames(a.scripts) }

// scriptApprovalText is what the approval prompt shows.
func scriptApprovalText(h script.Header) string { return scripthost.ApprovalText(h) }

// scriptApproval asks the user whether a script may have what its header asks
// for. Cancel comes first so Enter alone never grants anything. Nothing is saved
// unless Allow is chosen, and what is saved is exactly the header shown here.
func (a *app) scriptApproval(h script.Header, retry func()) {
	text := scriptApprovalText(h)
	form := tview.NewForm().AddTextView("", text, 62, strings.Count(text, "\n")+2, false, true)
	form.AddButton("Cancel", func() { a.dismiss(); a.message("Script not approved") })
	form.AddButton("Allow", func() { a.dismiss(); a.grantScript(h, retry) })
	form.SetFocus(form.GetFormItemCount()) // the first button, Cancel
	a.modal("Allow script?", form)
}

// grantScript saves the approval for h and then repeats what the user asked for.
func (a *app) grantScript(h script.Header, retry func()) {
	if err := a.scripts.Approve(h); err != nil {
		a.message("Approval failed: " + err.Error())
		return
	}
	retry()
}
