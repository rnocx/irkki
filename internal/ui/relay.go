package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/backend"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

type relayBinding struct {
	view   *view
	target string
	buffer relay.Buffer
}
type relayState struct {
	scriptNames sync.Map // relay.ID -> scriptBuffer, for the reader goroutine
	session     relay.Session
	bindings    map[relay.ID]relayBinding
	groups      map[string]*view
	refresh     map[relay.ID]bool
	// parked holds buffers the relay listed that the user had closed. They stay
	// hidden until reopened, so a reconnect doesn't resurrect every old chat.
	parked map[relay.ID]relay.Buffer
}

func (v *view) dialRelay(ctx context.Context, gen, sessionID int, dial relay.Config) {
	go func() {
		client, err := backend.Connect(ctx, v.profile.Backend, dial)
		fyne.Do(func() {
			if gen != v.generation || sessionID != v.sessionID || ctx.Err() != nil {
				if client != nil {
					client.Close()
				}
				return
			}
			if err != nil {
				v.connectionLost(err)
				return
			}
			if named, ok := client.(interface{ AccountName() string }); ok && named.AccountName() != "" {
				v.profile.AccountName = named.AccountName()
				v.storeProfile(v.profile)
			}
			v.relayState = &relayState{session: client, bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
			adapter := v.newRelayCommands(true)
			v.client = adapter
			v.ready = true
			v.diagnostics.Connected(nil)
			v.connectionError = ""
			v.restoreConnectionBuffers()
			v.finishRecovery()
			v.retry.Reset()
			v.setConnectionStatus(v.profile.Name + " · synchronizing relay")
			v.updateComposer()
			v.emitScript("connect")
			events := make(chan relay.Event, 32)
			go client.Run(events)
			go v.pumpRelay(ctx, events, v.workspace, &v.relayState.scriptNames, gen)
		})
	}()
}

// pumpRelay hands each event from the relay to the window, until the session
// ends. It runs on its own goroutine, never the UI one.
func (v *view) pumpRelay(ctx context.Context, events <-chan relay.Event, scripts *workspace, names *sync.Map, gen int) {
	for event := range events {
		// Script filters run here, so a slow script can never stall the window.
		if event.Err == nil {
			var drop bool
			if event.Response, drop = scripts.filterRelay(names, event.Response); drop {
				continue
			}
		}
		fyne.DoAndWait(func() {
			if gen != v.generation || ctx.Err() != nil {
				return
			}
			if event.Err != nil {
				v.connectionLost(event.Err)
				return
			}
			v.relayResponse(event.Response)
		})
	}
	fyne.DoAndWait(func() {
		if gen == v.generation && ctx.Err() == nil {
			v.connectionLost(errors.New("Relay event stream closed"))
		}
	})
}
func (v *view) newRelayCommands(owns bool) *relayCommands {
	gen := v.generation
	return &relayCommands{session: v.relayState.session, buffers: map[string]relay.Buffer{}, owns: owns, deliver: func(response relay.Response) {
		fyne.Do(func() {
			if gen == v.generation {
				v.relayResponse(response)
			}
		})
	}}
}
func (v *view) relayGroup(b relay.Buffer) *view {
	server := b.Local["server"]
	if v.workspace != nil && server != "" && v.workspace.dismissed[v.profile.ID+"/relay/"+b.Local["plugin"]+":"+server] {
		return nil
	}
	if server == "" || v.workspace == nil {
		return v
	}
	key := b.Local["plugin"] + ":" + server
	if group := v.relayState.groups[key]; group != nil {
		return group
	}
	id := v.profile.ID + "/relay/" + key
	var child *view
	for _, network := range v.workspace.networks {
		if network.view.profile.ID == id {
			child = network.view
			break
		}
	}
	if child == nil {
		if len(v.relayState.groups) >= 32 {
			return v
		}
		child = makeView(v.app, v.w)
		child.profile = connectionProfile{ID: id, ParentID: v.profile.ID, Name: v.profile.Name + " / " + server, Backend: "weechat"}
		child.loadBufferState()
		active := v.workspace.active
		v.workspace.syncing = true
		v.workspace.attach(child)
		v.workspace.active = active
		v.workspace.syncing = false
		if active != nil {
			active.view.installShortcuts()
		}
	}
	child.bouncerParent = v
	child.relayOwner = v
	child.client = v.newRelayCommands(false)
	// Read markers are written through the connection's context. Without it the
	// per-server view silently drops every "I read this" and the backend keeps
	// counting from the old position.
	child.connectionContext = v.connectionContext
	child.ready = true
	child.diagnostics.Connected(nil)
	child.connectionError = ""
	child.restoreConnectionBuffers()
	child.finishRecovery()
	child.nick = b.Local["nick"]
	child.status.SetText(server)
	v.relayState.groups[key] = child
	return child
}
func relayTarget(b relay.Buffer) string {
	if b.Local["type"] == "server" || b.Name == "core.weechat" {
		return "Server"
	}
	if target := b.Local["channel"]; target != "" {
		return target
	}
	if b.ShortName != "" {
		return b.ShortName
	}
	return b.Name
}
func (v *view) relayBuffer(b relay.Buffer, older bool) {
	if b.ID <= 0 {
		return
	}
	group := v.relayGroup(b)
	if group == nil {
		return
	}
	target := relayTarget(b)
	if target == "" {
		target = b.Name
	}
	if target != "Server" && group.closedBuffers.Has(group.roster, target) {
		v.parkRelayBuffer(b)
		return
	}
	if old, ok := v.relayState.bindings[b.ID]; ok && old.view == group && old.target != target {
		group.renameRelayTarget(old.target, target)
	}
	if client, ok := group.client.(*relayCommands); ok {
		client.bind(target, b)
	}
	v.relayState.bindings[b.ID] = relayBinding{group, target, b}
	v.relayState.scriptNames.Store(b.ID, scriptBuffer{netID: group.profile.ID, name: target})
	if b.Local["nick"] != "" {
		group.nick = b.Local["nick"]
	}
	existed := false
	for _, ch := range group.channels {
		existed = existed || ch == target
	}
	group.ensureBuffer(target, false)
	if !existed && b.Hidden {
		group.hidden[target] = true
	}
	group.topics[target] = b.Title
	group.roster.Apply(irc.Message{Command: "005", Params: []string{"nick", "PREFIX=(qaohv)~&@%+"}}, group.nick)
	if isChannel(target) && (!group.roster.Has(target) || b.Root.Groups != nil || b.Root.Nicks != nil) {
		group.roster.ReplaceMembers(target, relayMembers(b.Root))
	}
	incoming := make([]irc.Message, 0, len(b.Lines))
	for _, line := range b.Lines {
		if !line.Displayed {
			continue
		}
		tags := map[string]string{"time": line.Date, "msgid": "relay:" + b.ID.String() + ":" + line.ID.String()}
		if line.Highlight {
			tags["irkki/relay-highlight"] = "1"
		}
		if kind := core.KindFromTags(line.Tags); kind != core.EventNone {
			tags["irkki/event"] = strconv.Itoa(int(kind))
		}
		if lock := relayLock(group, line); lock != otr.LockNone {
			tags[otr.LockTag] = string(lock)
		}
		author := relayAuthor(line)
		text := line.Message
		if author == "" {
			author = "--"
		}
		incoming = append(incoming, irc.Message{Command: "PRIVMSG", Prefix: author, Params: []string{target, text}, Tags: tags})
	}
	follow := !older && group.target == target && group.transcriptVisible() && group.atBottom() && group.search.Text == ""
	group.initTimeline()
	group.timeline.pending[group.roster.Fold(target)] = historyRequest{before: older}
	group.receiveHistory(&irc.HistoryBatch{Target: target, Kind: "relay", Messages: incoming})
	// WeeChat line IDs are scoped per buffer and already identify the read position.
	for i := range group.history[target] {
		line := &group.history[target][i]
		raw := strings.TrimPrefix(line.MessageID, "relay:"+b.ID.String()+":")
		id, _ := strconv.ParseInt(raw, 10, 64)
		line.Unread = b.LastRead >= 0 && id > int64(b.LastRead) && line.Author != "--" && !group.roster.Same(line.Author, group.nick)
	}
	group.recountUnread(target)
	if group.target == target {
		group.render()
	}
	// Snapshot merging suppresses scroll-triggered reads. Once the merge and
	// remote read-position reconciliation finish, acknowledge visible history.
	if follow {
		group.scroll.ScrollToBottom()
		group.markRead(target)
	}
	group.updateComposer()
	group.restoreConnectionBuffers()
	if group.workspace != nil {
		group.workspace.refreshTab(group)
	}
}
func relayMembers(root relay.Group) []irc.Member {
	var members []irc.Member
	var walk func(relay.Group)
	walk = func(g relay.Group) {
		for _, n := range g.Nicks {
			if n.Visible {
				members = append(members, irc.Member{Nick: plainIRC(n.Name), Prefix: plainIRC(n.Prefix)})
			}
		}
		for _, child := range g.Groups {
			walk(child)
		}
	}
	walk(root)
	return members
}

// relayIsAction reports whether a line is a /me. WeeChat's prefix for it is
// "*", often padded or coloured.
func relayIsAction(line relay.Line) bool {
	return strings.TrimSpace(plainIRC(line.Prefix)) == "*"
}

// relayLock reads the padlock from a line. Only Injected sends it: its client
// decrypts, so it knows. A WeeChat line can't claim it.
func relayLock(v *view, line relay.Line) otr.Lock {
	if !core.IsInjectedBackend(v.backendKind()) {
		return otr.LockNone
	}
	return otr.LockFromLineTags(line.Tags)
}

func relayAuthor(line relay.Line) string {
	for _, tag := range line.Tags {
		if strings.HasPrefix(tag, "nick_") {
			return strings.TrimPrefix(tag, "nick_")
		}
	}
	return strings.TrimSpace(plainIRC(line.Prefix))
}
func (v *view) relayResponse(response relay.Response) {
	if v.relayState == nil {
		return
	}
	if response.Code >= 400 {
		v.append("Server", fmt.Sprintf("Relay error %d (%s)", response.Code, response.Request))
		return
	}
	if response.Event == "typing_reset_buffer" {
		if binding, ok := v.relayState.bindings[response.BufferID]; ok && binding.view.typing != nil {
			binding.view.typing.ClearBuffer(binding.target)
			binding.view.refreshTyping()
		}
		return
	}
	switch response.Type {
	case "version":
		var body struct {
			Version string `json:"relay_api_version"`
		}
		json.Unmarshal(response.Body, &body)
		v.status.SetText(v.profile.Name + " · relay API " + body.Version)
	case "buffers":
		var buffers []relay.Buffer
		if json.Unmarshal(response.Body, &buffers) != nil {
			v.append("Server", "Invalid relay buffer snapshot")
			return
		}
		if len(buffers) > 512 {
			v.append("Server", fmt.Sprintf("Relay has %d buffers, showing the first 512", len(buffers)))
			buffers = buffers[:512]
		}
		for _, b := range buffers {
			v.relayBuffer(b, false)
		}
		v.pruneRelayBuffers()
	case "buffer":
		var b relay.Buffer
		if json.Unmarshal(response.Body, &b) == nil {
			if response.Event == "buffer_cleared" {
				if old, ok := v.relayState.bindings[b.ID]; ok {
					old.view.history[old.target] = nil
				}
			}
			v.relayBuffer(b, strings.HasPrefix(response.RequestID, "older:"))
		}
	case "typing":
		var t relay.Typing
		if binding, ok := v.relayState.bindings[response.BufferID]; ok && json.Unmarshal(response.Body, &t) == nil && t.Nick != "" && !binding.view.roster.Same(t.Nick, binding.view.nick) && binding.view.showTyping() {
			binding.view.typingTracker().Set(binding.target, t.Nick, t.State, time.Now())
			binding.view.refreshTyping()
		}
	case "line":
		if binding, ok := v.relayState.bindings[response.BufferID]; ok {
			var line relay.Line
			if json.Unmarshal(response.Body, &line) != nil || !line.Displayed {
				return
			}
			group := binding.view
			at, e := time.Parse(time.RFC3339Nano, line.Date)
			if e != nil {
				at = time.Now()
			}
			author := relayAuthor(line)
			chat := chatLine{Author: author, Text: line.Message, At: at.Local(), ServerTime: true, MessageID: "relay:" + response.BufferID.String() + ":" + line.ID.String(), Highlight: line.Highlight, Kind: core.KindFromTags(line.Tags), Lock: relayLock(group, line)}
			if relayIsAction(line) {
				chat.Action = true
			}
			// Pending lines belong to the child view the message was typed in.
			if group.reconcileRelayPending(binding.target, line, chat) {
				return
			}
			if response.Event == "buffer_line_data_changed" {
				for i, old := range group.history[binding.target] {
					if old.MessageID == chat.MessageID {
						chat.ID = old.ID
						chat.Unread = old.Unread
						group.history[binding.target][i] = chat
						if group.target == binding.target {
							group.renderLines()
						}
						return
					}
				}
			}
			group.addLine(binding.target, chat, author != "" && chat.Kind == core.EventNone && !group.roster.Same(author, group.nick))
		}
	case "hotlist":
		var entries []struct {
			ID    relay.ID `json:"buffer_id"`
			Count []int    `json:"count"`
		}
		if json.Unmarshal(response.Body, &entries) == nil {
			locallyRead := map[relay.ID]bool{}
			for id, binding := range v.relayState.bindings {
				// Hotlists have no message boundary. A delayed snapshot cannot undo
				// an explicit local read when no new unread line has arrived.
				locallyRead[id] = binding.view.lastRead[binding.target] > 0 && binding.view.counts.Unread(binding.target) == 0
				binding.view.counts.Clear(binding.target)
			}
			for _, item := range entries {
				if binding, ok := v.relayState.bindings[item.ID]; ok && !locallyRead[item.ID] {
					total := 0
					for _, n := range item.Count {
						total += max(0, n)
					}
					highlights := 0
					if len(item.Count) > 3 {
						highlights = max(0, item.Count[3])
					}
					binding.view.counts.Set(binding.target, total, highlights)
				}
			}
			if v.workspace != nil {
				v.workspace.refreshTree()
			} else {
				v.sidebar.Refresh()
			}
		}
	case "nick", "nick_group":
		v.refreshRelayBuffer(response.BufferID)
	}
	if response.Event == "buffer_closed" {
		delete(v.relayState.parked, response.BufferID)
		if binding, ok := v.relayState.bindings[response.BufferID]; ok {
			binding.view.closeLocalBuffer(binding.target)
			if client, ok := binding.view.client.(*relayCommands); ok {
				client.mu.Lock()
				delete(client.buffers, binding.target)
				client.mu.Unlock()
			}
			delete(v.relayState.bindings, response.BufferID)
			v.relayState.scriptNames.Delete(response.BufferID)
		}
	}
	if response.Event == "quit" {
		v.connectionLost(fmt.Errorf("WeeChat exited"))
	}
}

func (v *view) reconcileRelayPending(target string, line relay.Line, authoritative chatLine) bool {
	self := v.nick != "" && v.roster.Same(authoritative.Author, v.nick)
	for _, tag := range line.Tags {
		self = self || tag == "self_msg"
	}
	if !self {
		return false
	}
	queue := v.pendingEchoes[target]
	action := relayIsAction(line)
	// The relay sends colour codes and padding, so compare what you would read.
	message := strings.TrimSpace(plainIRC(line.Message))
	for i, p := range queue {
		if p.action != action {
			continue
		}
		if !action && !irc.EchoMatches(p.text, message) {
			continue
		}
		if action && !strings.HasSuffix(message, " "+strings.TrimSpace(p.text)) && !irc.EchoMatches(p.text, message) {
			continue
		}
		v.pendingEchoes[target] = append(queue[:i], queue[i+1:]...)
		for j := range v.history[target] {
			if v.history[target][j].ID == p.lineID {
				authoritative.ID = p.lineID
				authoritative.Unread = v.history[target][j].Unread
				v.history[target][j] = authoritative
				if v.target == target {
					v.renderLines()
				}
				return true
			}
		}
		return false
	}
	return false
}
func (v *view) refreshRelayBuffer(id relay.ID) {
	if v.relayState.refresh[id] {
		return
	}
	v.relayState.refresh[id] = true
	gen := v.generation
	session := v.relayState.session
	ctx := v.connectionContext
	go func() {
		response, err := session.Fetch(id, 1)
		if ctx.Err() != nil {
			return
		}
		fyne.Do(func() {
			if gen != v.generation {
				return
			}
			delete(v.relayState.refresh, id)
			if err == nil {
				v.relayResponse(response)
			}
		})
	}()
}
func (v *view) renameRelayTarget(old, target string) {
	if old == target {
		return
	}
	v.history[target] = v.history[old]
	delete(v.history, old)
	v.drafts[target] = v.drafts[old]
	delete(v.drafts, old)
	v.inputHistory[target] = v.inputHistory[old]
	delete(v.inputHistory, old)
	v.counts.Rename(old, target)
	for i, ch := range v.channels {
		if ch == old {
			v.channels[i] = target
		}
	}
	for i := range v.mentions {
		if v.mentions[i].Buffer == old {
			v.mentions[i].Buffer = target
		}
	}
	if v.target == old {
		v.target = target
	}
	if c, ok := v.client.(*relayCommands); ok {
		c.mu.Lock()
		delete(c.buffers, old)
		c.mu.Unlock()
	}
}

func (v *view) promptRelayTOTP() {
	id := v.sessionID
	entry := widget.NewEntry()
	entry.SetPlaceHolder("6-digit authenticator code")
	form := dialog.NewForm("WeeChat authentication", "Connect", "Cancel", []*widget.FormItem{widget.NewFormItem("Fresh TOTP code", entry)}, func(ok bool) {
		if id != v.sessionID {
			return
		}
		if !ok {
			v.disconnect()
			return
		}
		code := strings.TrimSpace(entry.Text)
		if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
			v.append("Server", "Enter a six-digit TOTP code")
			v.promptRelayTOTP()
			return
		}
		v.profile.RelayTOTP = code
		v.dialSession(v.sessionContext, v.sessionID)
	}, v.w)
	v.status.SetText("Relay needs an authenticator code")
	form.Show()
}
func (v *view) requestRelayOlder(client *relayCommands, target string) {
	v.initTimeline()
	key := v.roster.Fold(target)
	if _, pending := v.timeline.pending[key]; pending || len(v.history[target]) >= historyLimit {
		return
	}
	v.timeline.pending[key] = historyRequest{before: true, started: time.Now()}
	v.updateHistoryButton()
	gen := v.generation
	count := min(historyLimit, len(v.history[target])+100)
	go func() {
		err := client.older(target, count)
		if err != nil {
			fyne.Do(func() {
				if gen == v.generation {
					delete(v.timeline.pending, key)
					v.append("Server", err.Error())
					v.updateHistoryButton()
				}
			})
		}
	}()
}

// pruneRelayBuffers drops buffers a window only knows from saved layout. After
// the relay lists its buffers, each window keeps just its own: core buffers on
// the connection, channels on their network. The rest used to sit under the
// wrong row and couldn't be closed.
func (v *view) pruneRelayBuffers() {
	views := []*view{v}
	for _, group := range v.relayState.groups {
		views = append(views, group)
	}
	for _, w := range views {
		owned := map[string]bool{"Server": true}
		for _, binding := range v.relayState.bindings {
			if binding.view == w {
				owned[binding.target] = true
			}
		}
		kept := w.channels[:0:0]
		for _, ch := range w.channels {
			if owned[ch] {
				kept = append(kept, ch)
			} else {
				delete(w.hidden, ch)
			}
		}
		if len(kept) != len(w.channels) {
			w.channels = kept
			if w.target != "" && !owned[w.target] {
				w.target = "Server"
			}
			w.saveBufferState()
			w.refreshBufferList()
		}
	}
	if v.workspace != nil {
		v.workspace.refreshTree()
	}
}

// parkRelayBuffer keeps a closed buffer on the side without showing it.
func (v *view) parkRelayBuffer(b relay.Buffer) {
	if v.relayState.parked == nil {
		v.relayState.parked = map[relay.ID]relay.Buffer{}
	}
	if len(v.relayState.parked) < 1024 {
		v.relayState.parked[b.ID] = b
	}
}

// rebindParked brings a parked buffer back once the user reopens it.
func (v *view) rebindParked(target string) {
	owner := v
	if v.relayOwner != nil {
		owner = v.relayOwner
	}
	if owner.relayState == nil {
		return
	}
	for id, b := range owner.relayState.parked {
		name := relayTarget(b)
		if name == "" {
			name = b.Name
		}
		if v.roster.Same(name, target) && owner.relayGroup(b) == v {
			delete(owner.relayState.parked, id)
			owner.relayBuffer(b, false)
		}
	}
}

// backendKind is the backend of the connection this view belongs to. The
// per-network views an Injected or WeeChat connection creates carry their own
// profile, so ask the owner rather than the child.
func (v *view) backendKind() string {
	if v.relayOwner != nil {
		return v.relayOwner.profile.Backend
	}
	return v.profile.Backend
}
