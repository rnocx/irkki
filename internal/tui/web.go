//go:build !noweb

package tui

import (
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/history"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

// Assign each retained entry once on the UI loop. The cursor survives
// trimming, time collisions and a restarted web view.
var relayLineSequence atomic.Uint64

// Only the UI loop touches these maps. Object identity survives renames,
// while a replacement buffer with the same name gets a fresh ID.
type webView struct {
	// otr is set only on a relay view whose listener shares OTR conversations.
	otr bool
	// chats shares every open private chat with relay guests.
	chats bool
	// status shares each network's server buffer with relay guests.
	status bool
	*webbridge.Feed
	typing       bool
	palette      appearance.Palette
	store        func() *history.Store
	app          *app
	lookups      map[*webLookup]bool
	targets      map[*core.Buffer]webTarget
	closers      map[*core.Buffer]webTarget // for buffers with no write target
	hostRow      uint64                     // the Irkki window's network
	routes       map[*network]webRoute
	reads        map[*core.Buffer]webRead
	queries      map[*core.Buffer]webQuery
	queryWaiters map[chan struct{}]webQuery
	previous     []webbridge.Network
	next         uint64
	groups       map[bufferGroup]uint64
	networks     map[*network]uint64
	buffers      map[*core.Buffer]uint64
}

// startWebView runs on the UI loop. No view is allocated at normal startup.
func (a *app) startWebView() webbridge.Session {
	if a.web == nil {
		a.web = a.newWebView()
		a.publishWebView()
	}
	return a.web
}

func (a *app) stopWebView() {
	if a.browser.server.Running() {
		return
	}
	if a.web != nil {
		a.web.Close()
		a.web = nil
	}
}

func (v *webView) id(previous uint64) uint64 {
	if previous != 0 {
		return previous
	}
	v.next++
	return v.next
}

func (a *app) publishWebView() {
	if a.nativeView != nil {
		a.nativeView.publish()
	}
	if a.web != nil {
		a.web.publish()
	}
}

// Separate views scope private approvals and pending queries to each listener.
func (a *app) newWebView() *webView {
	return &webView{Feed: webbridge.NewFeed(), app: a, store: core.History, queries: make(map[*core.Buffer]webQuery)}
}
func (v *webView) active() bool { return v.app.web == v || v.app.nativeView == v }
func (v *webView) publish() {
	a := v.app
	v.typing = false
	now := time.Now()
	previousLines := make(map[uint64][]webbridge.Line, len(v.buffers))
	for _, n := range v.previous {
		for _, b := range n.Buffers {
			previousLines[b.ID] = b.Lines
		}
	}
	groups := make(map[bufferGroup]uint64)
	routes := make(map[*network]webRoute)
	reads := make(map[*core.Buffer]webRead)
	queries := make(map[*core.Buffer]webQuery)
	targets := make(map[*core.Buffer]webTarget)
	closers := make(map[*core.Buffer]webTarget)
	networks := make(map[*network]uint64)
	buffers := make(map[*core.Buffer]uint64)
	result := make([]webbridge.Network, 0, len(a.networks))
	for _, n := range a.networks {
		if n.profile.Backend == "irkki" || n.state == nil || n == a.mentions || n == a.scriptsNet || n == a.windowsNet {
			continue
		}
		row := webbridge.Network{ProfileID: n.profile.ID, ID: v.id(v.networks[n]), Name: n.displayName(), Connected: n.status == "connected"}
		networks[n] = row.ID
		if webDirect(n) {
			route := v.routes[n]
			if route.id == 0 || route.generation != n.generation {
				route = webRoute{v.id(0), n.generation}
			}
			routes[n] = route
			row.JoinTarget = route.id
			row.CanQuery = true
		}
		if n.grouped() && n.relay != nil && row.Connected {
			row.CanQuery = true
		}
		for _, b := range n.offlineBuffers {
			if id := v.buffers[b]; id != 0 {
				buffers[b] = id
			}
		}
		for _, b := range n.sidebarBuffers() {
			if n.closed.Has(n.state.Roster, b.Name) {
				continue
			}
			// Retain identity while relay metadata is being rebuilt on reconnect.
			if id := v.buffers[b]; id != 0 {
				buffers[b] = id
			}
			server := ""
			if !webDirect(n) {
				server = serverOf(n.metadata[b.Name])
			}
			nick := n.metadata[b.Name].Local["nick"]
			if webDirect(n) {
				nick = n.state.Nick
			}
			a.usedNicks.note(n, server, nick)
			v.shareChat(n, b)
			private := v.private(n, b)
			if private {
				queries[b] = v.queries[b]
			}
			status := !private && v.status && webStatus(n, b)
			if !private && !status && !webChannel(n, b) {
				continue
			}
			item := webbridge.Buffer{
				ID: v.id(v.buffers[b]), Name: n.bufferPath(b.Name), Topic: b.Topic,
				Unread: b.Unread, Highlights: b.Highlights, ReadAt: b.ReadAt,
			}
			buffers[b] = item.ID
			item.Private, item.Status = private, status
			item.Label = n.bufferLabel(b.Name)
			item.Muted = n.profile.BufferFlag(n.state.Roster, b.Name, core.FlagMute)
			if meta := n.metadata[b.Name]; n.grouped() && serverOf(meta) != "" {
				key := bufferGroup{n, serverOf(meta)}
				if groups[key] == 0 {
					groups[key] = v.id(v.groups[key])
				}
				item.Group = groups[key]
				item.Server = meta.Local["server"]
				if item.Server == "" {
					item.Server = n.displayName()
				}
			}
			if cursor, ok := webTail(n, b); ok && !status && (v != a.nativeView || webVisibleLine(cursor.last)) {
				previous := v.reads[b]
				if previous.cursor == cursor {
					item.ReadTarget = previous.id
				} else {
					item.ReadTarget = v.id(0)
				}
				reads[b] = webRead{item.ReadTarget, cursor}
			}
			if n.typing != nil && a.visual.ShowTyping && row.Connected {
				item.Typing = core.TypingText(n.typing.Who(b.Name, now))
				if item.Typing != "" {
					v.typing = true
					a.typingWatch.Store(true)
				}
			}
			if !status {
				item.Members = webMembers(n, b)
			}
			if binding, ok := v.webBinding(n, b, item.Members); ok && !status {
				previous := v.targets[b]
				if previous.binding == binding {
					item.Target = previous.id
				} else {
					item.Target = v.id(0)
				}
				item.OwnNick = binding.nick
				if !private && webDirect(n) && !n.grouped() && n.profile.ID != "" && n.profile.Bouncer == "" {
					item.HistoryProfile, item.HistoryKey = n.profile.ID, n.state.Roster.Fold(b.Name)
					item.HasSaved = true
				}
				targets[b] = webTarget{binding: binding, id: item.Target}
			}
			if a.nativeView == v && !status && item.Target == 0 && row.Connected {
				target := webTarget{binding: closeBinding(n, b), id: v.closers[b].id}
				if v.closers[b].binding != target.binding {
					target.id = v.id(0)
				}
				item.Close, closers[b] = target.id, target
			}
			if a.nativeView == v {
				for i := max(0, len(b.Entries)-webbridge.MaxLines); i < len(b.Entries); i++ {
					if b.Entries[i].RelayCursor == 0 {
						b.Entries[i].RelayCursor = relayLineSequence.Add(1)
					}
				}
			}
			entries := b.Entries
			if private {
				entries = queries[b].visible(entries)
				if peer := queries[b].peerName(); a.nativeView == v && secretChat(peer) {
					entries = fromService(entries, peer)
				}
				item.Topic = ""
				item.Unread, item.Highlights = 0, 0
				for _, e := range entries {
					if e.Unread {
						item.Unread++
						if e.Highlight {
							item.Highlights++
						}
					}
				}
				if item.Unread == 0 {
					item.ReadTarget = 0
					delete(reads, b)
				}
			}
			if status {
				item.OwnNick = n.ownNick(b.Name)
				item.Topic = ""
				if !row.Connected {
					item.Topic = n.status
				}
				item.Unread, item.Highlights = 0, 0
				// WeeChat loads a buffer's history only when something asks.
				if id := n.remote[b.Name]; n.windows.Deferred(id) {
					n.windows.Queue(id, relay.UnreadWindow)
				}
			}
			if q := queries[b]; private && q.remote != 0 && q.history {
				// Lines that arrived before now are history, which guests don't
				// alert for.
				entries = slices.Clone(entries)
				for i := range entries {
					entries[i].Playback = entries[i].Playback || !entries[i].Live
				}
			}
			if status {
				entries = a.usedNicks.withoutOwn(n, server, entries)
			}
			item.Lines = webLines(entries, previousLines[item.ID], status, v.chats)
			// WeeChat and Injected don't highlight private messages, and the
			// guest alerts on highlights.
			if q := queries[b]; private && a.nativeView == v && q.remote != 0 {
				for i := range item.Lines {
					if fromPeer(item.Lines[i].Text, q.peer) {
						item.Lines[i].Highlight = true
					}
				}
			}
			row.Buffers = append(row.Buffers, item)
		}
		result = append(result, row)
	}
	if a.nativeView == v && a.consoleShown() {
		result = append(result, v.hostWindow(buffers, previousLines))
	}
	v.groups = groups
	if v.hostRow != 0 {
		networks[a.consoleNet] = v.hostRow
	}
	v.routes, v.reads, v.queries = routes, reads, queries
	v.networks, v.buffers, v.targets, v.closers = networks, buffers, targets, closers
	if v.palette != a.palette || v.previous == nil || !slices.EqualFunc(v.previous, result, sameWebNetwork) {
		v.previous = result
		v.palette = a.palette
		v.PublishTheme(result, a.palette)
	}
}

// hostWindow publishes the Irkki window as a server buffer of its own. The
// relay decides which guests may see it, and the browser never does.
func (v *webView) hostWindow(buffers map[*core.Buffer]uint64, previous map[uint64][]webbridge.Line) webbridge.Network {
	a := v.app
	b := a.consoleNet.state.Buffer(consoleName)
	buffers[b] = v.id(v.buffers[b])
	for i := max(0, len(b.Entries)-webbridge.MaxLines); i < len(b.Entries); i++ {
		if b.Entries[i].RelayCursor == 0 {
			b.Entries[i].RelayCursor = relayLineSequence.Add(1)
		}
	}
	id := v.id(v.networks[a.consoleNet])
	v.hostRow = id
	return webbridge.Network{ID: id, Name: consoleName, Connected: true, Buffers: []webbridge.Buffer{{
		ID: buffers[b], Name: consoleName, Label: consoleName, Server: consoleName, Status: true, Host: true,
		Lines: webLines(b.Entries, previous[buffers[b]], true, false),
	}}}
}

// Recognize the direct/Injected "nick sets mode" and WeeChat
// "Mode #channel [+v nick] by operator" forms. Drop the whole event when
// it sets a key, even when combined with other modes in a single change.
var webModeFlags = regexp.MustCompile(`(?i)^(?:\S+\s+sets\s+mode\s+|mode\s+\S+\s+)?\[?([+-][a-z+-]+)(?:[\s\]]|$)`)

var webKeyMode = regexp.MustCompile(`(?i)(?:^|[\s\[])[+-][a-z+-]*k`)

func webVisibleLine(e core.Entry) bool {
	if e.MOTD {
		return false
	}
	if e.Kind != core.EventMode {
		return true
	}
	body := core.EventBody(strings.TrimSpace(appearance.Plain(e.Text)))
	return webModeFlags.MatchString(body) && !webKeyMode.MatchString(body)
}

// Reuse unchanged transcripts across renders. Published slices belong to
// readers too, so allocate a new backing array at the first changed line.
// A status window holds only the lines the server sent. Their unread state is
// fixed, so that reading on the host doesn't resend the window to guests.
func webLines(entries []core.Entry, previous []webbridge.Line, status, personal bool) []webbridge.Line {
	entries = entries[max(0, len(entries)-webbridge.MaxLines):]
	var lines []webbridge.Line
	matched := 0
	for _, e := range entries {
		if status {
			if !e.Upstream || e.Personal && !personal || protectedLine(e) {
				continue
			}
			e.Unread, e.Highlight = true, false
		}
		if !webVisibleLine(e) && !(status && e.MOTD) {
			continue
		}
		line := webbridge.Line{Cursor: e.RelayCursor, Membership: e.Kind.Hideable(), At: e.At, Text: e.Text, Lock: string(e.Lock), Playback: e.Playback, Highlight: e.Highlight, Unread: e.Unread, MOTD: e.MOTD}
		if e.Kind == core.EventMode {
			line.Mode = true
			line.Text = core.EventBody(strings.TrimSpace(appearance.Plain(e.Text)))
		}
		if lines == nil {
			if matched < len(previous) && previous[matched] == line {
				matched++
				continue
			}
			lines = make([]webbridge.Line, matched, len(entries))
			copy(lines, previous[:matched])
		}
		lines = append(lines, line)
	}
	if lines == nil {
		if matched == 0 {
			return nil
		}
		return previous[:matched:matched]
	}
	return lines
}

func sameWebNetwork(a, b webbridge.Network) bool {
	if a.ProfileID != b.ProfileID || a.JoinTarget != b.JoinTarget || a.CanQuery != b.CanQuery || a.ID != b.ID || a.Name != b.Name || a.Connected != b.Connected {
		return false
	}
	return slices.EqualFunc(a.Buffers, b.Buffers, func(x, y webbridge.Buffer) bool {
		return x.Typing == y.Typing && x.Group == y.Group && x.HistoryProfile == y.HistoryProfile && x.HistoryKey == y.HistoryKey &&
			x.OwnNick == y.OwnNick && x.Label == y.Label && x.Server == y.Server && x.Muted == y.Muted &&
			x.Private == y.Private && x.Status == y.Status && x.Host == y.Host && x.ReadTarget == y.ReadTarget && x.ID == y.ID && x.Target == y.Target && x.Close == y.Close && x.Name == y.Name && x.Topic == y.Topic &&
			x.Unread == y.Unread && x.Highlights == y.Highlights && x.ReadAt == y.ReadAt &&
			slices.Equal(x.Lines, y.Lines) && slices.Equal(x.Members, y.Members)
	})
}

// webStatus picks the one buffer per IRC network that holds what its server
// said. Bouncer control logins and a relay client's own buffers don't count.
func webStatus(n *network, b *core.Buffer) bool {
	if !n.grouped() {
		return (n.profile.Backend == "" || n.profile.Backend == "irc") && b.Name == "Server" &&
			(n.profile.Bouncer == "" || n.profile.NetworkID != "")
	}
	meta, ok := n.metadata[b.Name]
	if !ok || meta.Hidden || meta.Local["type"] != "server" || serverOf(meta) == "" {
		return false
	}
	return !core.IsWeeChatBackend(n.profile.Backend) || meta.Local["plugin"] == "irc"
}

// Only explicitly identified channels may pass through the relay adapter.
func webChannel(n *network, b *core.Buffer) bool {
	if n.grouped() {
		meta, ok := n.metadata[b.Name]
		if !ok || meta.Hidden || meta.Local["type"] != "channel" || meta.Local["left"] == "1" {
			return false
		}
		if core.IsWeeChatBackend(n.profile.Backend) && meta.Local["plugin"] != "irc" {
			return false
		}
	} else if !(selection{n, b.Name}).isChannel() {
		return false
	}
	for _, e := range b.Entries {
		if e.Lock != otr.LockNone {
			return false
		}
	}
	return true
}
