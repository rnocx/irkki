package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/backend"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var sequence atomic.Int64

func nextID() int64 { return time.Now().UnixNano() + sequence.Add(1) }
func (a *app) connect(p core.Profile, password, totp string) {
	for id := range a.dismissed {
		if id == p.ID || strings.HasPrefix(id, p.ID+"/") {
			delete(a.dismissed, id)
		}
	}
	a.connectNetwork(p, password, totp, true)
	for _, n := range a.networks {
		if n.profile.ID == p.ID {
			// Someone here asked, so a refused certificate may be asked about.
			n.unattended, n.askCert, n.askedAt = false, true, a.askState()
		}
	}
}
func (a *app) connectNetwork(p core.Profile, password, totp string, focus bool) {
	if password == "" && p.Password != "" {
		password = p.Password
	}
	var n *network
	for _, candidate := range a.networks {
		if candidate.profile.ID == p.ID {
			n = candidate
			break
		}
	}
	if n == nil {
		n = &network{}
		a.networks = append(a.networks, n)
	}
	if n.status == "connected" {
		n.diagnostics.End(n.irc, nil)
	}
	n.diagnostics.Dial()
	// The networks of a bouncer account belong to that server and login: they
	// are dropped when the profile now points at another.
	if old := n.profile; old.ID != "" && p.ParentID == "" && (old.Bouncer != p.Bouncer || old.Bouncer != "" && (old.Address != p.Address || old.SASLUser != p.SASLUser)) {
		a.removeChildren(n)
		n.sojuNetworks, n.zncNetworks = nil, nil
	}
	a.pauseChildren(n)
	if n.cancel != nil {
		n.cancel()
	}
	if n.irc != nil {
		n.irc.Close()
	}
	if n.relay != nil {
		a.restoreFSet(n)
		n.relay.Close()
	}
	n.irc = nil
	n.relay = nil
	if a.classic() && n.status == "connected" {
		n.recovery.Begin(time.Now())
	}
	n.recovery.RetryAt = time.Time{}
	n.recovery.RetryPaused = false
	a.suspendConnectionBuffers(n)
	// Another address may be another host, so nothing carries over to it.
	if n.profile.Address != p.Address {
		n.kept, n.forgetDrafts = nil, n.shown != nil
	}
	n.profile = p
	n.weeChatClock = ""
	n.whois = nil
	n.masks = nil
	a.loadPlayback(n, p)
	n.znc.token = ""
	n.secret = password
	n.usedCode = totp != ""
	n.status = "connecting"
	if n.views == nil {
		n.views = map[string]*bufferView{}
	}
	n.closed = core.ClosedBuffers{}
	for key, closed := range p.ClosedBuffers {
		if closed {
			n.closed[key] = true
		}
	}
	n.profile.ClosedBuffers = n.closed
	n.historyPending = map[string]bool{}
	n.remoteWindows = nil
	n.remoteSeen, n.remoteAlerts, n.remoteTyping = 0, false, nil
	if n.state == nil {
		n.state = core.NewState(p.Nick)
	} else {
		n.state.Roster = irc.NewRoster()
	}
	n.state.HighlightWords = append([]string(nil), a.visual.HighlightKeywords...)
	n.state.OnAlert = func(buffer string, e core.Entry) { a.alert(n, buffer, e) }
	n.attachHistory()
	if p.Backend == "irkki" || p.Backend == "weechat" || core.IsInjectedBackend(p.Backend) {
		n.state.Roster.Apply(irc.Message{Command: "005", Params: []string{p.Nick, "PREFIX=(qaohv)~&@%+", "supported"}}, p.Nick)
	}
	a.takeCarried(n, p)
	n.windows = relay.Windows{}
	n.metadata = nil
	n.parkedQueries = nil
	n.awaited = nil
	n.merged = core.TranscriptCache{}
	n.loadingUnread = nil
	n.ids = map[relay.ID]string{}
	n.scriptIDs = &sync.Map{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	n.fset = nil
	n.generation++
	generation := n.generation
	parentContext := a.ctx
	if p.ParentID != "" {
		for _, parent := range a.networks {
			if parent.profile.ID == p.ParentID && parent.ctx != nil {
				parentContext = parent.ctx
			}
		}
	}
	scriptIDs := n.scriptIDs
	ctx, cancel := context.WithCancel(parentContext)
	n.ctx = ctx
	n.cancel = cancel
	// A remote listed beside this computer's networks has nothing of its own to
	// show, and the lookup above may finish while the user is typing elsewhere.
	if focus && !n.recovery.Active && !(a.flat(n) && a.selected.n != nil) {
		a.selectBuffer(selection{n, "Server"})
	}
	a.render()
	a.networkMessage(connectingText(p.Name))
	go func() {
		dial, tlsConfig, err := core.Transport(p)
		if err != nil {
			a.post(func() {
				if generation == n.generation {
					a.lost(n, generation, err)
				}
			})
			return
		}
		if p.Backend == "irkki" || p.Backend == "weechat" || core.IsInjectedBackend(p.Backend) {
			cfg := relay.Config{InjectedCountUnmarked: p.InjectedCountUnmarked, OnDemand: core.IsWeeChatBackend(p.Backend), URL: p.Address, Password: password, TOTP: totp, AllowPlain: p.DisableTLS, TLS: tlsConfig, DialContext: dial}
			client, e := backend.Connect(ctx, p.Backend, cfg)
			if e != nil {
				a.postEvent(func() {
					if generation != n.generation {
						return
					}
					var auth *relay.AuthError
					if errors.As(e, &auth) && auth.TOTP {
						if n.unattended {
							cancel()
							n.status = "needs TOTP"
							n.state.Buffer("Server").Append(clean(e.Error()) + " · reconnect from this computer")
							a.render()
							return
						}
						form := tview.NewForm()
						code := ""
						form.AddPasswordField("Fresh TOTP", "", 6, '*', func(s string) { code = s })
						form.AddButton("Connect", func() {
							if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
								a.message("Enter six digits")
								return
							}
							a.dismiss()
							a.connect(p, password, code)
						}).AddButton("Cancel", func() { cancel(); a.dismiss() })
						n.status = "needs TOTP"
						a.render()
						if p.PublicOnly {
							form.AddTextView("", "A relay guest chose this address", 46, 1, false, false)
							form.AddTextView("", "Sent to "+tview.Escape(core.ShortAddress(p.Address, 38)), 46, 1, false, false)
						}
						a.modal("WeeChat authentication", form)
					} else {
						a.lost(n, generation, e)
					}
				})
				return
			}
			a.post(func() {
				if generation != n.generation {
					client.Close()
					return
				}
				n.relay = client
				if named, ok := client.(interface{ AccountName() string }); ok && named.AccountName() != "" {
					n.profile.AccountName = named.AccountName()
					for i, saved := range a.profiles {
						if saved.ID == n.profile.ID {
							a.profiles[i].AccountName = n.profile.AccountName
						}
					}
					if a.persist {
						if err := a.commitProfiles(); err != nil {
							a.message(err.Error())
						}
					}
				}
				n.status = "connected"
				n.diagnostics.Connected(nil)
				n.connectionError = ""
				a.announceConnected(n)
				if p.Backend == "irkki" {
					n.state.Buffer("Server").Append("Irkki relay · " + remoteStatus(n, true))
				}
				a.restoreConnectionBuffers(n)
				if n.retry.Attempts > 0 || !n.recovery.Lost.IsZero() {
					a.emit("reconnected", map[string]any{"network": n.profile.Name})
				}
				n.retry.Reset()
			})
			events := make(chan relay.Event, 128)
			go client.Run(events)
			defer client.Close()
			for {
				select {
				case <-ctx.Done():
					return
				case event, ok := <-events:
					if !ok {
						a.post(func() {
							if ctx.Err() == nil && generation == n.generation {
								a.lost(n, generation, errors.New("backend event stream closed"))
							}
						})
						return
					}
					drop := false
					if event.Err == nil {
						event.Response, drop = a.filterRelay(p.ID, scriptIDs, event.Response)
					}
					a.postEvent(func() {
						if generation != n.generation {
							return
						}
						if event.Err != nil {
							a.lost(n, generation, event.Err)
						} else if !drop {
							a.relayEvent(n, event.Response)
						}
						a.render()
					})
				}
			}
		}
		cfg := irc.Config{OTRAccount: p.ID, Debugf: core.Debugf, Address: p.Address, Nick: p.Nick, User: p.Nick, RealName: "Irkki terminal", SASLUser: p.SASLUser, SASLPassword: password, Plain: p.DisableTLS, TLSConfig: tlsConfig, DialContext: dial, Bouncer: p.Bouncer, BindNetwork: p.NetworkID}
		if p.Bouncer != "" && p.NetworkID == "" {
			// A bouncer control login talks to *status and friends, which OTR
			// refuses as targets; it carries no private chat of its own.
			cfg.OTRAccount = ""
		}
		if p.Bouncer == "znc" && p.SASLUser != "" {
			// ZNC picks the network from the PASS line, not from SASL or BIND.
			cfg.ServerPassword = core.ZNCLogin(p.SASLUser, p.NetworkID) + ":" + password
			cfg.SASLUser, cfg.SASLPassword, cfg.BindNetwork = "", "", ""
		}
		client, e := irc.Connect(ctx, cfg)
		if e != nil {
			a.post(func() {
				if generation == n.generation {
					a.lost(n, generation, e)
				}
			})
			return
		}
		a.post(func() {
			if generation != n.generation {
				client.Close()
				return
			}
			n.irc = client
		})
		events := make(chan irc.Event, 128)
		go client.Run(ctx, events)
		defer client.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-events:
				if !ok {
					a.post(func() {
						if ctx.Err() == nil && generation == n.generation {
							a.lost(n, generation, errors.New("IRC event stream closed"))
						}
					})
					return
				}
				// Script filters run here, on the reader goroutine, so a slow
				// script can never stall the UI. A dropped line never reaches it.
				drop := false
				if c := event.Message.Command; c == "PRIVMSG" || c == "NOTICE" {
					event.Message, drop = a.filterIRC(p.ID, event.Message)
				}
				a.postEvent(func() {
					if generation != n.generation {
						return
					}
					if event.Err != nil {
						a.lost(n, generation, event.Err)
					}
					if event.Message.Command != "" && !drop {
						n.masks.Accept(n.state.Roster, event.Message)
						a.sojuMessage(n, event.Message, password)
						if !a.zncMessage(n, event.Message, password) && !a.playbackMessage(n, event.Message) {
							a.ircMessage(n, event.Message)
						}
						if event.Message.Command == "001" {
							if zncControl(n) {
								a.discoverZNC(n)
							}
							a.requestPlayback(n)
							if p.Bouncer == "soju" && p.NetworkID == "" {
								go func() {
									if e := client.BouncerNetworks(); e != nil {
										a.post(func() {
											if generation == n.generation {
												n.state.Buffer("Server").Append("Soju discovery was not negotiated. Check the unscoped account username and the server's bouncer-networks capability.")
												a.message(e.Error())
												a.render()
											}
										})
									}
								}()
							}

						}
					}
					if event.Netsplit {
						a.emit("netsplit", map[string]any{"network": n.profile.Name})
					}
					if event.History != nil {
						a.historyBatch(n, event.History)
					}
					if event.Status != "" {
						target := "Server"
						if event.StatusPeer != "" {
							for _, b := range n.state.Buffers {
								if n.state.Roster.Same(b.Name, event.StatusPeer) {
									target = b.Name
									break
								}
							}
						}
						n.state.Buffer(target).Append(event.Status)
					}
					a.render()
				})
			}
		}
	}()
}
func (a *app) closeRelayBuffer(n *network, b relay.Buffer) {
	name, ok := n.ids[b.ID]
	if !ok {
		return
	}
	n.typingTracker().ClearBuffer(name)
	delete(n.groups, name)
	if core.IsWeeChatBackend(n.profile.Backend) {
		n.state.Roster.ForgetRelayChannel(name)
		a.view(selection{n, name}).Read = core.ReadSync{}
	}
	if b.Local["left"] != "" {
		a.reopenClosedBuffer(n, name)
	}
	delete(n.parkedQueries, b.ID)
	n.windows.Forget(b.ID)
	delete(n.loadingUnread, b.ID)
	delete(n.ids, b.ID)
	if n.scriptIDs != nil {
		n.scriptIDs.Delete(b.ID)
	}
	delete(n.remote, name)
	delete(n.metadata, name)
	for i, item := range n.state.Buffers {
		if item.Name == name {
			n.state.Buffers = append(n.state.Buffers[:i], n.state.Buffers[i+1:]...)
			break
		}
	}
	if a.splitSelection.n == n && a.splitSelection.name == name {
		a.splitSelection.name = "Server"
	}
	// The composer goes with its buffer, not on to the server row.
	if a.selected.n == n && a.selected.name == name {
		a.view(a.selected).Draft = a.input.GetText()
		a.selected.name = "Server"
		a.input.SetText(a.view(a.selected).Draft)
	}
}

func (a *app) relayEvent(n *network, r relay.Response) {
	if n.profile.Backend == "irkki" {
		if r.Type == "irkki-state" {
			a.irkkiState(n, r.Body)
		}
		return
	}
	if core.DebugOn() {
		name, known := n.ids[r.BufferID]
		core.Debugf("relay %s/%s buffer=%d name=%q known=%t selected=%q", r.Type, r.Event, r.BufferID, name, known, a.selected.name)
	}
	if handled, valid := n.windows.Accept(r); handled && !valid {
		if r.Code >= 400 {
			a.message("WeeChat history failed. Reopen the channel to retry.")
		}
		return
	}
	if clock, ok := relay.ClockUpdate(r); ok {
		n.weeChatClock = clock
		a.chatCache = nil
	}
	if msg := relay.OptionNotice(r); msg != "" {
		a.message(msg)
		return
	}
	if r.Event == "upgrade" {
		a.message("WeeChat upgrading…")
		return
	}
	if r.Event == "upgrade_ended" {
		a.message("Resynchronizing WeeChat…")
		return
	}
	if r.Event == "buffer_closed" && r.Type == "" {
		a.closeRelayBuffer(n, relay.Buffer{ID: r.BufferID})
		return
	}
	if r.Event == "typing_buffer_reset" || r.Event == "typing_reset_buffer" {
		if name, ok := n.ids[r.BufferID]; ok {
			n.typingTracker().ClearBuffer(name)
			a.refreshTyping()
		}
		return
	}
	switch r.Type {
	case "injected-expiry":
		var msg string
		if core.IsInjectedBackend(n.profile.Backend) && json.Unmarshal(r.Body, &msg) == nil {
			n.state.Buffer("Server").Append(msg)
			a.message(n.displayName() + " · " + msg)
		}
	case "injected-delay":
		var msg string
		if core.IsInjectedBackend(n.profile.Backend) && json.Unmarshal(r.Body, &msg) == nil {
			a.message(msg)
		}
	case "sync-state":
		var s injected.SyncState
		if core.IsInjectedBackend(n.profile.Backend) && json.Unmarshal(r.Body, &s) == nil && s.Label() != "" && a.injectedRoot(a.selected.n) == n {
			a.networkMessage(s.Label() + " · " + n.displayName())
		}
	case "injected-whois", "injected-error":
		server := serverOf(n.metadata[n.ids[r.BufferID]])
		if server == "" || !core.IsInjectedBackend(n.profile.Backend) {
			return
		}
		if r.Type == "injected-whois" {
			var who injected.Whois
			if json.Unmarshal(r.Body, &who) != nil {
				return
			}
			if n.whois == nil {
				n.whois = map[string]*irc.Roster{}
			}
			if n.whois[server] == nil {
				n.whois[server] = irc.NewRoster()
			}
			n.whois[server].RememberWhois(who.Nick, who.Info)
			for _, view := range []*webView{a.web, a.nativeView} {
				if view.hasLookups() {
					view.whoisInjected(n, server, who.Nick, who.Info)
				}
			}
			return
		}
		var problem injected.CommandError
		if json.Unmarshal(r.Body, &problem) != nil {
			return
		}
		a.message(n.metadata[n.ids[r.BufferID]].Local["server"] + " · " + problem.Message)
		if server == n.maskServer {
			n.masks.FailFor(n.state.Roster, problem.Target, problem.Message)
		}
		for name, b := range n.metadata {
			if problem.Target != "" && serverOf(b) == server && b.Local["type"] != "server" && n.state.Roster.Same(b.Local["channel"], problem.Target) {
				if _, parked := n.parkedQueries[b.ID]; !parked {
					n.state.Buffer(name).Append(problem.Message)
				}
				break
			}
		}

	case "typing":
		var t relay.Typing
		if name, ok := n.ids[r.BufferID]; ok && a.visual.ShowTyping && json.Unmarshal(r.Body, &t) == nil && t.Nick != "" {
			n.typingTracker().Set(name, t.Nick, t.State, time.Now())
			a.refreshTyping()
		}
	case "hotlist":
		if n.windows.Expire(time.Now()) > 0 {
			a.message("WeeChat history timed out. Select the affected buffer to retry.")
		}
		if n.profile.WeeChat.LocalReads && core.IsWeeChatBackend(n.profile.Backend) {
			return
		}
		var entries []struct {
			ID    relay.ID `json:"buffer_id"`
			Count []int    `json:"count"`
		}
		if json.Unmarshal(r.Body, &entries) == nil {
			locallyRead := map[string]bool{}
			for _, b := range n.state.Buffers {
				locallyRead[b.Name] = !core.IsWeeChatBackend(n.profile.Backend) && a.view(selection{n, b.Name}).LocallyRead && b.Unread == 0
			}
			unread, highlights := map[string]int{}, map[string]int{}
			for _, item := range entries {
				if target, ok := n.ids[item.ID]; ok && !locallyRead[target] {
					channel := core.IsWeeChatBackend(n.profile.Backend) && n.metadata[target].Local["type"] == "channel"
					unread[target], highlights[target] = relay.HotlistCounts(item.Count, channel)
					if b, parked := n.parkedQueries[item.ID]; parked && unread[target]+highlights[target] > 0 && !n.queryClosed(b) {
						a.restoreQuery(n, item.ID)
					}
					if highlights[target] > 0 {
						n.windows.Queue(item.ID, relay.HighlightWindow)
					}
				}
			}
			for _, b := range n.state.Buffers {
				if !locallyRead[b.Name] {
					if core.IsWeeChatBackend(n.profile.Backend) {
						id := n.remote[b.Name]
						if unread[b.Name] > 0 {
							n.windows.Queue(id, relay.UnreadWindow)
						}
						b.SetWeeChatHotlist(unread[b.Name], highlights[b.Name], n.windows.Deferred(id))
					} else {
						b.SetHotlist(unread[b.Name], highlights[b.Name])
					}
				}
			}
			for _, b := range n.state.Buffers {
				if b.Unread == 0 && len(b.Entries) > 0 && b.Entries[len(b.Entries)-1].At.After(b.ReadAt) {
					b.MarkRead(b.Entries[len(b.Entries)-1].At)
					a.saveRead(n, b)
				}
			}

		}

	case "buffers":
		var buffers []relay.Buffer
		if json.Unmarshal(r.Body, &buffers) == nil && buffers != nil {
			if r.RequestID == "snapshot" && core.IsWeeChatBackend(n.profile.Backend) {
				n.windows.Reset(n.relay, buffers)
				n.weeChatClock = ""
				a.chatCache = nil
				if n.profile.WeeChat.FollowClock {
					relay.RequestClock(n.relay)
				}
				seen := map[relay.ID]bool{}
				for _, b := range buffers {
					seen[b.ID] = true
				}
				for id := range n.ids {
					if !seen[id] {
						a.closeRelayBuffer(n, relay.Buffer{ID: id})
					}
				}
			}
			for _, b := range buffers {
				a.relayBuffer(n, b)
			}
		}
	case "buffer":
		var b relay.Buffer
		if json.Unmarshal(r.Body, &b) == nil {
			// Our own join undoes a close, and so does a confirmed leave,
			// so that the next join shows the channel.
			if b.Local["joined"] != "" {
				a.reopenClosedBuffer(n, b.Name)
			}
			if r.Event == "buffer_closed" {
				a.closeRelayBuffer(n, b)
			} else {
				if strings.HasPrefix(r.RequestID, "filters:") {
					name, ok := n.ids[b.ID]
					if !ok {
						return
					}
					n.state.Buffer(name).RefreshRelayFilter("relay:", b.Lines, func(line relay.Line) core.Entry {
						return relayEntryWithHighlights(line, false, n.ownNick(name), a.relayWords(n))
					})
					return
				}
				if r.Event == "buffer_cleared" {
					if name, ok := n.ids[b.ID]; ok {
						buf := n.state.Buffer(name)
						buf.Entries, buf.Lines = nil, nil
						buf.SetCounts(0, 0)
					}
				}
				if strings.HasPrefix(r.RequestID, "window:") && !n.profile.WeeChat.LocalReads {
					buf := n.state.Buffer(b.Name)
					if buf.NeedsRelayLines() && !buf.MergeHotlistLines(b.Lines, func(l relay.Line) core.Entry {
						return relayEntryWithHighlights(l, true, n.ownNick(b.Name), a.relayWords(n))
					}) {
						if n.loadingUnread == nil {
							n.loadingUnread = map[relay.ID]*core.Buffer{}
						}
						n.loadingUnread[b.ID] = nil
						a.message("WeeChat returned no visible history for " + b.Name + ". Select it again to retry.")
						return
					}
				}
				a.relayBuffer(n, b)
			}
		}
	case "line":
		var line relay.Line
		if json.Unmarshal(r.Body, &line) == nil {
			if target, ok := n.ids[r.BufferID]; ok {
				for _, view := range []*webView{a.web, a.nativeView} {
					if view.hasLookups() && core.IsWeeChatBackend(n.profile.Backend) && (r.Event == "" || r.Event == "buffer_line_added") {
						view.whoisRelay(n, serverOf(n.metadata[target]), line)
					}
				}
				if n.masks != nil && n.maskServer != "" && serverOf(n.metadata[target]) == n.maskServer && (r.Event == "" || r.Event == "buffer_line_added") {
					n.masks.Relay(n.state.Roster, line, core.IsInjectedBackend(n.profile.Backend))
				}
				if _, parked := n.parkedQueries[r.BufferID]; parked {
					if !line.Displayed || (r.Event != "" && r.Event != "buffer_line_added") {
						return
					}
					a.restoreQuery(n, r.BufferID)
				}
				entry := relayEntryWithHighlights(line, true, n.ownNick(target), a.relayWords(n))
				entry.Lock = relayLock(n, line)
				if core.IsWeeChatBackend(n.profile.Backend) {
					entry.SuppressAlert = n.profile.WeeChat.Silences(line)
				}
				// A new message from the other person brings back a closed chat.
				// It goes first, so the line can raise its alert.
				if core.IsWeeChatBackend(n.profile.Backend) && line.Displayed && (r.Event == "" || r.Event == "buffer_line_added") &&
					n.metadata[target].Local["type"] == "private" && slices.Contains(line.Tags, "notify_private") && !slices.Contains(line.Tags, "self_msg") {
					a.reopenClosedBuffer(n, target)
				}
				buf := n.state.Buffer(target)
				if !buf.ApplyRelayEdit(r.Event, line.Displayed, entry) && line.Displayed {
					buf.Add(entry)
				}
			}
		}
	}
	// Unknown parents and incomplete deltas need a fresh roster.
	if strings.HasPrefix(r.Event, "nicklist_") {
		if n.windows.Deferred(r.BufferID) {
			return
		}
		if name, ok := n.ids[r.BufferID]; ok {
			if g, known := n.groups[name]; known && g.ApplyNickEvent(r) {
				n.groups[name] = g
				n.applyGroup(name)
				return
			}
		}
		client := n.relay
		id := r.BufferID
		gen := n.generation
		if client != nil {
			go func() {
				response, e := relay.FetchPart(client, id, 0)
				if e == nil {
					a.post(func() {
						if name, bound := n.ids[id]; bound && n.generation == gen {
							if b, err := relay.MergePart(response, n.metadata[name]); err == nil {
								b.Lines = nil
								a.relayBuffer(n, b)
							}
							a.render()
						}
					})
				}
			}()
		}
	}
}

// ownNick is the nickname this connection really uses in a buffer. Injected and
// WeeChat report it per server; the profile nick (an Injected account name, for
// one) can differ and must not make other people's lines look like your own.
func (n *network) ownNick(buffer string) string {
	if m, ok := n.metadata[buffer]; ok && m.Local["nick"] != "" {
		return m.Local["nick"]
	}
	// Buffers without metadata of their own (the network's status window, for
	// one) use the nick the backend reports for its buffers, when they agree.
	shared := ""
	for _, m := range n.metadata {
		nick := m.Local["nick"]
		switch {
		case nick == "":
		case shared == "":
			shared = nick
		case shared != nick:
			return n.state.Nick
		}
	}
	if shared != "" {
		return shared
	}
	return n.state.Nick
}
func (a *app) relayBuffer(n *network, b relay.Buffer) {
	if n.profile.WeeChat.LocalReads && core.IsWeeChatBackend(n.profile.Backend) {
		b.LastRead = -1
	}
	if n.profile.Backend != "irkki" {
		a.usedNicks.note(n, serverOf(b), b.Local["nick"])
	}
	name := b.Name
	if name == "" {
		name = fmt.Sprintf("buffer-%d", b.ID)
	}
	if old := n.ids[b.ID]; old != "" && old != name && core.IsWeeChatBackend(n.profile.Backend) {
		delete(n.remote, old)
		delete(n.metadata, old)
		if g, ok := n.groups[old]; ok {
			delete(n.groups, old)
			n.groups[name] = g
		}
		before, after := n.state.Roster.Fold(old), n.state.Roster.Fold(name)
		n.state.Roster.ForgetRelayChannel(old)
		if at, ok := n.profile.ReadMarkers[before]; ok {
			delete(n.profile.ReadMarkers, before)
			n.profile.ReadMarkers[after] = at
		}
		if a.previous == (selection{n, old}) {
			a.previous.name = name
		}
		if v := n.views[before]; v != nil {
			delete(n.views, before)
			n.views[after] = v
		}
		n.state.Buffer(old).Name = name
		if _, ok := n.groups[name]; ok {
			n.applyGroup(name)
		}
		if a.selected == (selection{n, old}) {
			a.selected.name = name
		}
	}
	n.ids[b.ID] = name
	if n.scriptIDs != nil {
		n.scriptIDs.Store(b.ID, name)
	}
	n.remote[name] = b.ID
	n.rememberMetadata(b)
	if a.web != nil && b.Local["type"] == "private" {
		a.web.queryArrived(n, b)
	}
	if a.nativeView != nil && b.Local["type"] == "private" {
		a.nativeView.queryArrived(n, b)
	}
	if core.IsInjectedBackend(n.profile.Backend) && b.Local["type"] == "private" && !a.selectionExists(selection{n, name}) {
		// /buffers enumerates every historical correspondent, including chats
		// closed in other clients. Keep the binding for /query and live traffic.
		if n.parkedQueries == nil {
			n.parkedQueries = map[relay.ID]relay.Buffer{}
		}
		if prev, ok := n.parkedQueries[b.ID]; ok && b.Lines == nil {
			b.Lines = prev.Lines
		}
		n.parkedQueries[b.ID] = b
		a.showAwaitedQuery(n, name)
		return
	}
	if a.selected.n == n {
		a.updatePrompt()
	}
	buffer := n.state.Buffer(name)
	if core.IsInjectedBackend(n.profile.Backend) {
		buffer.Topic = b.Title
	}
	a.showAwaitedQuery(n, name)
	if b.Lines != nil {
		// Merge replay snapshots by remote line ID; retain existing unread state.
		var newest time.Time
		if len(buffer.Entries) > 0 {
			newest = buffer.Entries[len(buffer.Entries)-1].At
		}
		start := true
		for _, line := range b.Lines {
			if line.Displayed {
				afterMarker := b.LastRead >= 0 && line.ID > b.LastRead || b.LastRead < 0 && b.FirstUnread != nil && *b.FirstUnread && !n.profile.WeeChat.LocalReads
				entry := relayEntryWithHighlights(line, afterMarker, n.ownNick(name), a.relayWords(n))
				entry.Live = false
				entry.SuppressAlert = core.IsWeeChatBackend(n.profile.Backend)
				entry.Lock = relayLock(n, line)
				for _, tag := range line.Tags {
					if tag == "unread" && !(core.IsWeeChatBackend(n.profile.Backend) && n.profile.WeeChat.LocalReads) {
						entry.Unread = true
					}
				}
				// A snapshot that starts after everything held may have skipped lines.
				if buffer.Add(entry) && start && !newest.IsZero() && entry.At.After(newest) {
					buffer.Gap(entry.At)
				}
				start = false
			}
		}
	}
	if buffer.MarkRelayRead("relay:", b.LastRead) {
		a.saveRead(n, buffer)
	}
	if at := n.profile.ReadMarkers[n.state.Roster.Fold(name)]; at.After(buffer.ReadAt) {
		buffer.MarkRead(at)
	}
	if b.Root.ID != 0 || b.Root.Nicks != nil || b.Root.Groups != nil {
		n.groups[name] = b.Root
		n.applyGroup(name)
	}
}
func (n *network) applyGroup(name string) {
	core.SetRelayMembers(n.state.Roster, name, n.groups[name], core.IsWeeChatBackend(n.profile.Backend))
}

// attachHistory feeds a direct IRC network's chat lines to the on-disk log.
// WeeChat Relay and Injected keep their own history on the server.
func (n *network) attachHistory() {
	n.state.OnLine = nil
	if n.profile.Backend != "" && n.profile.Backend != "irc" {
		return
	}
	profileID, roster := n.profile.ID, n.state.Roster
	n.state.OnLine = func(buffer, msgID string, at time.Time, author, text string, highlight, action bool) {
		core.LogLine(profileID, roster, buffer, msgID, at, author, text, core.EventNone, highlight, action)
	}
}

func connectingText(name string) string { return "Connecting to " + name }

// announceConnected swaps the "Connecting to" note for "Connected to" once the
// network is up. It leaves the status bar alone if something else has taken it
// since, such as an error or a note about a different network.
func (a *app) announceConnected(n *network) {
	if a.statusBase == clean(connectingText(n.profile.Name)) {
		a.networkMessage("Connected to " + n.profile.Name)
	}
}

// statusText says where one network stands, for the status bar when you move to
// one of its buffers.
func (n *network) statusText() string {
	name := n.displayName()
	switch n.status {
	case "connected":
		return "Connected to " + name
	case "connecting":
		return connectingText(name)
	case "":
		return "Not connected to " + name
	}
	text := n.status + " · " + name
	if n.connectionError != "" {
		text += " · " + n.connectionError
	}
	return text
}
