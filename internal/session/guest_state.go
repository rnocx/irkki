package session

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
)

// Bounds on what a host can make a guest hold.
const (
	maxGuestNetworks = 256
	maxGuestBuffers  = 2048
	maxGuestName     = 128
	maxGuestTopic    = 1024
	maxGuestLine     = 16 << 10
)

// guestName cleans a name, topic or nickname from the host: nothing in one may
// break a line or control the screen.
func guestName(s string) string { return guestClean(s, maxGuestName) }

func guestClean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > limit {
		s = string([]rune(s)[:limit])
	}
	return s
}

// guestText cleans a line of a transcript, keeping IRC formatting codes.
func guestText(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t', '\u2028', '\u2029':
			return ' '
		case 0x02, 0x03, 0x04, 0x0f, 0x11, 0x16, 0x1d, 0x1e, 0x1f:
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if len(s) > maxGuestLine {
		s = strings.ToValidUTF8(s[:maxGuestLine], "")
	}
	return s
}

func cleanLines(lines []relayapi.Line) []relayapi.Line {
	for i := range lines {
		lines[i].Text = guestText(lines[i].Text)
	}
	return lines
}

// apply installs a new window from the host. Caller holds the lock.
func (g *guest) apply(state relayapi.Delivery) {
	// Deferred so that it runs on every way out.
	defer func() {
		if g.owner.m.OnRelayState != nil {
			g.owner.m.OnRelayState(g.owner)
		}
	}()
	n := g.owner
	// Cursors and buffer IDs mean something only within one run of the host's
	// listener.
	if n.guestEpoch != state.Epoch {
		n.guestEpoch, n.guestSeen, n.guestAlerts = state.Epoch, 0, false
		g.chats, g.index = map[uint64]*guestChat{}, nil
		// The new run's networks are made before the old ones are removed.
		for _, child := range n.m.Children(n) {
			n.keepSettings(child)
		}
		// Lines of the host's window from the run before would be taken for
		// this one's.
		if n.HasBuffer(HostWindow) {
			b := n.State.Buffer(HostWindow)
			b.Entries, b.Lines = nil, nil
			b.SetCounts(0, 0)
		}
	}
	prefix := n.ID + "/relay/" + guestName(state.Epoch) + "."
	// The host's own window belongs to the connection, not to a network of the
	// host's.
	var window *relayapi.Buffer
	for i := range state.Buffers {
		if state.Buffers[i].Host {
			row := state.Buffers[i]
			window = &row
		}
	}
	rows := slices.DeleteFunc(state.Buffers, func(b relayapi.Buffer) bool { return b.Host })

	if len(rows) > maxGuestBuffers {
		rows = rows[:maxGuestBuffers]
		if !g.manyBuffers {
			g.manyBuffers = true
			n.Notice("Server", fmt.Sprintf("The host shares more than %d buffers. The rest are left out.", maxGuestBuffers))
		}
	}

	nets := map[string]*Network{}
	placed := make([]*Network, len(rows))
	for i, b := range rows {
		id := prefix + fmt.Sprintf("%d.%d", b.Network, b.Group)
		child := nets[id]
		if child == nil && !n.m.dismissed[id] {
			if len(nets) < maxGuestNetworks {
				child = g.child(id, b)
				nets[id] = child
			} else if !g.manyNetworks {
				g.manyNetworks = true
				n.Notice("Server", fmt.Sprintf("The host shares more than %d networks. The rest are left out.", maxGuestNetworks))
			}
		}
		placed[i] = child
	}
	present := map[uint64]*Network{}
	for i, b := range rows {
		if placed[i] != nil {
			present[b.ID] = placed[i]
		}
	}
	for id, c := range g.chats {
		if c.net != n && present[id] != c.net {
			if c.name != "Server" {
				g.drop(c.net, c.name)
			}
			delete(g.chats, id)
			g.index = nil
		}
	}

	// Names already in use stay with their chats; new ones are told apart.
	taken := map[*Network]map[string]bool{}
	use := func(child *Network, name string) bool {
		if taken[child] == nil {
			taken[child] = map[string]bool{"server": true}
		}
		key := child.Fold(name)
		if taken[child][key] {
			return false
		}
		taken[child][key] = true
		return true
	}
	for i, b := range rows {
		if c := g.chats[b.ID]; c != nil && !b.Status && placed[i] == c.net && c.host == guestName(b.Name) {
			use(c.net, c.name)
		}
	}

	for _, child := range nets {
		if child != nil {
			child.UpstreamState = ""
		}
	}

	// Names are settled for every chat before any window is installed.
	type renaming struct {
		c    *guestChat
		name string
	}
	var renames []renaming
	added := map[*guestChat]bool{}
	for i, b := range rows {
		child := placed[i]
		if child == nil {
			continue
		}
		c := g.chats[b.ID]
		if b.Status {
			if c == nil {
				g.chats[b.ID] = &guestChat{net: child, name: "Server"}
			}
			continue
		}
		host := guestName(b.Name)
		if c != nil && c.host == host {
			continue
		}
		base := host
		if base == "" {
			base = "chat"
		}
		name := base
		for k := 2; !use(child, name); k++ {
			name = fmt.Sprintf("%s (%d)", base, k)
		}
		if c == nil {
			c = &guestChat{net: child, name: name}
			g.chats[b.ID], added[c] = c, true
		} else if c.name != name {
			renames = append(renames, renaming{c, name})
		}
		c.host = host
	}
	// Two chats can trade names in one update, so each first moves out of the
	// way. Otherwise one's view and draft would end up with the other.
	for i, r := range renames {
		g.rename(r.c, fmt.Sprintf("\x00%d", i))
	}
	for _, r := range renames {
		// A conversation opened here under that name gives way.
		r.c.net.removeBuffer(r.name)
		g.rename(r.c, r.name)
	}
	g.index = nil

	seenBefore := n.guestSeen
	for i, b := range rows {
		child := placed[i]
		if child == nil {
			continue
		}
		if nick := guestName(b.Nick); nick != "" {
			child.State.Nick = nick
		}
		c := g.chats[b.ID]
		if b.Status {
			// The topic of a server buffer is the host's connection state.
			child.UpstreamState = guestName(b.Topic)
		}
		replay, disjoint := state.Replay[b.ID]
		g.window(c, b, replay, disjoint, seenBefore)
		if !b.Status {
			delete(child.opened, child.Fold(c.name))
		}
		if added[c] && child.JoinFocus != "" && child.State.Roster.Same(child.JoinFocus, c.name) && n.m.OnOwnJoin != nil {
			// The frontend clears JoinFocus once it has switched.
			n.m.OnOwnJoin(child, c.name)
		}
	}

	g.prune(nets)
	g.hostWindow(window, state, seenBefore)
	for _, child := range nets {
		if child != nil {
			g.share(child)
		}
	}
	for _, b := range rows {
		n.guestSeen = max(n.guestSeen, lastCursor(b.Lines), lastCursor(state.Replay[b.ID]))
	}
	n.guestAlerts = true
	n.Status = "Connected · " + n.Label()
}

func lastCursor(lines []relayapi.Line) (newest uint64) {
	for _, l := range lines {
		newest = max(newest, l.Cursor)
	}
	return newest
}

// HostWindow names the buffer of the relay connection that shows the host's own
// Irkki window.
const HostWindow = "Irkki"

// IsHostWindow reports whether a buffer is the host's window. It goes by name,
// so it holds while the link is down and nothing typed there can act here.
func (n *Network) IsHostWindow(name string) bool {
	return n.Guest() && n.Parent == nil && strings.EqualFold(name, HostWindow)
}

// hostWindow installs the host's window, or removes it once the host stops
// sharing it.
func (g *guest) hostWindow(row *relayapi.Buffer, state relayapi.Delivery, seenBefore uint64) {
	n := g.owner
	for id, c := range g.chats {
		if c.net == n && (row == nil || id != row.ID) {
			delete(g.chats, id)
			g.index = nil
		}
	}
	if row == nil {
		if slices.ContainsFunc(n.State.Buffers, func(b *core.Buffer) bool { return b.Name == HostWindow }) {
			g.drop(n, HostWindow)
		}
		return
	}
	c := g.chats[row.ID]
	if c == nil {
		c = &guestChat{net: n, name: HostWindow, host: HostWindow}
		g.chats[row.ID] = c
		g.index = nil
	}
	replay, disjoint := state.Replay[row.ID]
	g.window(c, *row, replay, disjoint, seenBefore)
	n.guestSeen = max(n.guestSeen, lastCursor(row.Lines), lastCursor(replay))
}

// child finds or makes the network that shows one of the host's.
func (g *guest) child(id string, b relayapi.Buffer) *Network {
	n := g.owner
	server := guestName(b.Server)
	if server == "" {
		server = fmt.Sprintf("network %d", b.Network)
	}
	name := n.Label() + " / " + server
	child := n.m.Network(id)
	if child == nil {
		child = n.m.Add(core.Profile{ID: id, ParentID: n.ID, Name: name, Backend: guestBackend})
		child.Parent = n
		child.State.Buffer("Server")
		// A restarted host gets new networks here. What was muted or hidden
		// under the same name stays so.
		if kept, ok := n.guestKept[name]; ok {
			child.Profile.SetBufferSettings("", kept.settings)
			child.Hidden = kept.hidden
		}
		child.Notice("Server", "Connected to "+server+" through "+n.Label())
	}
	child.Profile.Name = name
	// What the host is asked by when it shares no chat to type in.
	child.hostRow, child.hostGroup = b.Network, uint64(b.Group)
	if child.guest != g {
		child.guest = g
		child.Client = &guestClient{client: g.client, net: child}
		child.Ready = true
		child.userOff = false
		child.hist = map[string]time.Time{}
		child.Status = "Connected · " + name
	}
	return child
}

// prune removes the networks and buffers the host no longer shares, including
// those left from an earlier connection.
func (g *guest) prune(nets map[string]*Network) {
	n := g.owner
	for _, child := range n.m.Children(n) {
		if !child.relayChild() {
			continue
		}
		keep := nets[child.ID] == child
		for _, b := range slices.Clone(child.State.Buffers) {
			if b.Name != "Server" && (!keep || child.chatFor(b.Name) == nil && !child.opened[child.Fold(b.Name)]) {
				g.drop(child, b.Name)
			}
		}
		if !keep {
			// One replaced by a network of the same name has been kept already.
			if !slices.ContainsFunc(slices.Collect(maps.Values(nets)), func(o *Network) bool { return o != nil && o.Profile.Name == child.Profile.Name }) {
				n.keepSettings(child)
			}
			n.m.Remove(child)
			// It shows again if the host shares it again.
			delete(n.m.dismissed, child.ID)
		}
	}
}

// keepSettings remembers what was set for a host network's buffers, for the
// one that next has its name.
func (n *Network) keepSettings(child *Network) {
	if n.guestKept == nil {
		n.guestKept = map[string]guestSettings{}
	}
	if len(n.guestKept) < maxGuestNetworks {
		n.guestKept[child.Profile.Name] = guestSettings{child.Profile.BufferSettingsFor(""), child.Hidden}
	}
}

// drop removes one buffer. The frontend is told first, while it still exists.
func (g *guest) drop(child *Network, name string) {
	if child.m.OnRelayClosing != nil {
		child.m.OnRelayClosing(child, name)
	}
	child.removeBuffer(name)
}

func (n *Network) removeBuffer(name string) {
	n.State.Buffers = slices.DeleteFunc(n.State.Buffers, func(b *core.Buffer) bool { return b.Name != "Server" && n.State.Roster.Same(b.Name, name) })
	n.State.Roster.ForgetRelayChannel(name)
}

func (g *guest) rename(c *guestChat, name string) {
	child, old := c.net, c.name
	child.State.Buffer(old).Name = name
	child.moveSettings(old, name)
	child.State.Roster.ForgetRelayChannel(old)
	c.name, c.last = name, relayapi.Buffer{}
	child.guest.index = nil
	if child.m.viewing == child && child.State.Roster.Same(child.m.viewingBuffer, old) {
		child.m.SetViewing(child, name)
	}
	if child.m.OnRelayRename != nil {
		child.m.OnRelayRename(child, old, name)
	}
}

// moveSettings keeps what was set for a chat with it when its name changes.
func (n *Network) moveSettings(old, name string) {
	r := n.State.Roster
	for _, flag := range []string{core.FlagMute, core.FlagHideEvents} {
		on := n.Profile.BufferFlag(r, old, flag)
		n.Profile.SetBufferFlag(r, old, flag, false)
		n.Profile.SetBufferFlag(r, name, flag, on)
	}
	hidden := n.Hidden[n.Fold(old)]
	delete(n.Hidden, n.Fold(old))
	if hidden {
		n.Hidden[n.Fold(name)] = true
	}
	for i, b := range n.Profile.BufferOrder {
		if r.Same(b, old) {
			n.Profile.BufferOrder[i] = name
		}
	}
}

// window installs the host's lines for one buffer. A server buffer can't be
// written to on the host.
func (g *guest) window(c *guestChat, b relayapi.Buffer, replay []relayapi.Line, disjoint bool, seenBefore uint64) {
	n, child, name := g.owner, c.net, c.name
	buf := child.State.Buffer(name)
	child.applySavedRead(buf)
	topic := guestClean(b.Topic, maxGuestTopic)
	if b.Status {
		topic = ""
	}
	// Someone typing changes no lines, so it mustn't rebuild them.
	before := c.last
	before.Typing = b.Typing
	if !disjoint && len(buf.Entries) > 0 && reflect.DeepEqual(before, b) {
		c.last.Typing = b.Typing
		// A gap holds the read position back for one window only.
		c.readTarget = b.ReadTarget
		return
	}
	membersChanged := !b.Status && !b.Private && (c.last.ID == 0 || !child.State.Roster.Has(name) || !slices.Equal(c.last.Members, b.Members))
	c.last = b
	c.binding, c.writable = b.Binding(), b.Target != 0
	buf.Topic = topic
	if membersChanged {
		members := make([]irc.Member, 0, len(b.Members))
		for _, m := range b.Members {
			members = append(members, irc.Member{Nick: guestName(m.Nick), Prefix: guestName(m.Prefix)})
		}
		child.State.Roster.ReplaceMembers(name, members)
	}

	b.Lines = cleanLines(slices.Clone(b.Lines))
	replay = cleanLines(slices.Clone(replay))
	merged := remote.Merge(buf, b, replay, disjoint, remote.Window{More: c.more, Expanded: c.expanded}, c.pending)
	entries := merged.Entries
	// The desktop writes its notices into whatever buffer is open, so every
	// buffer keeps them. A host too old to number its lines can't be told apart
	// from them.
	if !slices.ContainsFunc(b.Lines, func(l relayapi.Line) bool { return l.Cursor == 0 }) {
		entries = remote.KeepLocal(entries, buf.Entries)
		// Notices older than everything the host still shares would otherwise
		// pile up at the top.
		if i := slices.IndexFunc(entries, func(e core.Entry) bool { return e.RelayCursor != 0 }); merged.More && i > 0 {
			entries = entries[i:]
		}
	}
	c.more, c.expanded = merged.More, merged.Expanded
	c.readTarget = b.ReadTarget
	if merged.Gap {
		n.Notice("Server", "Relay gap in "+child.Label()+" · "+name+" · some live messages could not be recovered")
		c.readTarget = 0
	}
	// Lines that fell off the front count as dropped, so a view that follows
	// them keeps its place.
	if at := remote.OldestCursor(entries); at != 0 {
		was := slices.IndexFunc(buf.Entries, func(e core.Entry) bool { return e.RelayCursor == at })
		now := slices.IndexFunc(entries, func(e core.Entry) bool { return e.RelayCursor == at })
		if was > now {
			buf.Dropped += was - now
		}
	}
	// The first lines of a server buffer are history, not unread.
	history := b.Status && buf.ReadAt.IsZero() && len(entries) > 0
	buf.ReplaceRemoteWindow(entries)
	if history {
		buf.MarkRead(entries[len(entries)-1].At)
	}

	// The first window only sets the mark.
	if fresh, _ := remote.Fresh(b, replay, seenBefore); fresh != nil && n.guestAlerts && !child.Muted(name) && n.m.OnAlert != nil {
		if e := remote.Entry(*fresh, buf); e.Unread {
			n.m.OnAlert(child, name, e)
		}
	}
	if child.m.isViewed(child, name) && !child.m.ViewingHeld {
		child.MarkRead(name)
	}
}

// --- history and read state ---------------------------------------------------

// guestOlder fetches the lines before the oldest one held. Caller holds the
// lock.
func (n *Network) guestOlder(target string, before bool) {
	c := n.chatFor(target)
	if !before || c == nil || !c.more || c.pending || !n.Ready {
		return
	}
	b := n.State.Buffer(c.name)
	cursor := remote.OldestCursor(b.Entries)
	count := min(relayapi.HistoryPageSize, n.State.Limit()-len(b.Entries))
	if cursor == 0 || count <= 0 {
		return
	}
	key := n.Fold(c.name)
	n.hist[key] = time.Now()
	c.pending = true
	g, gen, binding, name := n.guest, n.Gen, c.binding, c.name
	go func() {
		page, err := g.client.Older(binding, cursor, count)
		n.m.Update(func() {
			c.pending = false
			if n.Gen != gen || n.guest != g {
				return
			}
			delete(n.hist, key)
			if n.chatFor(name) != c || c.binding != binding {
				return
			}
			if err != nil {
				c.failed = cursor
				n.Notice(name, "History: relay history unavailable")
				return
			}
			if remote.OldestCursor(b.Entries) != cursor || page.Before != cursor {
				return
			}
			entries := make([]core.Entry, 0, len(page.Lines)+len(b.Entries))
			for _, line := range cleanLines(page.Lines) {
				entries = append(entries, remote.Entry(line, b))
			}
			added := len(entries)
			entries = remote.KeepLocal(append(entries, b.Entries...), b.Entries)
			b.ReplaceRemoteWindow(entries)
			n.shift[key] += added
			c.more, c.expanded, c.failed = page.HasOlder, true, 0
		})
	}()
}

// guestRead tells the host how far the installed window has been read. Only
// that window's boundary is sent, and only when all of it has been seen.
func (n *Network) guestRead(b *core.Buffer) {
	c := n.chatFor(b.Name)
	if c == nil || !n.Ready || c.readTarget == 0 || c.sent == c.readTarget || b.Unread > 0 {
		return
	}
	if n.m.ViewingHeld && n.m.viewing == n && n.State.Roster.Same(n.m.viewingBuffer, b.Name) {
		return
	}
	if c.reading {
		c.queued = true
		return
	}
	g, gen, binding, target := n.guest, n.Gen, c.binding, c.readTarget
	c.reading, c.sent = true, target
	go func() {
		err := g.client.MarkRead(binding, target)
		n.m.Update(func() {
			if n.Gen != gen || n.guest != g {
				return
			}
			queued := c.queued
			c.reading, c.queued = false, false
			if n.chatFor(c.name) != c {
				return
			}
			if queued {
				n.guestRead(b)
			} else if err != nil && c.readTarget == target {
				n.Notice("Server", "Read marker for "+c.name+" was not synchronized")
			}
		})
	}()
}
