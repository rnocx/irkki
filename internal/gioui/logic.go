package gioui

import (
	"strings"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/session"
)

// This file holds the toolkit-independent logic of the client: buffer
// ordering, transcript line splitting, nicklist grouping and tab completion.
// None of it touches Gio, so it is cheap to unit test.

func isChannel(s string) bool { return session.IsChannel(s) }

func orderBuffers(names, saved []string, fold func(string) string) []string {
	return session.OrderBuffers(names, saved, fold)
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
	if e.MOTD {
		l.Kind, l.Body = lineNotice, text
		return l
	}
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

// nickAffix is how a speaker's name reads in the transcript: the configured
// prefix and suffix around it, and with show_modes the highest status symbol
// of the speaker first. With neither prefix nor suffix the nick stands bare.
func nickAffix(nick, prefix, suffix, mode string) string {
	return prefix + mode + nick + suffix
}

// nickExtra is how many characters the nick column grows by.
func nickExtra(prefix, suffix string, modes bool) int {
	n := utf8.RuneCountInString(prefix) + utf8.RuneCountInString(suffix)
	if modes {
		n++
	}
	return min(n, 8)
}

// cleanNickAffix keeps a configured prefix or suffix short and on one line.
func cleanNickAffix(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 4 {
		s = string(r[:4])
	}
	return s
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
// Voiced and Users headings; empty groups are left out. Not grouped, the
// members stay in roster order with no headings.
func groupedNickRows(members []irc.Member, grouped bool) []nickRow {
	if !grouped {
		rows := make([]nickRow, 0, len(members))
		for _, m := range members {
			rows = append(rows, nickRow{Member: m})
		}
		return rows
	}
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
