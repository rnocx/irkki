package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/backend"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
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
	n.profile = p
	a.loadPlayback(n, p)
	n.znc.token = ""
	n.secret = password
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
	if n.state == nil {
		n.state = core.NewState(p.Nick)
	} else {
		n.state.Roster = irc.NewRoster()
	}
	n.state.HighlightWords = append([]string(nil), a.visual.HighlightKeywords...)
	n.state.OnAlert = func(buffer string, e core.Entry) { a.alert(n, buffer, e) }
	n.attachHistory()
	if p.Backend == "weechat" || core.IsInjectedBackend(p.Backend) {
		n.state.Roster.Apply(irc.Message{Command: "005", Params: []string{p.Nick, "PREFIX=(qaohv)~&@%+", "supported"}}, p.Nick)
	}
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
	if focus && !n.recovery.Active {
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
		if p.Backend == "weechat" || core.IsInjectedBackend(p.Backend) {
			cfg := relay.Config{URL: p.Address, Password: password, TOTP: totp, AllowPlain: p.DisableTLS, TLS: tlsConfig, DialContext: dial}
			client, e := backend.Connect(ctx, p.Backend, cfg)
			if e != nil {
				a.postEvent(func() {
					if generation != n.generation {
						return
					}
					var auth *relay.AuthError
					if errors.As(e, &auth) && auth.TOTP {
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
func (a *app) relayEvent(n *network, r relay.Response) {
	if core.DebugOn() {
		name, known := n.ids[r.BufferID]
		core.Debugf("relay %s/%s buffer=%d name=%q known=%t selected=%q", r.Type, r.Event, r.BufferID, name, known, a.selected.name)
	}
	switch r.Type {
	case "typing":
		var t relay.Typing
		if name, ok := n.ids[r.BufferID]; ok && a.visual.ShowTyping && json.Unmarshal(r.Body, &t) == nil && t.Nick != "" {
			n.typingTracker().Set(name, t.Nick, t.State, time.Now())
			a.refreshTyping()
		}
	case "hotlist":
		var entries []struct {
			ID    relay.ID `json:"buffer_id"`
			Count []int    `json:"count"`
		}
		if json.Unmarshal(r.Body, &entries) == nil {
			locallyRead := map[string]bool{}
			for _, b := range n.state.Buffers {
				locallyRead[b.Name] = a.view(selection{n, b.Name}).LocallyRead && b.Unread == 0
			}
			unread, highlights := map[string]int{}, map[string]int{}
			for _, item := range entries {
				if target, ok := n.ids[item.ID]; ok && !locallyRead[target] {
					for _, count := range item.Count {
						unread[target] += max(0, count)
					}
					if len(item.Count) > 3 {
						highlights[target] = max(0, item.Count[3])
					}
				}
			}
			for _, b := range n.state.Buffers {
				if !locallyRead[b.Name] {
					b.SetHotlist(unread[b.Name], highlights[b.Name])
				}
			}
			for _, b := range n.state.Buffers {
				if b.Unread == 0 && len(b.Entries) > 0 {
					b.MarkRead(b.Entries[len(b.Entries)-1].At)
					a.saveRead(n, b)
				}
			}

		}

	case "buffers":
		var buffers []relay.Buffer
		if json.Unmarshal(r.Body, &buffers) == nil {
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
				name := n.ids[b.ID]
				if b.Local["left"] != "" {
					a.reopenClosedBuffer(n, name)
				}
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
				if a.selected.n == n && a.selected.name == name {
					a.selected.name = "Server"
				}
			} else {
				a.relayBuffer(n, b)
			}
		}
	case "line":
		var line relay.Line
		if json.Unmarshal(r.Body, &line) == nil && line.Displayed {
			if target, ok := n.ids[r.BufferID]; ok {
				entry := relayEntryWithHighlights(line, true, n.ownNick(target), a.visual.HighlightKeywords)
				entry.Lock = relayLock(n, line)
				n.state.Buffer(target).Add(entry)
			}
		}
	}
	// Nicklist deltas are initially refreshed from the authoritative buffer
	// snapshot, avoiding assumptions about group IDs or partial nick objects.
	if strings.HasPrefix(r.Event, "nicklist_") {
		client := n.relay
		id := r.BufferID
		gen := n.generation
		if client != nil {
			go func() {
				response, e := client.Fetch(id, 0)
				if e == nil {
					a.post(func() {
						if n.generation == gen {
							var b relay.Buffer
							if json.Unmarshal(response.Body, &b) == nil {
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
	name := b.Name
	if name == "" {
		name = fmt.Sprintf("buffer-%d", b.ID)
	}
	n.ids[b.ID] = name
	if n.scriptIDs != nil {
		n.scriptIDs.Store(b.ID, name)
	}
	n.remote[name] = b.ID
	n.rememberMetadata(b)
	if a.selected.n == n {
		a.updatePrompt()
	}
	buffer := n.state.Buffer(name)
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
				entry := relayEntryWithHighlights(line, false, n.ownNick(name), a.visual.HighlightKeywords)
				entry.Lock = relayLock(n, line)
				entry.Unread = b.LastRead >= 0 && line.ID > b.LastRead
				for _, tag := range line.Tags {
					if tag == "unread" {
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
	if b.LastRead >= 0 {
		for _, entry := range buffer.Entries {
			if entry.ID == "relay:"+b.LastRead.String() {
				buffer.MarkRead(entry.At)
				a.saveRead(n, buffer)
				break
			}
		}
	}
	if at := n.profile.ReadMarkers[n.state.Roster.Fold(name)]; at.After(buffer.ReadAt) {
		buffer.MarkRead(at)
	}
	if b.Root.ID != 0 || len(b.Root.Nicks) > 0 || len(b.Root.Groups) > 0 {
		n.groups[name] = b.Root
	}
	var members []irc.Member
	var walk func(relay.Group)
	walk = func(group relay.Group) {
		for _, nick := range group.Nicks {
			if nick.Visible {
				members = append(members, irc.Member{Nick: nick.Name, Prefix: nick.Prefix})
			}
		}
		for _, child := range group.Groups {
			walk(child)
		}
	}
	walk(n.groups[name])
	n.state.Roster.ReplaceMembers(name, members)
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
