package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/backend"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

// maxRelayGroups bounds how many per-server networks one relay can create.
const maxRelayGroups = 32

type binding struct {
	net    *Network
	target string
	buffer relay.Buffer
}

// relayState is shared by a relay connection and the per-server networks it
// groups its buffers into.
type relayState struct {
	windowReady map[relay.ID]func()
	merged      core.TranscriptCache
	windows     relay.Windows
	loading     map[relay.ID]*core.Buffer
	clock       string
	session     relay.Session
	owner       *Network
	bindings    map[relay.ID]*binding
	groups      map[string]*Network
	refresh     map[relay.ID]bool
	// parked holds buffers the relay listed that the user had closed. They stay
	// hidden until reopened, so a reconnect doesn't resurrect every old chat.
	parked map[relay.ID]relay.Buffer
	// names maps relay buffer ids to their network id and buffer name, for the
	// reader goroutine, which cannot take the manager lock to ask.
	names sync.Map
	// Injected only: the account's network list, and the group of each network
	// by its Injected ID.
	manager injected.NetworkManager
	nets    injectedList
	servers map[string]*Network
}

type relayName struct{ netID, name string }

// lookup is the RelayBuffer of this session.
func (rs *relayState) lookup(id relay.ID) (string, string, bool) {
	v, ok := rs.names.Load(id)
	if !ok {
		return "", "", false
	}
	r := v.(relayName)
	return r.netID, r.name, true
}

func (n *Network) dialRelay(ctx context.Context, gen int, p core.Profile, password, totp string) {
	dial, tlsConfig, err := core.Transport(p)
	if err != nil {
		n.failed(gen, &irc.AuthError{Reason: err.Error()})
		return
	}
	cfg := relay.Config{InjectedCountUnmarked: p.InjectedCountUnmarked, OnDemand: core.IsWeeChatBackend(p.Backend), URL: p.Address, Password: password, TOTP: totp, AllowPlain: p.DisableTLS, TLS: tlsConfig, DialContext: dial}
	client, err := backend.Connect(ctx, p.Backend, cfg)
	if err != nil {
		var auth *relay.AuthError
		if errors.As(err, &auth) && auth.TOTP {
			n.m.Update(func() {
				if n.Gen == gen {
					n.teardown()
					n.NeedTOTP = true
					n.Status = "Needs an authenticator code"
				}
			})
			return
		}
		n.failed(gen, err)
		return
	}
	stale := false
	var names *relayState
	n.m.Update(func() {
		if n.Gen != gen || ctx.Err() != nil {
			stale = true
			return
		}
		n.Relay = client
		names = &relayState{session: client, owner: n, bindings: map[relay.ID]*binding{}, groups: map[string]*Network{}, refresh: map[relay.ID]bool{}}
		if core.IsInjectedBackend(p.Backend) {
			names.manager, _ = client.(injected.NetworkManager)
		}
		n.relayS = names
		n.Client = n.newRelayClient(true)
		n.Ready, n.askCert = true, false
		n.Diag.Connected(nil)
		n.Retry.Reset()
		n.Status = "Connected · synchronizing " + n.Label()
		n.Notice("Server", "Connected to "+n.Label())
		if named, ok := client.(interface{ AccountName() string }); ok && named.AccountName() != "" {
			n.Profile.AccountName = named.AccountName()
		}
		for _, c := range n.m.Children(n) {
			if c.relayChild() {
				n.adopt(c)
			}
		}
	})
	if stale {
		client.Close()
		return
	}
	events := make(chan relay.Event, 64)
	go client.Run(events)
	hooks := n.m.Hooks
	for e := range events {
		e := e
		// Script filters run on this goroutine, so a slow script never stalls
		// the window.
		if e.Err == nil && hooks != nil && names != nil {
			var drop bool
			if e.Response, drop = hooks.FilterRelay(names.lookup, e.Response); drop {
				continue
			}
		}
		n.m.Update(func() {
			if n.Gen != gen || ctx.Err() != nil {
				return
			}
			if e.Err != nil {
				n.lost(gen, e.Err)
				return
			}
			n.relayResponse(e.Response)
		})
	}
	n.m.Update(func() {
		if n.Gen == gen && ctx.Err() == nil {
			n.lost(gen, errors.New("relay event stream closed"))
		}
	})
}

func (n *Network) newRelayClient(owns bool) *relayClient {
	gen := n.Gen
	owner := n
	if n.relayS != nil {
		owner = n.relayS.owner
	}
	return &relayClient{weechat: core.IsWeeChatBackend(owner.Profile.Backend), session: n.relayS.session, buffers: map[string]relay.Buffer{}, owns: owns, deliver: func(r relay.Response) {
		owner.m.Update(func() {
			if owner.Gen == gen {
				owner.relayResponse(r)
			}
		})
	}}
}

// named gives a relay group its current name.
func (n *Network) named(name, byName string) {
	n.Profile.Name = name
	if byName != "" {
		n.formerID = n.Parent.ID + "/relay/" + byName
	}
}

// FormerID is the ID an Injected network's group had while it was known by
// name, so choices saved then still apply to it. Other networks have none.
func (n *Network) FormerID() string { return n.formerID }

// adoptSettings moves what was saved for a group under its name to the key it
// has now, on disk too.
func (n *Network) adoptSettings(from, to string) {
	settings, ok := n.Profile.NetworkSettings[from]
	if !ok {
		return
	}
	n.Profile.SetBufferSettings(to, settings)
	if !n.m.Persist {
		return
	}
	repo, err := core.DefaultRepository()
	if err == nil {
		err = repo.SaveBufferSettings(n.ID, to, settings)
	}
	if err != nil {
		n.Notice("Server", "Layout and read positions were not saved: "+err.Error())
	}
}

// adopt reconnects a per-server network created in an earlier session.
func (n *Network) adopt(child *Network) {
	if core.IsWeeChatBackend(n.Profile.Backend) && child.relayS != n.relayS {
		child.syncs = map[string]*core.ReadSync{}
	}
	child.Profile.WeeChat = n.Profile.WeeChat
	child.relayS = n.relayS
	child.Relay = n.relayS.session
	child.Client = n.newRelayClient(false)
	child.Ready = true
	child.userOff = false
	child.Status = "Connected · " + child.Label()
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

// relayGroup picks the network a relay buffer belongs to: a child per IRC
// server the relay is connected to, or the relay connection itself.
func (n *Network) relayGroup(b relay.Buffer) *Network {
	rs := n.relayS
	server := b.Local["server"]
	if server == "" {
		return n
	}
	key := b.Local["plugin"] + ":" + server
	// An Injected network is told apart by its ID, so renaming it keeps its
	// group and everything saved for it. byName is what it was kept under.
	byName := ""
	if serverID := b.Local["server_id"]; serverID != "" && core.IsInjectedBackend(n.Profile.Backend) {
		byName, key = key, "id:"+serverID
	}
	id := n.ID + "/relay/" + key
	if n.m.dismissed[id] {
		return nil
	}
	name := n.Profile.Name + " / " + server
	if g := rs.groups[key]; g != nil {
		g.named(name, byName)
		return g
	}
	child := n.m.Network(id)
	if child == nil {
		if len(rs.groups) >= maxRelayGroups {
			return n
		}
		p := core.Profile{ID: id, ParentID: n.ID, Name: name, Backend: n.Profile.Backend, Nick: b.Local["nick"]}
		saved := "relay:" + key
		if _, ok := n.Profile.NetworkSettings[saved]; !ok && byName != "" {
			n.adoptSettings("relay:"+byName, saved)
		}
		p.SetBufferSettings("", n.Profile.BufferSettingsFor(saved))
		child = n.m.Add(p)
		child.Parent = n
	}
	child.named(name, byName)
	n.adopt(child)
	child.State.Nick = firstNonEmpty(b.Local["nick"], child.State.Nick)
	child.Notice("Server", "Connected to "+server+" through "+n.Label())
	rs.groups[key] = child
	return child
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func relayAuthor(line relay.Line) string {
	for _, tag := range line.Tags {
		if strings.HasPrefix(tag, "nick_") {
			return strings.TrimPrefix(tag, "nick_")
		}
	}
	return strings.TrimSpace(appearance.Plain(line.Prefix))
}

// relayEntry turns a relay line into a transcript entry.
func (n *Network) relayEntry(b relay.Buffer, line relay.Line, live bool) core.Entry {
	at, err := time.Parse(time.RFC3339Nano, line.Date)
	if err != nil {
		at = time.Now()
	}
	nick := n.State.Nick
	prefix := strings.TrimSpace(appearance.Plain(line.Prefix))
	own := nick != "" && strings.EqualFold(strings.TrimLeft(prefix, "~&@%+"), nick)
	chat := false
	highlight := line.Highlight
	for _, tag := range line.Tags {
		switch tag {
		case "self_msg":
			own = true
		case "notify_highlight":
			highlight = true
		case "irc_privmsg", "irc_action", "irc_notice":
			chat = true
		}
	}
	text := prefix + " " + line.Message
	if prefix != "*" && prefix != "--" && prefix != "-->" && prefix != "<--" {
		for _, tag := range line.Tags {
			if who, ok := strings.CutPrefix(tag, "nick_"); ok && who != "" {
				text = "<" + who + "> " + line.Message
				break
			}
		}
	}
	motd := slices.Contains(line.Tags, "irc_372")
	if motd {
		text = line.Message
	}
	kind := core.KindFromTags(line.Tags)
	if chat && !own && nick != "" && core.Mention(appearance.Plain(line.Message), nick) {
		highlight = true
	}
	if chat && !own && !(core.IsWeeChatBackend(n.Profile.Backend) && n.Profile.WeeChat.RemoteKeywords) {
		for _, w := range n.State.HighlightWords {
			if core.ContainsWord(line.Message, strings.TrimSpace(w)) {
				highlight = true
				break
			}
		}
	}
	highlight = highlight && !own && kind == core.EventNone
	unread := live && !own && kind == core.EventNone
	if !live {
		unread = (b.LastRead >= 0 && line.ID > b.LastRead || b.LastRead < 0 && b.FirstUnread != nil && *b.FirstUnread && !n.Profile.WeeChat.LocalReads) && !own && kind == core.EventNone
	}
	e := core.Entry{ID: "relay:" + b.ID.String() + ":" + line.ID.String(), Text: text, MOTD: motd, At: at.Local(), Unread: unread, Highlight: highlight, Kind: kind, Live: live}
	if core.IsWeeChatBackend(n.Profile.Backend) {
		e.SuppressAlert = !live || n.Profile.WeeChat.Silences(line)
	}
	if core.IsInjectedBackend(n.relayBackend()) {
		e.Lock = otr.LockFromLineTags(line.Tags)
	}
	return e
}

func (n *Network) relayBackend() string {
	if n.relayS != nil {
		return n.relayS.owner.Profile.Backend
	}
	return n.Profile.Backend
}

func (n *Network) relayBuffer(b relay.Buffer, older bool) {
	if b.ID <= 0 || n.relayS == nil {
		return
	}
	rs := n.relayS
	group := n.relayGroup(b)
	if group == nil {
		return
	}
	target := relayTarget(b)
	if target == "" {
		target = b.Name
	}
	if target != "Server" && group.Closed.Has(group.State.Roster, target) {
		if len(rs.parked) < 1024 {
			if rs.parked == nil {
				rs.parked = map[relay.ID]relay.Buffer{}
			}
			rs.parked[b.ID] = b
		}
		return
	}
	delete(rs.parked, b.ID)
	if old, ok := rs.bindings[b.ID]; ok && old.net == group && old.target != target {
		group.State.Buffer(old.target).Name = target
		if core.IsWeeChatBackend(n.Profile.Backend) {
			before, after := group.Fold(old.target), group.Fold(target)
			if at, ok := group.read[before]; ok {
				delete(group.read, before)
				group.read[after] = at
			}
			delete(group.syncs, before)
			group.State.Roster.ForgetRelayChannel(old.target)
			if n.m.viewing == group && group.State.Roster.Same(n.m.viewingBuffer, old.target) {
				n.m.SetViewing(group, target)
			}
			if n.m.OnRelayRename != nil {
				n.m.OnRelayRename(group, old.target, target)
			}
		}
		if c, ok := group.Client.(*relayClient); ok {
			c.forget(old.target, b.ID)
		}
	}
	if c, ok := group.Client.(*relayClient); ok {
		c.bind(target, b)
	}
	hasRoster := b.Root.Groups != nil || b.Root.Nicks != nil || b.Root.ID != 0
	if prev := rs.bindings[b.ID]; prev != nil && !hasRoster {
		b.Root = prev.buffer.Root
	}
	if n.Profile.WeeChat.LocalReads && core.IsWeeChatBackend(n.Profile.Backend) {
		b.LastRead = -1
	}
	rs.bindings[b.ID] = &binding{group, target, b}
	rs.bindings[b.ID].buffer.Lines = nil
	if id := b.Local["server_id"]; id != "" && group != n && rs.manager != nil {
		if rs.servers == nil {
			rs.servers = map[string]*Network{}
		}
		rs.servers[id] = group
	}
	rs.names.Store(b.ID, relayName{group.Profile.ID, target})
	if nick := b.Local["nick"]; nick != "" {
		group.State.Nick = nick
	}
	buf := group.State.Buffer(target)
	buf.Topic = b.Title
	if IsChannel(target) && (!group.State.Roster.Has(target) || hasRoster) {
		core.SetRelayMembers(group.State.Roster, target, b.Root, core.IsWeeChatBackend(n.Profile.Backend))
	}
	var first *core.Entry
	if len(buf.Entries) > 0 {
		e := buf.Entries[0]
		first = &e
	}
	group.applySavedRead(buf)
	var newest time.Time
	if len(buf.Entries) > 0 {
		newest = buf.Entries[len(buf.Entries)-1].At
	}
	start := true
	for _, line := range b.Lines {
		if line.Displayed {
			e := group.relayEntry(b, line, false)
			// A snapshot that starts after everything held may have skipped lines.
			if buf.Add(e) && start && !newest.IsZero() && e.At.After(newest) {
				buf.Gap(e.At)
			}
			start = false
		}
	}
	buf.MarkRelayRead("relay:"+b.ID.String()+":", b.LastRead)
	group.applySavedRead(buf)
	if older && first != nil {
		for i, e := range buf.Entries {
			if e.ID == first.ID {
				group.shift[group.Fold(target)] += i
				if i == 0 && older {
					group.noOlder[group.Fold(target)] = true
				}
				break
			}
		}
	}
	if ready := rs.windowReady[b.ID]; ready != nil && !rs.windows.Deferred(b.ID) {
		delete(rs.windowReady, b.ID)
		ready()
	}
	if view, name := n.m.Viewing(); view == group && group.State.Roster.Same(name, target) {
		rs.windows.Queue(b.ID, relay.SelectedWindow)
	}
	if n.m.isViewed(group, target) && !rs.windows.Deferred(b.ID) {
		group.MarkRead(target)
	}
}

func (n *Network) relayResponse(r relay.Response) {
	rs := n.relayS
	if rs == nil {
		return
	}
	if handled, valid := rs.windows.Accept(r); handled && !valid {
		if r.Code >= 400 {
			n.Notice("Server", "WeeChat history failed. Reopen the channel to retry.")
		}
		return
	}
	if clock, ok := relay.ClockUpdate(r); ok {
		rs.clock = clock
	}
	if msg := relay.OptionNotice(r); msg != "" {
		n.Notice("Server", msg)
		return
	}
	if r.Event == "upgrade" {
		n.Status = "WeeChat upgrading…"
		return
	}
	if r.Event == "upgrade_ended" {
		n.Status = "Resynchronizing WeeChat…"
		return
	}
	if r.Code >= 400 {
		n.Notice("Server", fmt.Sprintf("Relay error %d (%s)", r.Code, r.Request))
		return
	}
	if r.Event == "buffer_closed" && r.Type == "" {
		n.relayClosed(r.BufferID)
		return
	}
	if r.Event == "typing_buffer_reset" || r.Event == "typing_reset_buffer" {
		if bd, ok := rs.bindings[r.BufferID]; ok {
			bd.net.Typing.ClearBuffer(bd.target)
		}
		return
	}
	switch r.Type {
	case "injected-whois", "injected-error":
		bd := rs.bindings[r.BufferID]
		if bd == nil || !core.IsInjectedBackend(n.Profile.Backend) {
			return
		}
		g := bd.net
		if r.Type == "injected-whois" {
			var who injected.Whois
			if json.Unmarshal(r.Body, &who) == nil {
				g.State.Roster.RememberWhois(who.Nick, who.Info)
			}
			return
		}
		var problem injected.CommandError
		if json.Unmarshal(r.Body, &problem) != nil {
			return
		}
		if problem.Target != "" {
			if g.State.Roster.Same(g.JoinFocus, problem.Target) {
				g.JoinFocus = ""
			}
			for _, buf := range g.State.Buffers {
				if buf.Name != "Server" && g.State.Roster.Same(buf.Name, problem.Target) {
					g.Notice(buf.Name, problem.Message)
					break
				}
			}
			g.Masks.FailFor(g.State.Roster, problem.Target, problem.Message)
		}
		if n.m.OnCommandError != nil {
			n.m.OnCommandError(g, problem.Message)
		}
	case "injected-expiry":
		var msg string
		if core.IsInjectedBackend(n.Profile.Backend) && json.Unmarshal(r.Body, &msg) == nil {
			n.Notice("Server", msg)
			if n.m.OnCommandError != nil {
				n.m.OnCommandError(n, msg)
			}
		}
	case "injected-delay":
		var msg string
		if core.IsInjectedBackend(n.Profile.Backend) && json.Unmarshal(r.Body, &msg) == nil && n.m.OnCommandError != nil {
			n.m.OnCommandError(n, msg)
		}
	case "sync-state":
		var s injected.SyncState
		if json.Unmarshal(r.Body, &s) == nil {
			n.syncState(s.State)
		}
	case "network-state", "network-removed", "networks-changed", "networks-listed":
		n.injectedResponse(r)
	case "version":
		var body struct {
			Version string `json:"relay_api_version"`
		}
		_ = json.Unmarshal(r.Body, &body)
		n.Status = "Connected · relay API " + body.Version
	case "buffers":
		var buffers []relay.Buffer
		if json.Unmarshal(r.Body, &buffers) != nil || buffers == nil {
			n.Notice("Server", "Invalid relay buffer snapshot")
			return
		}
		if r.RequestID == "snapshot" {
			rs.windows.Reset(n.Relay, buffers)
			rs.windowReady = nil
			rs.clock = ""
			if n.Profile.WeeChat.FollowClock {
				relay.RequestClock(n.Relay)
			}
		}
		if r.RequestID == "snapshot" && core.IsWeeChatBackend(n.Profile.Backend) {
			seen := map[relay.ID]bool{}
			for _, b := range buffers {
				seen[b.ID] = true
			}
			for id := range rs.bindings {
				if !seen[id] {
					n.relayClosed(id)
				}
			}
		}
		if len(buffers) > 512 && !core.IsWeeChatBackend(n.Profile.Backend) {
			n.Notice("Server", fmt.Sprintf("Relay has %d buffers, showing the first 512", len(buffers)))
			buffers = buffers[:512]
		}
		for _, b := range buffers {
			n.relayBuffer(b, false)
		}
		n.Status = "Connected · " + n.Label()
	case "lines":
		if bd := rs.bindings[r.BufferID]; bd != nil && strings.HasPrefix(r.RequestID, "older:") {
			if b, err := relay.MergePart(r, bd.buffer); err == nil {
				n.relayBuffer(b, true)
			}
		}
	case "buffer":
		var b relay.Buffer
		if json.Unmarshal(r.Body, &b) == nil {
			if r.Event == "buffer_closed" {
				if b.Local["left"] != "" {
					n.relayLeft(b)
				}
				n.relayClosed(b.ID)
			} else {
				if strings.HasPrefix(r.RequestID, "filters:") {
					bd, ok := rs.bindings[b.ID]
					if !ok {
						return
					}
					bd.net.State.Buffer(bd.target).RefreshRelayFilter("relay:"+b.ID.String()+":", b.Lines, func(line relay.Line) core.Entry {
						return bd.net.relayEntry(bd.buffer, line, false)
					})
					return
				}
				if r.Event == "buffer_cleared" {
					if bd, ok := rs.bindings[b.ID]; ok {
						buf := bd.net.State.Buffer(bd.target)
						buf.Entries, buf.Lines = nil, nil
						buf.SetCounts(0, 0)
					}
				}
				var joined *Network
				if b.Local["joined"] != "" {
					// Our own join, made here or elsewhere, undoes a close.
					if joined = n.relayGroup(b); joined != nil {
						joined.Reopen(relayTarget(b))
					}
				}
				if strings.HasPrefix(r.RequestID, "window:") {
					if bd := rs.bindings[b.ID]; bd != nil {
						buf := bd.net.State.Buffer(bd.target)
						if buf.NeedsRelayLines() && !n.Profile.WeeChat.LocalReads {
							if !buf.MergeHotlistLines(b.Lines, func(l relay.Line) core.Entry { return bd.net.relayEntry(b, l, true) }) {
								if rs.loading == nil {
									rs.loading = map[relay.ID]*core.Buffer{}
								}
								rs.loading[b.ID] = nil
								n.Notice("Server", "WeeChat returned no visible history for "+bd.target+". Select it again to retry.")
								return
							}
						}
					}
				}
				n.relayBuffer(b, strings.HasPrefix(r.RequestID, "older:"))
				// Only a join asked for here moves the window.
				if joined != nil && joined.JoinFocus != "" && joined.State.Roster.Same(joined.JoinFocus, relayTarget(b)) && n.m.OnOwnJoin != nil {
					n.m.OnOwnJoin(joined, relayTarget(b))
				}
			}
		}
	case "typing":
		var t relay.Typing
		if bd, ok := rs.bindings[r.BufferID]; ok && json.Unmarshal(r.Body, &t) == nil && t.Nick != "" &&
			!bd.net.State.Roster.Same(t.Nick, bd.net.State.Nick) && n.m.Prefs.ShowTyping {
			bd.net.Typing.Set(bd.target, t.Nick, t.State, time.Now())
			bd.net.typingSchedule()
		}
	case "line":
		bd, ok := rs.bindings[r.BufferID]
		if !ok {
			break
		}
		var line relay.Line
		if json.Unmarshal(r.Body, &line) != nil {
			break
		}
		g := bd.net
		if r.Event == "" || r.Event == "buffer_line_added" {
			g.Masks.Relay(g.State.Roster, line, core.IsInjectedBackend(g.Profile.Backend))
		}
		if (r.Event == "" || r.Event == "buffer_line_added") && g.relayListLine(line) {
			break
		}
		entry := g.relayEntry(bd.buffer, line, true)
		buf := g.State.Buffer(bd.target)
		if buf.ApplyRelayEdit(r.Event, line.Displayed, entry) || !line.Displayed {
			break
		}
		if c, ok := g.Client.(*relayClient); ok && core.IsWeeChatBackend(n.relayBackend()) {
			c.noteOTRLine(bd.buffer.ID, line)
		}
		if author := relayAuthor(line); author != "" && author != "--" {
			g.LastSpoke[g.Fold(author)] = time.Now()
		}
		buf.Add(entry)
		if n.m.isViewed(g, bd.target) {
			g.MarkRead(bd.target)
		}
	case "hotlist":
		if rs.windows.Expire(time.Now()) > 0 {
			n.Notice("Server", "WeeChat history timed out. Select the affected buffer to retry.")
		}
		if n.Profile.WeeChat.LocalReads && core.IsWeeChatBackend(n.Profile.Backend) {
			return
		}
		var entries []struct {
			ID    relay.ID `json:"buffer_id"`
			Count []int    `json:"count"`
		}
		if json.Unmarshal(r.Body, &entries) != nil {
			break
		}
		counts := map[relay.ID][2]int{}
		for _, item := range entries {
			bd := rs.bindings[item.ID]
			channel := bd != nil && bd.buffer.Local["type"] == "channel" && core.IsWeeChatBackend(n.Profile.Backend)
			total, hl := relay.HotlistCounts(item.Count, channel)
			counts[item.ID] = [2]int{total, hl}
			if bd != nil && hl > 0 {
				rs.windows.Queue(item.ID, relay.HighlightWindow)
			}
		}
		for id, bd := range rs.bindings {
			if n.m.isViewed(bd.net, bd.target) {
				continue
			}
			c := counts[id]
			if c[0] > 0 {
				rs.windows.Queue(id, relay.UnreadWindow)
			}
			buf := bd.net.State.Buffer(bd.target)
			hadUnread := buf.Unread > 0
			if core.IsWeeChatBackend(n.Profile.Backend) {
				buf.SetWeeChatHotlist(c[0], c[1], rs.windows.Deferred(id))
			} else {
				buf.SetHotlist(c[0], c[1])
			}
			if hadUnread && buf.Unread == 0 && counts[id] == [2]int{} && core.IsWeeChatBackend(n.Profile.Backend) && len(buf.Entries) > 0 {
				// Another client cleared this buffer. Persist locally without echoing a read.
				buf.MarkRead(buf.Entries[len(buf.Entries)-1].At)
				key := bd.net.Fold(bd.target)
				if buf.ReadAt.After(bd.net.read[key]) {
					bd.net.read[key] = buf.ReadAt
					bd.net.saveLater()
				}
			}
		}
	case "nick", "nick_group":
		if rs.windows.Deferred(r.BufferID) {
			return
		}
		if bd := rs.bindings[r.BufferID]; bd != nil && bd.buffer.Root.ApplyNickEvent(r) {
			core.SetRelayMembers(bd.net.State.Roster, bd.target, bd.buffer.Root, core.IsWeeChatBackend(n.Profile.Backend))
			return
		}
		n.refreshRelayBuffer(r.BufferID)
		return
	}
	if strings.HasPrefix(r.Event, "nicklist_") {
		if rs.windows.Deferred(r.BufferID) {
			return
		}
		n.refreshRelayBuffer(r.BufferID)
	}
	if r.Event == "quit" {
		n.lost(n.Gen, errors.New("WeeChat exited"))
	}
}

// unpark binds a backend buffer that was held back because the user had closed
// it, now that they opened it again. Without this the buffer stays unbound, and
// anything keyed by it, OTR among them, can't find the conversation. It reports
// whether there was one.
func (n *Network) unpark(name string) (found bool) {
	rs := n.relayS
	if rs == nil {
		return false
	}
	for id, b := range rs.parked {
		target := relayTarget(b)
		if target == "" {
			target = b.Name
		}
		// The same nickname can be parked on two servers: take only ours.
		if n.State.Roster.Same(target, name) && n.relayGroup(b) == n {
			delete(rs.parked, id)
			n.relayBuffer(b, false)
			// Nothing said while it was held is in that copy.
			n.reloadRelayBuffer(b.ID)
			found = true
		}
	}
	return found
}

// reloadRelayBuffer reads a buffer again, lines included.
func (n *Network) reloadRelayBuffer(id relay.ID) {
	rs := n.relayS
	// Injected answers zero from memory, where WeeChat needs a line count.
	count := 0
	if core.IsWeeChatBackend(n.relayBackend()) {
		count = 100
	}
	gen, session := n.Gen, rs.session
	go func() {
		response, err := session.Fetch(id, count)
		n.m.Update(func() {
			if _, bound := rs.bindings[id]; err != nil || !bound || n.Gen != gen || n.relayS != rs {
				return
			}
			var b relay.Buffer
			if json.Unmarshal(response.Body, &b) == nil {
				n.relayBuffer(b, false)
			}
		})
	}()
}

// relayLeft forgets that a channel was closed once the backend confirms the
// account is no longer in it, so that joining it again shows it.
func (n *Network) relayLeft(b relay.Buffer) {
	g, target := n.relayGroup(b), relayTarget(b)
	if g != nil && IsChannel(target) && g.Closed.Reopen(g.State.Roster, target) {
		g.Profile.ClosedBuffers = g.Closed
		g.saveLater()
	}
}

// syncState says in the status of an account and its networks whether the
// live connection is up and the gap behind it filled.
func (n *Network) syncState(state string) {
	word := (injected.SyncState{State: state}).Label()
	if word == "" {
		return
	}
	n.Status = word + " · " + n.Label()
	for _, c := range n.m.Children(n) {
		if c.relayS == n.relayS {
			c.Status = word + " · " + c.Label()
		}
	}
}

// relayClosed drops a buffer the relay closed.
func (n *Network) relayClosed(id relay.ID) {
	rs := n.relayS
	delete(rs.parked, id)
	delete(rs.loading, id)
	delete(rs.windowReady, id)
	rs.windows.Forget(id)
	bd, ok := rs.bindings[id]
	if !ok {
		return
	}
	g := bd.net
	g.Typing.ClearBuffer(bd.target)
	if core.IsWeeChatBackend(n.Profile.Backend) {
		g.State.Roster.ForgetRelayChannel(bd.target)
		delete(g.syncs, g.Fold(bd.target))
		delete(g.noOlder, g.Fold(bd.target))
	}
	if bd.target != "Server" && core.IsWeeChatBackend(n.relayBackend()) && n.m.OnRelayClosing != nil {
		n.m.OnRelayClosing(g, bd.target)
	}
	for i, b := range g.State.Buffers {
		if g.State.Roster.Same(b.Name, bd.target) && b.Name != "Server" {
			g.State.Buffers = append(g.State.Buffers[:i], g.State.Buffers[i+1:]...)
			break
		}
	}
	if c, ok := g.Client.(*relayClient); ok {
		c.forget(bd.target, id)
		c.dropOTR(id)
	}
	delete(rs.bindings, id)
	rs.names.Delete(id)
}

// refreshRelayBuffer re-reads the nicklist after an incomplete delta.
func (n *Network) refreshRelayBuffer(id relay.ID) {
	rs := n.relayS
	if rs == nil || rs.refresh[id] {
		return
	}
	rs.refresh[id] = true
	gen, session := n.Gen, rs.session
	go func() {
		response, err := relay.FetchPart(session, id, 0)
		n.m.Update(func() {
			if n.Gen != gen || n.relayS != rs {
				return
			}
			delete(rs.refresh, id)
			// The buffer may have closed while this was on its way.
			if bd, bound := rs.bindings[id]; err == nil && bound {
				if b, err := relay.MergePart(response, bd.buffer); err == nil {
					b.Lines = nil
					n.relayBuffer(b, false)
				}
			}
		})
	}()
}

// relayOlder fetches more lines of a relay buffer.
func (n *Network) relayOlder(target, key string, finish func(error)) {
	c, ok := n.Client.(*relayClient)
	if !ok {
		return
	}
	n.hist[key] = time.Now()
	count := min(n.State.Limit(), len(n.State.Buffer(target).Entries)+100)
	go func() {
		err := c.older(target, count)
		if err != nil {
			finish(err)
			return
		}
		// older delivers the response, which runs through relayResponse.
		n.m.Update(func() { delete(n.hist, key) })
	}()
}

// relayClient adapts a relay session to the Client interface.
type relayClient struct {
	weechat bool
	session relay.Session
	mu      sync.RWMutex
	buffers map[string]relay.Buffer
	owns    bool
	deliver func(relay.Response)
	// otrSeen is the state of each WeeChat OTR session, as the plugin's own
	// lines last reported it. It is keyed by buffer ID, so a renamed buffer
	// keeps its state and a new buffer under an old name starts without one.
	// Guarded by mu.
	otrSeen map[relay.ID]otr.Lock
}

func (c *relayClient) bind(target string, b relay.Buffer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b.Lines = nil
	c.buffers[target] = b
}

// forget unbinds target, unless another buffer has taken the name since.
func (c *relayClient) forget(target string, id relay.ID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buffers[target].ID == id {
		delete(c.buffers, target)
	}
}
func (c *relayClient) buffer(target string) (relay.Buffer, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	b, ok := c.buffers[target]
	return b, ok
}
func (c *relayClient) input(target, text string) error {
	b, ok := c.buffer(target)
	if !ok {
		return errors.New("wait for the relay buffer to appear")
	}
	return c.session.Input(b.ID, text)
}
func (c *relayClient) Close() error {
	if c.owns {
		return c.session.Close()
	}
	return nil
}
func (c *relayClient) SendChat(target, text string, action bool) (bool, error) {
	if text == "" || strings.ContainsAny(text, "\r\n\x00") {
		return true, errors.New("invalid relay message")
	}
	if _, ok := c.buffer(target); !ok {
		if strings.ContainsAny(target, " \r\n\x00:") {
			return true, errors.New("invalid message target")
		}
		if action {
			return true, errors.New("open the relay conversation before sending an action")
		}
		return true, c.input("Server", "/msg "+target+" "+text)
	}
	if action {
		if strings.ContainsRune(text, '\x01') {
			return true, errors.New("invalid action")
		}
		text = "/me " + text
	} else if strings.HasPrefix(text, "/") {
		text = "/" + text
	}
	// The relay echoes every line back, so the caller shows nothing itself.
	return true, c.input(target, text)
}

// Some relays expose channels without a separate server buffer. A WeeChat
// channel on this same IRC network is also a valid /list and /join context.
func (c *relayClient) channelCommandBuffer() (relay.ID, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if b, ok := c.buffers["Server"]; ok && b.Name != "core.weechat" {
		return b.ID, true
	}
	if c.weechat && !c.owns {
		for _, b := range c.buffers {
			if b.Local["type"] == "channel" && b.Local["server"] != "" {
				return b.ID, true
			}
		}
	}
	return 0, false
}

func (c *relayClient) channelCommand(command string) error {
	id, ok := c.channelCommandBuffer()
	if !ok {
		return errors.New("select an IRC network with an available server or channel buffer")
	}
	return c.session.Input(id, command)
}

func (c *relayClient) Join(ch string) error { return c.JoinKey(ch, "") }
func (c *relayClient) JoinKey(ch, key string) error {
	if !IsChannel(ch) || strings.ContainsAny(ch, " \r\n\x00,") || strings.ContainsAny(key, " \r\n\x00,") {
		return errors.New("invalid channel")
	}
	if key != "" {
		return c.channelCommand("/join " + ch + " " + key)
	}
	return c.channelCommand("/join " + ch)
}
func (c *relayClient) Part(ch, reason string) error { return c.input(ch, "/part "+reason) }
func (c *relayClient) Nick(n string) error {
	if strings.ContainsAny(n, " \r\n\x00:") || n == "" {
		return errors.New("invalid nickname")
	}
	return c.input("Server", "/nick "+n)
}
func (c *relayClient) Whois(n string) error {
	if strings.ContainsAny(n, " \r\n\x00:") || n == "" {
		return errors.New("invalid nickname")
	}
	return c.input("Server", "/whois "+n)
}
func (c *relayClient) Topic(ch string) error { return c.input(ch, "/topic") }
func (c *relayClient) SetTopic(ch, text string) error {
	if text == "" {
		// A bare /topic only asks for the topic.
		text = "-delete"
	}
	return c.input(ch, "/topic "+text)
}
func (c *relayClient) Away(reason string) error {
	if strings.ContainsAny(reason, "\r\n\x00") {
		return errors.New("invalid away message")
	}
	if reason == "" {
		return c.input("Server", "/away")
	}
	return c.input("Server", "/away "+reason)
}
func (c *relayClient) List() error {
	if c.weechat {
		// Bypass the dedicated list buffer for this request only.
		return c.channelCommand("/list -raw *")
	}
	return c.channelCommand("/list")
}
func (c *relayClient) Tool(a irc.ToolAction) error { return c.input(a.Channel, a.RelayCommand()) }

// TypingSupported: Injected, and WeeChat Relay API 0.7.0 or later (WeeChat 5.0).
func (c *relayClient) TypingSupported() bool {
	if _, ok := c.session.(relay.Typer); !ok {
		return false
	}
	if gate, ok := c.session.(relay.TypingGate); ok {
		return gate.TypingAvailable()
	}
	return true
}
func (c *relayClient) Typing(target, state string) error {
	typer, ok := c.session.(relay.Typer)
	if !ok {
		return nil
	}
	b, known := c.buffer(target)
	if !known {
		return nil
	}
	return typer.Typing(b.ID, state)
}
func (c *relayClient) ReadCommand() string { return "relay-read" }

// readsWholeBuffer reports that any read marker clears the whole buffer.
func (c *relayClient) readsWholeBuffer() bool { return !relay.ReadsPosition(c.session) }
func (c *relayClient) ReadMarker(target string, at time.Time) error {
	if at.IsZero() {
		return nil
	}
	b, ok := c.buffer(target)
	if !ok {
		return nil
	}
	return relay.ReadAt(c.session, b.ID, at)
}
func (c *relayClient) older(target string, count int) error {
	b, ok := c.buffer(target)
	if !ok {
		return errors.New("unknown relay buffer")
	}
	response, err := relay.FetchPart(c.session, b.ID, count)
	if err == nil {
		response.BufferID = b.ID
		response.RequestID = "older:" + strconv.Itoa(count)
		c.deliver(response)
	}
	return err
}

// WeeChatBufferID resolves the current binding while the UI holds the manager lock.
func (n *Network) WeeChatBufferID(target string) relay.ID {
	if c, ok := n.Client.(*relayClient); ok && n.Ready && core.IsWeeChatBackend(n.relayBackend()) {
		if b, found := c.buffer(target); found {
			return b.ID
		}
	}
	return 0
}
