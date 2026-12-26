package core

import (
	"slices"

	"github.com/rnocx/irkki/internal/relay"
)

// ApplyRelayEdit consumes removals and edits. An edit may make a previously
// hidden line visible, but it should never trigger a new message alert.
func (b *Buffer) ApplyRelayEdit(event string, displayed bool, e Entry) bool {
	switch event {
	case "buffer_line_removed":
		displayed = false
	case "buffer_line_data_changed":
	default:
		return false
	}
	if !displayed {
		b.removeRelayLines(map[string]bool{e.ID: true})
		return true
	}
	e.Live = false
	for _, old := range b.Entries {
		if old.ID == e.ID {
			e.Unread = e.Unread && old.Unread
			b.Replace(e.ID, e)
			return true
		}
	}
	e.Unread = false
	b.Add(e)
	return true
}

// RefreshRelayFilter reconciles only the returned window. Keep read state
// on existing entries and restore newly visible history without alerts.
func (b *Buffer) RefreshRelayFilter(prefix string, lines []relay.Line, render func(relay.Line) Entry) {
	hidden := make(map[string]bool)
	var restored []Entry
	for _, l := range lines {
		id := prefix + l.ID.String()
		if !l.Displayed {
			hidden[id] = true
		} else if !b.hasID(id) {
			e := render(l)
			e.Unread, e.Live = false, false
			restored = append(restored, e)
		}
	}
	if len(hidden) > 0 {
		b.removeRelayLines(hidden)
	}
	if len(restored) > 0 {
		b.Entries = append(b.Entries, restored...)
		b.rebuild()
	}
}

func (b *Buffer) removeRelayLines(ids map[string]bool) {
	before := len(b.Entries)
	b.Entries = slices.DeleteFunc(b.Entries, func(e Entry) bool { return ids[e.ID] })
	if len(b.Entries) != before {
		b.rebuild()
	}
}

// NeedsRelayLines reports a hotlist badge that the local transcript cannot
// account for. A full scrollback can still be missing its newest lines.
func (b *Buffer) NeedsRelayLines() bool {
	return b.extraUnread > 0 || b.extraHighlights > 0
}

// MergeHotlistLines restores the latest displayed history without replaying
// notifications. A relay without a read marker can report counts but leave
// every loaded entry marked read. Anchor the divider to the newest eligible
// messages, preserving live lines that arrived while the request was in flight.
func (b *Buffer) MergeHotlistLines(lines []relay.Line, render func(relay.Line) Entry) bool {
	unread, highlights := b.Unread, b.Highlights
	eligible := make(map[string]bool, len(lines))
	var recovered []Entry
	visible := false
	for _, l := range lines {
		if !l.Displayed {
			continue
		}
		visible = true
		e := render(l)
		if _, seen := eligible[e.ID]; seen {
			continue
		}
		eligible[e.ID] = e.Unread
		if !b.hasID(e.ID) {
			e.Live, e.Unread, e.SuppressAlert = false, false, true
			recovered = append(recovered, e)
		}
	}
	if !visible {
		return false
	}
	if len(recovered) > 0 {
		b.Entries = append(b.Entries, recovered...)
		b.rebuild()
	}
	missing := unread - (b.Unread - b.extraUnread)
	for i := len(b.Entries) - 1; i >= 0 && missing > 0; i-- {
		e := &b.Entries[i]
		if !e.Unread && eligible[e.ID] && e.At.After(b.ReadAt) {
			e.Unread = true
			missing--
		}
	}
	b.SetCounts(unread, highlights)
	return true
}

// SetWeeChatHotlist keeps evidence of new activity even when the cached
// transcript ends at our read marker. An unchanged poll after a local read
// must not resurrect the badge while WeeChat processes the command.
func (b *Buffer) SetWeeChatHotlist(unread, highlights int, deferred bool) {
	grew := b.remoteKnown && (unread > b.remoteUnread || highlights > b.remoteHighlights)
	b.remoteKnown = true
	b.remoteUnread, b.remoteHighlights = unread, highlights
	if (deferred || grew && b.Unread == 0 || b.NeedsRelayLines()) && b.seenHighlights == 0 {
		b.SetCounts(unread, highlights)
		return
	}
	b.SetHotlist(unread, highlights)
}
