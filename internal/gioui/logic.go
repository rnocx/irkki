package gioui

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// This file holds the toolkit-independent logic of the client: buffer
// ordering, transcript line splitting, nicklist grouping and tab completion.
// None of it touches Gio, so it is cheap to unit test.

func isChannel(s string) bool { return strings.HasPrefix(s, "#") || strings.HasPrefix(s, "&") }

// orderBuffers puts Server first, then channels, then private conversations.
// Inside each group buffers are sorted by name, ignoring case and the channel
// sigil, and then the saved order (if any) is applied on top.
func orderBuffers(names, saved []string, fold func(string) string) []string {
	group := func(n string) int {
		switch {
		case n == "Server":
			return 0
		case isChannel(n):
			return 1
		}
		return 2
	}
	key := func(n string) string { return strings.TrimLeft(fold(n), "#&") }
	out := append([]string(nil), names...)
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := group(out[i]), group(out[j])
		if gi != gj {
			return gi < gj
		}
		return key(out[i]) < key(out[j])
	})
	if len(saved) > 0 {
		out = core.ApplyOrder(out, saved, fold)
		// Server always leads, whatever a saved order says.
		sort.SliceStable(out, func(i, j int) bool { return out[i] == "Server" && out[j] != "Server" })
	}
	return out
}

// lineKind says how a transcript line is drawn.
type lineKind uint8

const (
	lineChat   lineKind = iota // <nick> text
	lineAction                 // * nick text
	lineEvent                  // join, part, quit, mode
	lineNotice                 // server text and local notices
)

// line is a transcript entry split into the three aligned columns.
type line struct {
	Time      string
	Nick      string // empty for notices
	NickColor string // name the colour is derived from
	Body      string
	Kind      lineKind
	Event     core.EventKind
	Highlight bool
}

// splitEntry turns a core entry (which keeps the text of the line as the
// plain-text frontends show it) into columns.
func splitEntry(e core.Entry) line {
	l := line{Time: e.At.Local().Format("15:04:05"), Highlight: e.Highlight, Event: e.Kind}
	text := e.Text
	switch {
	case e.Kind != core.EventNone:
		l.Kind = lineEvent
		l.Nick = e.Kind.Marker()
		l.Body = core.EventBody(text)
	case strings.HasPrefix(text, "<"):
		if nick, rest, ok := strings.Cut(text[1:], "> "); ok && nick != "" && !strings.ContainsAny(nick, " \t") {
			l.Kind, l.Nick, l.NickColor, l.Body = lineChat, nick, nick, rest
			return l
		}
		l.Kind, l.Body = lineNotice, text
	case strings.HasPrefix(text, "* "):
		nick, rest, _ := strings.Cut(text[2:], " ")
		l.Kind, l.Nick, l.NickColor, l.Body = lineAction, "*", nick, nick+" "+rest
	default:
		l.Kind, l.Body = lineNotice, text
	}
	return l
}

// nickColumn is how many characters wide the nick column must be to show every
// nick of the entries, within sane limits.
func nickColumn(entries []core.Entry) int {
	w := 8
	for _, e := range entries {
		if strings.HasPrefix(e.Text, "<") {
			if i := strings.Index(e.Text, ">"); i > 0 {
				w = max(w, utf8.RuneCountInString(e.Text[1:i])+1)
			}
		}
	}
	return min(w, 20)
}

// nickRow is a heading or a member in the nicklist.
type nickRow struct {
	Header      string
	Count, Slot int
	Member      irc.Member
}

// rankSlot is the ANSI slot a rank symbol is drawn with.
func rankSlot(prefix string) int {
	switch core.HighestPrefix(prefix) {
	case "~":
		return 1
	case "&":
		return 4
	case "@":
		return 2
	case "%":
		return 6
	case "+":
		return 3
	}
	return -1
}

// groupedNickRows groups members under Owners, Admins, Operators, Half-Op,
// Voiced and Users headings. Empty groups are left out.
func groupedNickRows(members []irc.Member) []nickRow {
	symbols := []string{"~", "&", "@", "%", "+"}
	names := []string{"Owners", "Admins", "Operators", "Half-Op", "Voiced", "Users"}
	slots := []int{1, 4, 2, 6, 3, -1}
	groups := make([][]irc.Member, len(names))
	for _, m := range members {
		rank := len(symbols)
		top := core.HighestPrefix(m.Prefix)
		for i, s := range symbols {
			if top == s {
				rank = i
				break
			}
		}
		groups[rank] = append(groups[rank], m)
	}
	var rows []nickRow
	for i, g := range groups {
		if len(g) == 0 {
			continue
		}
		rows = append(rows, nickRow{Header: names[i], Count: len(g), Slot: slots[i]})
		for _, m := range g {
			rows = append(rows, nickRow{Member: m})
		}
	}
	return rows
}

// completer implements Tab completion. Repeated calls on its own output cycle
// through the candidates; any other edit starts over.
type completer struct {
	active  bool
	head    string // text before the word
	tail    string // text after the word
	matches []string
	idx     int
	suffix  string
	lastOut string
	lastPos int
}

// complete returns the new text and caret (in runes). candidates is asked for
// the matches of the partial word; atStart says it is the first word.
func (c *completer) complete(text string, caret int, back bool, candidates func(word string, atStart bool) []string) (string, int, bool) {
	runes := []rune(text)
	caret = min(max(caret, 0), len(runes))
	if c.active && text == c.lastOut && caret == c.lastPos {
		step := 1
		if back {
			step = len(c.matches) - 1
		}
		c.idx = (c.idx + step) % len(c.matches)
		return c.build()
	}
	c.active = false
	start := caret
	for start > 0 && runes[start-1] != ' ' {
		start--
	}
	word := string(runes[start:caret])
	if word == "" {
		return text, caret, false
	}
	atStart := strings.TrimSpace(string(runes[:start])) == ""
	matches := candidates(word, atStart)
	if len(matches) == 0 {
		return text, caret, false
	}
	c.active, c.matches, c.idx = true, matches, 0
	if back {
		c.idx = len(matches) - 1
	}
	c.head = string(runes[:start])
	c.tail = strings.TrimLeft(string(runes[caret:]), " ")
	c.suffix = " "
	if atStart && !strings.HasPrefix(word, "/") && !isChannel(word) {
		c.suffix = ": "
	}
	if strings.HasPrefix(word, "/") {
		c.suffix = " "
	}
	return c.build()
}

func (c *completer) build() (string, int, bool) {
	m := c.matches[c.idx]
	out := c.head + m + c.suffix
	pos := utf8.RuneCountInString(out)
	out += c.tail
	c.lastOut, c.lastPos = out, pos
	return out, pos, true
}

// reset forgets the current cycle.
func (c *completer) reset() { c.active = false }

// matchPrefix returns the items starting with word, ignoring case, keeping
// their order.
func matchPrefix(word string, items []string) []string {
	w := strings.ToLower(word)
	var out []string
	for _, s := range items {
		if strings.HasPrefix(strings.ToLower(s), w) {
			out = append(out, s)
		}
	}
	return out
}

// stripFormatting removes mIRC colour and style control codes.
func stripFormatting(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; {
		case r == 0x03:
			for k := 0; k < 2 && i+1 < len(rs) && rs[i+1] >= '0' && rs[i+1] <= '9'; k++ {
				i++
			}
			if i+2 < len(rs) && rs[i+1] == ',' && rs[i+2] >= '0' && rs[i+2] <= '9' {
				i += 2
				if i+1 < len(rs) && rs[i+1] >= '0' && rs[i+1] <= '9' {
					i++
				}
			}
		case r < 0x20 && r != '\t', r == 0x7f:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
