package tui

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

const redrawInterval = time.Second / 30

// State changes are never dropped. Only painting and transcript formatting
// are deferred, so a history burst pays for one render per frame.
func (a *app) scheduleDraw() {
	if a.ctx.Err() != nil || a.redrawTimer != nil {
		return
	}
	a.redrawTimer = time.AfterFunc(redrawInterval, func() {
		if a.ctx.Err() != nil {
			return
		}
		a.ui.QueueUpdateDraw(func() {
			a.redrawTimer = nil
			if a.ctx.Err() == nil {
				a.render()
			}
		})
	})
}

type messageRow struct {
	start, height, index, end int
	burst                     string
}
type transcriptCache struct {
	rows          []messageRow
	selected      selection
	entries       []core.Entry
	visual        visualSettings
	hideEvents    bool
	divider, text string
	width         int
	nickWidth     int
	formatted     map[core.Entry]string
}

func (a *app) transcriptText(b *core.Buffer, v *bufferView) string {
	_, _, width, _ := a.chat.GetInnerRect()
	c := a.chatCache
	if c != nil && c.selected == a.selected && c.width == width && c.divider == v.Divider &&
		reflect.DeepEqual(c.visual, a.visual) && c.hideEvents == a.eventsHidden(a.selected) && slices.Equal(c.entries, b.Entries) {
		return c.text
	}
	var lines []string
	var prevAt time.Time
	a.nickCtx = a.selected
	if a.classic() {
		a.prepareRows(b.Entries, a.chat)
	}
	var oldFormatted map[core.Entry]string
	if c != nil && c.selected == a.selected && c.width == width && c.nickWidth == a.rowNickWidth && reflect.DeepEqual(c.visual, a.visual) {
		oldFormatted = c.formatted
	}
	formatted := make(map[core.Entry]string, len(b.Entries))
	hideEvents := a.eventsHidden(a.selected)
	var rows []messageRow
	line := 0
	for i := 0; i < len(b.Entries); {
		index := i
		e, next, burst := a.displayRow(b.Entries, i, v.Divider, hideEvents, v.expanded)
		i = next
		if hideEvents && e.Kind.Hideable() {
			continue
		}
		if core.DayChanged(prevAt, e.At) {
			line++
			lines = append(lines, a.dayLine(e.At))
		}
		prevAt = e.At
		if a.classic() && a.selected.n != nil {
			if t := a.selected.n.recovery.Targets[a.selected.n.state.Roster.Fold(b.Name)]; t != nil && t.Count > 0 && entryKey(t.First) == entryKey(b.Entries[index]) {
				line++
				lines = append(lines, "── Recovered history ──")
			}
		}
		if v.Divider != "" && entryKey(b.Entries[index]) == v.Divider {
			line++
			lines = append(lines, a.unreadLine(width))
		}
		key := e
		key.Unread, key.Live = false, false
		row, ok := oldFormatted[key]
		if !ok {
			row = a.entryText(e)
		}
		height := 1 + strings.Count(row, "\n")
		rows = append(rows, messageRow{line, height, index, next, burst})
		line += height
		formatted[key] = row
		lines = append(lines, row)
	}
	a.chatCache = &transcriptCache{rows: rows, selected: a.selected, entries: slices.Clone(b.Entries),
		visual: a.visual, hideEvents: hideEvents, divider: v.Divider, width: width, nickWidth: a.rowNickWidth, formatted: formatted, text: strings.Join(lines, "\n")}
	return a.chatCache.text
}

func (a *app) unreadLine(width int) string {
	if !a.classic() {
		return "──────── unread ────────"
	}
	const label = " New messages "
	if width < len(label) {
		return fitCells("New messages", max(1, width))
	}
	space := width - len(label)
	return "[" + a.rankColor(3).String() + "]" + strings.Repeat("─", space/2) + label + strings.Repeat("─", space-space/2) + "[-]"
}

// Fold only the display copy. Never merge across a read marker or day boundary.
func (a *app) displayEntries(entries []core.Entry, divider string, hideEvents bool) []core.Entry {
	if !a.classic() || a.visual.ExpandEvents || hideEvents {
		return entries
	}
	var out []core.Entry
	for i := 0; i < len(entries); {
		e, next, _ := a.displayRow(entries, i, divider, hideEvents, nil)
		out = append(out, e)
		i = next
	}
	return out
}

func (a *app) displayRow(entries []core.Entry, i int, divider string, hide bool, expanded map[string]bool) (core.Entry, int, string) {
	first := entries[i]
	if !a.classic() || a.visual.ExpandEvents || hide || !first.Kind.Hideable() || first.Highlight {
		return first, i + 1, ""
	}
	if i > 0 {
		prev := entries[i-1]
		if prev.Kind.Hideable() && !prev.Highlight && !core.DayChanged(prev.At, first.At) && (divider == "" || entryKey(first) != divider) {
			return first, i + 1, ""
		}
	}
	end := i + 1
	for end < len(entries) {
		next := entries[end]
		if !next.Kind.Hideable() || next.Highlight || core.DayChanged(first.At, next.At) {
			break
		}
		if divider != "" && entryKey(next) == divider {
			break
		}
		end++
	}
	if end-i < 3 {
		return first, i + 1, ""
	}
	key := entryKey(first)
	if expanded[key] {
		return first, i + 1, key
	}
	first.Kind = core.EventNone
	first.Text = eventSummary(entries[i:end])
	return first, end, key
}

func eventSummary(events []core.Entry) string {
	var labels []string
	for _, action := range []struct {
		kind core.EventKind
		name string
	}{
		{core.EventJoin, "join"}, {core.EventPart, "part"}, {core.EventQuit, "quit"},
	} {
		count := 0
		for _, e := range events {
			if e.Kind == action.kind {
				count++
			}
		}
		if count == 0 {
			continue
		}
		text := strconv.Itoa(count) + " " + action.name
		if count > 1 {
			text += "s"
		}
		labels = append(labels, text)
	}
	return "+ " + strings.Join(labels, ", ")
}
