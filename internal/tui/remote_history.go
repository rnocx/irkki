package tui

import (
	"fmt"
	"slices"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

type remoteWindow struct {
	writable         bool
	reading, queued  bool
	more, expanded   bool
	readTarget, sent uint64
}

func remoteEntry(line relayapi.Line, b *core.Buffer) core.Entry {
	e := core.Entry{RelayCursor: line.Cursor, At: line.At, Text: line.Text, Unread: line.Unread && line.At.After(b.ReadAt), Highlight: line.Highlight, Playback: line.Playback, SuppressAlert: true, MOTD: line.MOTD}
	// Only known states are shown. Text never earns a padlock.
	switch lock := otr.Lock(line.Lock); lock {
	case otr.LockVerified, otr.LockUnverified, otr.LockPlain:
		e.Lock = lock
	}
	if line.Cursor != 0 {
		e.ID = fmt.Sprintf("irkki:%d", line.Cursor)
	}
	if line.Mode {
		e.Kind = core.EventMode
	} else if line.Membership {
		e.Kind = core.EventJoin
	}
	return e
}

// The guest's own lines in a status buffer, such as command replies, have no
// cursor. A new window from the host must not erase them.
// A full sign-in report from the host is just over a hundred lines.
const maxLocalLines = 300

// keepLocal carries local lines into a new window, each between the host lines
// it was between before. The two machines' clocks can differ, and buffers sort
// by time, so a local line takes its neighbor's time when its own would move it.
func keepLocal(window, old []core.Entry) []core.Entry {
	// The cursors of the host lines around a local line, zero if there is none.
	type local struct {
		entry         core.Entry
		before, after uint64
	}
	var locals []local
	var last uint64
	waiting := 0
	for _, e := range old {
		if e.RelayCursor == 0 {
			locals = append(locals, local{entry: e, before: last})
			continue
		}
		last = e.RelayCursor
		for ; waiting < len(locals); waiting++ {
			locals[waiting].after = last
		}
	}
	if len(locals) == 0 {
		return window
	}
	locals = locals[max(0, len(locals)-maxLocalLines):]
	hosted := slices.DeleteFunc(slices.Clone(window), func(e core.Entry) bool { return e.RelayCursor == 0 })
	merged := make([]core.Entry, 0, len(hosted)+len(locals))
	next := 0
	for _, l := range locals {
		// Place it right after the line it followed. That line can have left the
		// window, so fall back to the line after, then to cursor and time.
		at := func(cursor uint64) int {
			if cursor == 0 {
				return -1
			}
			return slices.IndexFunc(hosted, func(h core.Entry) bool { return h.RelayCursor == cursor })
		}
		pos := len(hosted)
		if i := at(l.before); i >= 0 {
			pos = i + 1
		} else if i := at(l.after); i >= 0 {
			pos = i
		} else if i := slices.IndexFunc(hosted, func(h core.Entry) bool {
			if l.before != 0 {
				return h.RelayCursor > l.before
			}
			if l.after != 0 {
				return h.RelayCursor >= l.after
			}
			return h.At.After(l.entry.At)
		}); i >= 0 {
			pos = i
		}
		if pos = max(pos, next); pos > next {
			merged = append(merged, hosted[next:pos]...)
			next = pos
		}
		e := l.entry
		if len(merged) > 0 {
			if at := merged[len(merged)-1].At; e.At.Before(at) || next < len(hosted) && !e.At.Before(hosted[next].At) {
				e.At = at
			}
		} else if next < len(hosted) && !e.At.Before(hosted[next].At) {
			e.At = hosted[next].At.Add(-time.Nanosecond)
		}
		merged = append(merged, e)
	}
	return append(merged, hosted[next:]...)
}

// appendReply adds a command reply at the end, even when the host's clock is
// ahead of this one.
func appendReply(b *core.Buffer, text string) {
	at := time.Now()
	if n := len(b.Entries); n > 0 && b.Entries[n-1].At.After(at) {
		at = b.Entries[n-1].At
	}
	b.Add(core.Entry{Text: text, At: at, Unread: true})
}

// oldestCursor is where paging continues from, past any local lines.
func oldestCursor(entries []core.Entry) uint64 {
	for _, e := range entries {
		if e.RelayCursor != 0 {
			return e.RelayCursor
		}
	}
	return 0
}

func (a *app) remoteScrollTop() {
	n, name := a.selected.n, a.selected.name
	if n == nil || n.profile.Backend != "irkki" || n.relay == nil || !n.remoteWindows[n.remote[name]].more || n.historyPending[n.state.Roster.Fold(name)] {
		return
	}
	if len(n.state.Buffer(name).Entries) < n.state.Limit() {
		a.older()
	}
}

type remoteReader interface {
	Older(relay.ID, uint64, int) (relayapi.HistoryPage, error)
}

func (a *app) loadRemotePage(n *network, b *core.Buffer, key string) {
	reader, ok := n.relay.(remoteReader)
	id := n.remote[b.Name]
	if !ok || id == 0 {
		a.message("Select a connected Irkki channel")
		return
	}
	before := oldestCursor(b.Entries)
	if !n.remoteWindows[id].more || before == 0 {
		a.message("No older messages available from this relay")
		return
	}
	anchor := entryKey(b.Entries[0])
	generation := n.generation
	name := b.Name
	count := min(relayapi.HistoryPageSize, n.state.Limit()-len(b.Entries))
	if count <= 0 {
		return
	}
	n.historyPending[key] = true
	go func() {
		page, err := reader.Older(id, before, count)
		a.post(func() {
			if generation != n.generation {
				return
			}
			delete(n.historyPending, key)
			if n.remote[name] != id || n.ids[id] != name || !slices.Contains(n.state.Buffers, b) {
				return
			}
			selected := a.selected == (selection{n, name})
			if err != nil {
				if selected {
					a.message("Relay history unavailable · retry with /history")
				}
				return
			}
			if oldestCursor(b.Entries) != before || page.Before != before {
				return
			}
			entries := make([]core.Entry, 0, len(page.Lines)+len(b.Entries))
			for _, line := range page.Lines {
				entries = append(entries, remoteEntry(line, b))
			}
			entries = append(entries, b.Entries...)
			if n.isRelayStatus(name) {
				entries = keepLocal(entries, b.Entries)
			}
			b.ReplaceRemoteWindow(entries)
			window := n.remoteWindows[id]
			window.more, window.expanded = page.HasOlder, true
			n.remoteWindows[id] = window
			a.chatCache = nil
			if selected {
				v := a.view(a.selected)
				if v.Hold {
					v.Row, v.Column = a.chat.GetScrollOffset()
					v.Row += a.historyShift(b, anchor)
					a.rendered = selection{}
				}
			}
			a.render()
		})
	}()
}
