package tui

import (
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"strings"
	"time"
)

func (a *app) entryText(e core.Entry) string {
	if a.classic() {
		return a.classicEntry(e)
	}
	at := e.At
	if at.IsZero() {
		at = time.Now()
	}
	layout := a.weeChatClock()
	if layout == "" {
		layout = "15:04:05"
	}
	clock := at.Local().Format(layout)
	stamp := "[" + tc(appearance.Readable(a.palette.ANSI[8], a.palette)).String() + "::BUILDSR]" + tview.Escape("["+clock+"]") + "[-:-:BUILDSR] "
	if slot := e.Kind.Slot(); slot >= 0 {
		// Join/part/quit/mode lines take their colour from the active theme.
		return gutter + stamp + "[" + tc(appearance.Readable(a.palette.ANSI[slot], a.palette)).String() + "]" + tview.Escape(clean(e.Kind.EventLine(appearance.Plain(e.Text)))) + "[-]"
	}
	if e.Highlight {
		return a.highlightRow(stamp + a.chatTextLocked(e.Text, e.Lock))
	}
	return gutter + stamp + a.chatTextLocked(e.Text, e.Lock)
}

// gutter is the two-cell column in front of every chat row; mentions put a bar
// in it so they can be spotted down the left edge.
const gutter = "  "

// highlightRow marks a mention with a coloured bar in the gutter. The row is
// wrapped here, not by the text view, so every wrapped line keeps its bar.
func (a *app) highlightRow(row string) string {
	_, _, width, _ := a.chat.GetInnerRect()
	if width < 20 { // not laid out yet
		width = 80
	}
	bar := "[" + tc(appearance.Readable(a.palette.ANSI[1], a.palette)).String() + "]▌[-] "
	lines := tview.WordWrap(row, max(1, width-len([]rune(gutter))))
	if len(lines) == 0 {
		return bar
	}
	for i, line := range lines {
		lines[i] = bar + line
	}
	return strings.Join(lines, "\n")
}

// dayLine is the date-change separator shown between entries of different days.
func (a *app) dayLine(at time.Time) string {
	label := "──── " + core.DayLabel(at) + " ────"
	if a.classic() && a.rowWidth > 0 {
		label = fitCells(label, a.rowWidth)
	}
	return "[" + tc(appearance.Readable(a.palette.ANSI[8], a.palette)).String() + "::BUILDSR]" + tview.Escape(label) + "[-:-:BUILDSR]"
}
