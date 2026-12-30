package tui

import (
	"fmt"
	"slices"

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
	e := core.Entry{RelayCursor: line.Cursor, At: line.At, Text: line.Text, Unread: line.Unread && line.At.After(b.ReadAt), Highlight: line.Highlight, Playback: line.Playback, SuppressAlert: true}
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
	if !n.remoteWindows[id].more || len(b.Entries) == 0 || b.Entries[0].RelayCursor == 0 {
		a.message("No older messages available from this relay")
		return
	}
	before := b.Entries[0].RelayCursor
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
			if len(b.Entries) == 0 || b.Entries[0].RelayCursor != before || page.Before != before {
				return
			}
			entries := make([]core.Entry, 0, len(page.Lines)+len(b.Entries))
			for _, line := range page.Lines {
				entries = append(entries, remoteEntry(line, b))
			}
			entries = append(entries, b.Entries...)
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
