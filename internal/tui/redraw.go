package tui

import (
	"reflect"
	"slices"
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

type transcriptCache struct {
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
	for _, e := range b.Entries {
		if hideEvents && e.Kind.Hideable() {
			continue
		}
		if core.DayChanged(prevAt, e.At) {
			lines = append(lines, a.dayLine(e.At))
		}
		prevAt = e.At
		if v.Divider != "" && entryKey(e) == v.Divider {
			lines = append(lines, "──────── unread ────────")
		}
		key := e
		key.Unread, key.Live = false, false
		row, ok := oldFormatted[key]
		if !ok {
			row = a.entryText(e)
		}
		formatted[key] = row
		lines = append(lines, row)
	}
	a.chatCache = &transcriptCache{selected: a.selected, entries: slices.Clone(b.Entries),
		visual: a.visual, hideEvents: hideEvents, divider: v.Divider, width: width, nickWidth: a.rowNickWidth, formatted: formatted, text: strings.Join(lines, "\n")}
	return a.chatCache.text
}
