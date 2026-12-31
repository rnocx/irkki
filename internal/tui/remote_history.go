package tui

import (
	"slices"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
)

type remoteWindow struct {
	writable         bool
	reading, queued  bool
	more, expanded   bool
	readTarget, sent uint64
}

var (
	remoteEntry  = remote.Entry
	keepLocal    = remote.KeepLocal
	appendReply  = remote.AppendReply
	oldestCursor = remote.OldestCursor
)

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
