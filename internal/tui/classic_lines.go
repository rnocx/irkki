package tui

import (
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

// lineKind says how a chat row is laid out in the classic format.
type lineKind int

const (
	linePlain  lineKind = iota // server text, replies, anything without an author
	lineChat                   // <nick> message
	lineAction                 // * nick does something
	lineEvent                  // join, part, quit and mode changes
)

// lineParts is a chat row split into the columns the classic layout aligns:
// a prefix column (the nick for chat, a marker for everything else) and the
// message body after it.
type lineParts struct {
	Kind   lineKind
	Nick   string // lineChat only
	Marker string // "*", "-->", "<--", "--" for the non-chat kinds
	Source string // "network/#channel" the Mentions window puts in front of a line
	Body   string
}

// splitEntry reads the column structure out of an entry's text. Entries carry
// one pre-formatted string, "<nick> text" for chat and "* nick text" for
// actions, in every backend: IRC lines are built that way in core, and relay
// lines are normalised to it in relayEntry. Reading it back here keeps the
// stored entries unchanged.
func splitEntry(e core.Entry) lineParts {
	if e.MOTD {
		return lineParts{Kind: linePlain, Marker: "--", Body: e.Text}
	}
	// WeeChat right-aligns prefixes with leading spaces (" *"), which relayEntry
	// keeps; they carry no meaning here.
	e.Text = strings.TrimLeft(e.Text, " ")
	if source, rest, ok := mentionSource(e.Text); ok {
		e.Text = rest
		parts := splitEntry(e)
		parts.Source = source
		return parts
	}
	switch e.Kind {
	case core.EventJoin:
		return lineParts{Kind: lineEvent, Marker: "-->", Body: core.EventBody(e.Text)}
	case core.EventPart, core.EventQuit:
		return lineParts{Kind: lineEvent, Marker: "<--", Body: core.EventBody(e.Text)}
	case core.EventMode:
		return lineParts{Kind: lineEvent, Marker: "--", Body: core.EventBody(e.Text)}
	}
	text := e.Text
	if strings.HasPrefix(text, "<") {
		if end := strings.Index(text, "> "); end > 1 {
			return lineParts{Kind: lineChat, Nick: text[1:end], Body: text[end+2:]}
		}
	}
	if body, ok := strings.CutPrefix(text, "* "); ok {
		return lineParts{Kind: lineAction, Marker: "*", Body: body}
	}
	return lineParts{Kind: linePlain, Marker: "--", Body: text}
}

// mentionSource peels the "[network/#channel] " tag the Mentions window puts in
// front of a chat line.
func mentionSource(text string) (source, rest string, ok bool) {
	if !strings.HasPrefix(text, "[") {
		return "", "", false
	}
	end := strings.Index(text, "] ")
	if end < 2 || !strings.HasPrefix(text[end+2:], "<") {
		return "", "", false
	}
	return text[1:end], text[end+2:], true
}

const (
	classicNickMin  = 3  // wide enough for the "-->" marker
	classicNickMax  = 16 // longer nicks are cut with a "+"
	classicSepWidth = 3  // " │ "
)

func cellWidth(s string) int { return tview.TaggedStringWidth(s) }

// fitCells cuts s to at most width cells, ending in "+" when it had to cut.
func fitCells(s string, width int) string {
	if cellWidth(s) <= width {
		return s
	}
	var out strings.Builder
	used := 0
	for _, r := range s {
		w := cellWidth(string(r))
		if used+w > width-1 {
			break
		}
		out.WriteRune(r)
		used += w
	}
	return out.String() + "+"
}

// prepareRows measures the columns for one chat view: the nick column is as
// wide as the longest nick shown, and wrapped text must fit what is left of the
// view's width. It must run before entryText for that view.
func (a *app) prepareRows(entries []core.Entry, view *tview.TextView) {
	a.rowNickWidth = classicNickMin
	for _, e := range entries {
		if p := splitEntry(e); p.Kind == lineChat {
			a.rowNickWidth = max(a.rowNickWidth, min(classicNickMax, cellWidth(a.nickFull(p.Nick, false))))
		}
	}
	_, _, width, _ := view.GetInnerRect()
	a.rowWidth = width
	if a.narrow(100) {
		a.rowNickWidth = min(10, a.rowNickWidth)
	}
	// In a narrow pane the nick column may take at most a third of what is
	// left after the clock and the bar, so the text keeps room.
	if width >= 20 {
		a.rowNickWidth = min(a.rowNickWidth, max(classicNickMin, (width-len(a.clockFormat())-1-classicSepWidth)/3))
	}
}

// classicEntry lays one entry out as "HH:MM:SS     nick │ text", with the nick
// right-aligned in its column. Wrapped lines sit under the text, with the
// divider carried down beside them.
func (a *app) classicEntry(e core.Entry) string {
	p := splitEntry(e)
	at := e.At
	if at.IsZero() {
		at = time.Now()
	}
	bg := a.backgroundColor()
	if e.Highlight && p.Kind != lineEvent {
		bg = tc(a.palette.Selection)
		if a.visual.Theme == "Irkki" {
			bg = tcell.NewHexColor(0x322535)
		}
	}
	dim := a.dimColor()
	dimTag := "[" + dim.String() + "::BUILDSR]"
	stamp := dimTag + at.Local().Format(a.clockFormat()) + "[-:-:BUILDSR]"
	var label, color, body string
	flags := "BUILDSR"
	switch p.Kind {
	case lineChat:
		label = fitCells(a.nickFull(p.Nick, false), a.rowNickWidth)
		color = tc(a.palette.Foreground).String()
		if a.visual.ColorChat {
			color = a.nickColor(p.Nick).String()
		}
		body = a.lockGlyph(e.Lock) + a.formattedOn(p.Body, bg)
	case lineEvent:
		label = p.Marker
		color = dim.String()
		if slot := e.Kind.Slot(); slot >= 0 {
			color = tc(appearance.Readable(a.palette.ANSI[slot], a.palette)).String()
		}
		body = "[" + color + "]" + tview.Escape(clean(appearance.Plain(p.Body))) + "[-]"
	default:
		label = p.Marker
		color = dim.String()
		body = a.formattedOn(p.Body, bg)
	}
	if e.Highlight && p.Kind != lineEvent {
		color = tc(appearance.Readable(a.palette.ANSI[1], a.palette)).String()
		flags += "b"
	}
	if p.Source != "" {
		body = dimTag + tview.Escape("["+clean(p.Source)+"]") + "[-:-:BUILDSR] " + body
	}
	pad := strings.Repeat(" ", max(0, a.rowNickWidth-cellWidth(label)))
	head := stamp + " " + pad + "[" + color + "::" + flags + "]" + tview.Escape(clean(label)) + "[-:-:BUILDSR] " + dimTag + "│[-:-:BUILDSR] "
	gutter := len(a.clockFormat()) + 1 + a.rowNickWidth
	indent := strings.Repeat(" ", gutter) + " " + dimTag + "│[-:-:BUILDSR] "
	avail := a.rowWidth - gutter - classicSepWidth
	if a.rowWidth < 20 || avail < 10 {
		return head + body
	}
	lines := tview.WordWrap(body, avail)
	if len(lines) == 0 {
		return head
	}
	var style textStyle
	for i := range lines {
		// Each line ends with its style switched off and the next one picks it
		// up after the divider, so an underline or link never covers the gutter.
		text := style.tag() + lines[i] + "[:::-][-:-:BUILDSR]"
		style.read(lines[i])
		if i == 0 {
			lines[i] = head + text
		} else {
			lines[i] = indent + text
		}
		if e.Highlight && p.Kind != lineEvent {
			fill := "[:" + bg.String() + "]"
			padding := strings.Repeat(" ", max(0, a.rowWidth-cellWidth(lines[i])))
			lines[i] = fill + strings.ReplaceAll(lines[i], "[-:-:BUILDSR]", "[-:-:BUILDSR]"+fill) + fill + padding + "[-:-:BUILDSR]"
		}
	}
	return strings.Join(lines, "\n")
}
