package session

import (
	"errors"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/remote"
)

var errNotConnected = errors.New("not connected")

// HistoryPending reports whether an older-lines request is in flight.
func (n *Network) HistoryPending(buffer string) bool {
	if n.relayS != nil && (n.relayS.windows.Deferred(n.WeeChatBufferID(buffer)) || n.relayS.loading[n.WeeChatBufferID(buffer)] != nil) {
		return true
	}
	_, ok := n.hist[n.Fold(buffer)]
	return ok
}

// TakeShift returns, and clears, how many lines history added above the
// first line that was on screen, so a frontend can keep its scroll position.
func (n *Network) TakeShift(buffer string) int {
	key := n.Fold(buffer)
	v := n.shift[key]
	delete(n.shift, key)
	return v
}

// CanLoadOlder reports whether scrolling to the top may fetch older lines.
func (n *Network) CanLoadOlder(buffer string) bool {
	if n.Profile.Backend == guestBackend {
		if c := n.chatFor(buffer); c != nil && c.failed != 0 && c.failed == remote.OldestCursor(n.State.Buffer(buffer).Entries) {
			return false
		}
	}
	return n.CanRequestOlder(buffer)
}

// CanRequestOlder reports whether asking for older lines can do anything. Unlike
// CanLoadOlder, it allows a request that failed to be tried again.
func (n *Network) CanRequestOlder(buffer string) bool {
	if n.Profile.Backend == guestBackend {
		c := n.chatFor(buffer)
		return n.Ready && c != nil && c.more && !c.pending && len(n.State.Buffer(buffer).Entries) < n.State.Limit()
	}
	if buffer == "Server" || n.Client == nil || !n.Ready {
		return false
	}
	if n.IRC != nil && !n.IRC.HasHistory() {
		return false
	}
	return len(n.State.Buffer(buffer).Entries) < n.State.Limit() && !n.noOlder[n.Fold(buffer)]
}

// RequestHistory asks the server for the latest lines of a buffer, or for the
// ones before the oldest line held when before is set.
func (n *Network) RequestHistory(target string, before bool) {
	// A guest pages its server buffers too.
	if n.Profile.Backend == guestBackend {
		n.guestOlder(target, before)
		return
	}
	if n.Closed.Has(n.State.Roster, target) || target == "Server" {
		return
	}
	key := n.Fold(target)
	if n.relayS != nil && core.IsWeeChatBackend(n.Profile.Backend) && n.HistoryPending(target) {
		return
	}
	if at, busy := n.hist[key]; busy && time.Since(at) < 15*time.Second {
		return
	}
	b := n.State.Buffer(target)
	if before && (len(b.Entries) >= n.State.Limit() || n.noOlder[key]) {
		return
	}
	gen := n.Gen
	n.before[key] = before
	finish := func(err error) {
		n.m.Update(func() {
			if n.Gen != gen {
				return
			}
			delete(n.hist, key)
			if err != nil {
				n.historyFailed(key)
				n.Notice(target, "History: "+err.Error())
			}
		})
	}
	switch {
	case n.relayS != nil:
		n.relayOlder(target, key, finish)
	case n.IRC != nil:
		c := n.IRC
		if !c.HasHistory() {
			return
		}
		mode, reference := "LATEST", "*"
		if before && len(b.Entries) > 0 {
			mode = "BEFORE"
			e := b.Entries[0]
			var err error
			if reference, err = c.HistoryReference(e.ID, e.At); err != nil {
				n.Notice(target, "History: "+err.Error())
				return
			}
		}
		n.hist[key] = time.Now()
		go func() { finish2(finish, c.History(target, mode, reference, 100)) }()
		// A silent server must not block later requests.
		n.m.After(15*time.Second, func() {
			if n.Gen == gen {
				delete(n.hist, key)
			}
		})
	}
}

// finish2 only reports failures: a success is acknowledged by the batch itself.
func finish2(finish func(error), err error) {
	if err != nil {
		finish(err)
	}
}

// historyBatch files an IRCv3 chathistory or playback batch.
func (n *Network) historyBatch(batch *irc.HistoryBatch) {
	roster := n.State.Roster
	if batch.Target != "" {
		delete(n.hist, roster.Fold(batch.Target))
	}
	// Playback batches can span channels and private chats; route and check
	// each conversation independently before creating a buffer.
	grouped := map[string][]irc.Message{}
	var order []string
	for _, m := range batch.Messages {
		if (m.Command != "PRIVMSG" && m.Command != "NOTICE") || len(m.Params) < 2 {
			continue
		}
		n.sawServerTime(m)
		target := m.Params[0]
		if roster.Same(target, n.State.Nick) {
			target = m.Nick()
		}
		if batch.Target != "" && !roster.Same(target, batch.Target) {
			// Rewritten only when needed: a line without a msgid is matched
			// with its live copy by its parameters.
			target = batch.Target
			m.Params = append([]string(nil), m.Params...)
			m.Params[0] = target
		}
		if target == "" || n.Closed.Has(roster, target) {
			continue
		}
		if len(n.m.Prefs.IgnoreRules) > 0 && !roster.Same(m.Nick(), n.State.Nick) && core.Ignored(roster, n.m.Prefs.IgnoreRules, m.Prefix) {
			continue
		}
		if _, ok := grouped[target]; !ok {
			order = append(order, target)
		}
		grouped[target] = append(grouped[target], m)
	}
	if batch.Target != "" && len(grouped) == 0 {
		// An empty replay still answers the question.
		n.recovered(batch.Target, nil, nil, false)
	}
	wasBefore := batch.Target != "" && n.before[roster.Fold(batch.Target)]
	if wasBefore && len(grouped) == 0 && !n.Closed.Has(roster, batch.Target) {
		n.noOlder[roster.Fold(batch.Target)] = true
	}
	for _, target := range order {
		delete(n.hist, roster.Fold(target))
		b := n.State.Buffer(target)
		n.applySavedRead(b)
		var first *core.Entry
		if len(b.Entries) > 0 {
			e := b.Entries[0]
			first = &e
		}
		// A copy of the buffer is only needed to tell recovered lines apart.
		var before []core.Entry
		if t := n.Recovery.Targets[roster.Fold(target)]; t != nil && t.Waiting {
			before = append(before, b.Entries...)
		}
		// Lines newer than the read position were missed, so they count as
		// unread; older ones asked for by scrolling up do not. A replay does
		// not raise desktop notifications.
		missed := !n.before[roster.Fold(target)] && !b.ReadAt.IsZero()
		alert := n.State.OnAlert
		n.State.OnAlert = nil
		for _, m := range grouped[target] {
			if n.play.Duplicate(n.State, target, m) {
				continue
			}
			n.State.Message(m, !missed)
		}
		n.State.OnAlert = alert
		n.recovered(target, before, b.Entries, batch.Kind != "znc.in/playback" && len(grouped[target]) >= 100)
		if first != nil {
			for i, e := range b.Entries {
				if e.ID == first.ID && e.At.Equal(first.At) && e.Text == first.Text {
					n.shift[roster.Fold(target)] += i
					if i == 0 && n.before[roster.Fold(target)] {
						n.noOlder[roster.Fold(target)] = true // nothing older came back
					}
					break
				}
			}
		}
		if n.m.isViewed(n, target) {
			n.MarkRead(target)
		}
	}
}

// --- read markers ---------------------------------------------------------

// applySavedRead brings a buffer up to the read position saved earlier, so
// replayed history does not light up as unread.
func (n *Network) applySavedRead(b *core.Buffer) {
	if at := n.read[n.Fold(b.Name)]; at.After(b.ReadAt) {
		b.MarkRead(at)
	}
}

// MarkRead marks everything in the buffer as read, remembers the position and
// tells the server. A buffer the user is not looking at stays unread.
func (n *Network) MarkRead(buffer string) {
	if n.relayS != nil {
		if _, waiting := n.relayS.loading[n.WeeChatBufferID(buffer)]; waiting || n.relayS.windows.Deferred(n.WeeChatBufferID(buffer)) {
			return
		}
	}
	b := n.State.Buffer(buffer)
	if len(b.Entries) == 0 {
		return
	}
	last := b.Entries[len(b.Entries)-1].At
	if b.Unread > 0 || b.Highlights > 0 || last.After(b.ReadAt) {
		b.MarkRead(last)
	}
	// Notices carry this computer's time, which may be ahead of a relay
	// host's. The position stays at the host's newest line, or its next lines
	// would arrive as read.
	if n.Guest() {
		for i := len(b.Entries) - 1; i >= 0; i-- {
			if b.Entries[i].RelayCursor != 0 {
				b.ReadAt = b.Entries[i].At
				break
			}
		}
	}
	n.noteRead(b)
}

// MarkHighlightsRead reads the buffer up to its newest highlighted line, for a
// view that lists every mention in one place. Later lines stay unread.
func (n *Network) MarkHighlightsRead(buffer string) {
	b := n.State.Buffer(buffer)
	if _, changed := b.MarkHighlightsRead(); changed {
		n.noteRead(b)
	}
}

func (n *Network) noteRead(b *core.Buffer) {
	key := n.Fold(b.Name)
	if b.ReadAt.After(n.read[key]) {
		n.read[key] = b.ReadAt
		n.saveLater()
	}
	n.syncRead(b)
}

// remoteRead applies a MARKREAD/READ another client of ours sent.
func (n *Network) remoteRead(m irc.Message) {
	if len(m.Params) < 2 || n.Closed.Has(n.State.Roster, m.Params[0]) {
		return
	}
	raw := strings.TrimPrefix(m.Params[1], "timestamp=")
	at, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return
	}
	b := n.State.Buffer(m.Params[0])
	// The server echoes our own marker. One that doesn't move the position must
	// not clear a later line with the same timestamp.
	if at.After(b.ReadAt) {
		b.MarkRead(at)
	}
	n.noteRead(b)
}

// syncRead writes the read boundary to the server, one write in flight per
// conversation, backing off after a failure.
func (n *Network) syncRead(b *core.Buffer) {
	if n.Profile.Backend == guestBackend {
		n.guestRead(b)
		return
	}
	if core.IsWeeChatBackend(n.Profile.Backend) && n.Profile.WeeChat.LocalReads {
		return
	}
	c := n.Client
	if c == nil || !n.Ready || c.ReadCommand() == "" || b.ReadAt.IsZero() || b.Name == "Server" {
		return
	}
	// A partial read must not clear lines the reader has not seen. The full
	// read goes out once they open the buffer.
	if w, ok := c.(interface{ readsWholeBuffer() bool }); ok && w.readsWholeBuffer() && b.Unread > 0 {
		return
	}
	key := n.Fold(b.Name)
	rs := n.syncs[key]
	if rs == nil {
		rs = &core.ReadSync{}
		n.syncs[key] = rs
	}
	at, gen := b.ReadAt, n.Gen
	if !rs.BeginBufferRead(gen, b, core.IsWeeChatBackend(n.Profile.Backend), time.Now()) {
		return
	}
	name := b.Name
	send := func() error { return c.ReadMarker(name, at) }
	if rc, ok := c.(*relayClient); ok && core.IsWeeChatBackend(n.Profile.Backend) && len(b.Entries) > 0 {
		if meta, bound := rc.buffer(name); bound {
			last := b.Entries[len(b.Entries)-1].ID
			send = func() error { return relay.ReadThrough(rc.session, meta.ID, at, last) }
		}
	}
	go func() {
		err := send()
		n.m.Update(func() {
			if n.Gen != gen || n.syncs[key] != rs {
				return
			}
			rs.Done(at, time.Now(), err)
			if err != nil && (core.IsWeeChatBackend(n.Profile.Backend) || core.IsInjectedBackend(n.Profile.Backend)) {
				n.Notice("Server", "Read marker for "+name+" was not synchronized: "+err.Error())
			}
			if err == nil {
				n.syncRead(b)
			}
		})
	}()
}

// --- persistence ------------------------------------------------------------

// saveLater writes layout, flags and read markers a moment from now, so a
// burst of changes costs one file write.
func (n *Network) saveLater() {
	// Nothing about a relay guest's buffers is written to the configuration.
	if !n.m.Persist || n.Profile.Backend == guestBackend {
		return
	}
	n.flags.dirty = true
	if n.flags.armed {
		return
	}
	n.flags.armed = true
	n.m.After(time.Second, func() {
		n.flags.armed = false
		n.flush()
	})
}

// flush writes pending layout changes now. Caller holds the lock.
func (n *Network) flush() {
	if !n.m.Persist || !n.flags.dirty {
		return
	}
	n.flags.dirty = false
	repo, err := core.DefaultRepository()
	if err != nil {
		return
	}
	id, network := n.saveKey()
	settings := core.BufferSettings{
		Order: n.AllBuffers(), Closed: n.Closed, Hidden: n.Hidden, Read: n.read,
		Muted: n.Profile.MutedBuffers, Quiet: n.Profile.QuietBuffers,
	}
	if err := repo.SaveBufferSettings(id, network, settings); err != nil {
		n.Notice("Server", "Layout and read positions were not saved: "+err.Error())
	}
}

// saveKey is where the network's layout lives in the shared profile file: the
// profile itself, or a child under its parent.
func (n *Network) saveKey() (profileID, networkID string) {
	switch {
	case n.relayChild():
		return n.Parent.ID, "relay:" + strings.TrimPrefix(n.ID, n.Parent.ID+"/relay/")
	case n.Parent != nil:
		return n.Parent.ID, n.Profile.NetworkID
	}
	return n.ID, ""
}

// SearchNets lists the networks whose chat Irkki logs. WeeChat Relay and
// Injected keep their own history on the server, so they stay out.
func (m *Manager) SearchNets() []core.SearchNet {
	var out []core.SearchNet
	for _, n := range m.Nets {
		if n.State == nil || (n.Profile.Backend != "" && n.Profile.Backend != "irc") || n.relayChild() {
			continue
		}
		out = append(out, core.SearchNet{ID: n.Profile.ID, Name: n.Profile.Name, Roster: n.State.Roster})
	}
	return out
}

var _ = relay.ID(0)
