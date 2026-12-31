package remote

import (
	"fmt"
	"slices"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relayapi"
)

// Entry turns a line from the host into one for the transcript of b.
func Entry(line relayapi.Line, b *core.Buffer) core.Entry {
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

// KeepLocal carries local lines into a new window, each between the host lines
// it was between before. The two machines' clocks can differ, and buffers sort
// by time, so a local line takes its neighbor's time when its own would move it.
func KeepLocal(window, old []core.Entry) []core.Entry {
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

// AppendReply adds a command reply at the end, even when the host's clock is
// ahead of this one.
func AppendReply(b *core.Buffer, text string) {
	at := time.Now()
	if n := len(b.Entries); n > 0 && b.Entries[n-1].At.After(at) {
		at = b.Entries[n-1].At
	}
	b.Add(core.Entry{Text: text, At: at, Unread: true})
}

// OldestCursor is where paging continues from, past any local lines.
func OldestCursor(entries []core.Entry) uint64 {
	for _, e := range entries {
		if e.RelayCursor != 0 {
			return e.RelayCursor
		}
	}
	return 0
}

// Window is what a new state from the host does to one buffer's transcript.
type Window struct {
	Entries []core.Entry
	// More says older lines can be asked for. Expanded says some already were.
	More, Expanded bool
	// Gap says lines were lost and can't be recovered.
	Gap bool
}

// Merge builds the transcript of b from the host's newest window of rows. old
// is what the last state did to it, and pending says older lines are being
// fetched. replay and disjoint are what the delivery says it missed.
func Merge(b *core.Buffer, next relayapi.Buffer, replay []relayapi.Line, disjoint bool, old Window, pending bool) Window {
	w := Window{More: next.HasOlder}
	lines := next.Lines
	var prefix []core.Entry
	if disjoint {
		if replay == nil {
			w.Gap = true
		} else {
			prefix = b.Entries
			lines = slices.Concat(replay, lines)
			w.Expanded, w.More = true, old.More
		}
	} else if next.HasOlder && len(lines) > 0 && (old.Expanded || pending) {
		// Keep the older prefix only across an exact overlap in this binding.
		cursor := lines[0].Cursor
		i := slices.IndexFunc(b.Entries, func(e core.Entry) bool { return e.RelayCursor == cursor })
		if cursor != 0 && i >= 0 {
			prefix = b.Entries[:i]
			w.More, w.Expanded = old.More, old.Expanded
		}
	}
	w.Entries = make([]core.Entry, len(prefix), len(prefix)+len(lines))
	copy(w.Entries, prefix)
	for _, line := range lines {
		w.Entries = append(w.Entries, Entry(line, b))
	}
	if next.Status || next.Private && SecretChat(next.Name) {
		w.Entries = KeepLocal(w.Entries, b.Entries)
	}
	return w
}

// Fresh is the newest line in next worth an alert: highlighted, newer than
// every cursor seen before, and recent. A host can share old lines late, such as
// those of a reopened chat. It also returns the newest cursor now seen.
func Fresh(next relayapi.Buffer, replay []relayapi.Line, seen uint64) (*relayapi.Line, uint64) {
	var fresh *relayapi.Line
	newest := seen
	for _, lines := range [][]relayapi.Line{replay, next.Lines} {
		for i, line := range lines {
			newest = max(newest, line.Cursor)
			if line.Cursor > seen && line.Highlight && !line.Playback && time.Since(line.At) < 5*time.Minute {
				fresh = &lines[i]
			}
		}
	}
	return fresh, newest
}
