package tui

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func TestSplitEntryColumns(t *testing.T) {
	tests := []struct {
		name string
		in   core.Entry
		want lineParts
	}{
		{"chat", core.Entry{Text: "<ronny> hello there"}, lineParts{Kind: lineChat, Nick: "ronny", Body: "hello there"}},
		{"chat with angle brackets in body", core.Entry{Text: "<ronny> a <b> c"}, lineParts{Kind: lineChat, Nick: "ronny", Body: "a <b> c"}},
		{"chat with empty body", core.Entry{Text: "<ronny> "}, lineParts{Kind: lineChat, Nick: "ronny"}},
		{"unicode nick", core.Entry{Text: "<日本語ニック> こんにちは"}, lineParts{Kind: lineChat, Nick: "日本語ニック", Body: "こんにちは"}},
		{"action", core.Entry{Text: "* voiced waves hello"}, lineParts{Kind: lineAction, Marker: "*", Body: "voiced waves hello"}},
		{"join", core.Entry{Text: "* admin has joined #go", Kind: core.EventJoin}, lineParts{Kind: lineEvent, Marker: "-->", Body: "admin has joined #go"}},
		{"part", core.Entry{Text: "* admin left", Kind: core.EventPart}, lineParts{Kind: lineEvent, Marker: "<--", Body: "admin left"}},
		{"quit", core.Entry{Text: "<<- plain has quit", Kind: core.EventQuit}, lineParts{Kind: lineEvent, Marker: "<--", Body: "plain has quit"}},
		{"mode", core.Entry{Text: "* ChanServ sets mode +o x", Kind: core.EventMode}, lineParts{Kind: lineEvent, Marker: "--", Body: "ChanServ sets mode +o x"}},
		{"server text", core.Entry{Text: "Connected to libera.chat"}, lineParts{Kind: linePlain, Marker: "--", Body: "Connected to libera.chat"}},
		{"lone bracket", core.Entry{Text: "<not a nick"}, lineParts{Kind: linePlain, Marker: "--", Body: "<not a nick"}},
		{"no space after bracket", core.Entry{Text: "<nick>nospace"}, lineParts{Kind: linePlain, Marker: "--", Body: "<nick>nospace"}},
		{"empty", core.Entry{}, lineParts{Kind: linePlain, Marker: "--"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := splitEntry(tt.in); got != tt.want {
				t.Fatalf("splitEntry(%q) = %+v, want %+v", tt.in.Text, got, tt.want)
			}
		})
	}
}

// What the IRC state and the relay backend produce must split the same way as
// the hand-written cases above.
func TestSplitEntryMatchesProducedEntries(t *testing.T) {
	a, n := workflowFixture(t)
	_ = a
	msg := func(line string) {
		t.Helper()
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		n.state.Apply(m)
	}
	msg(":ronny!u@h PRIVMSG #go :hello")
	msg(":ronny!u@h PRIVMSG #go :\x01ACTION waves\x01")
	b := n.state.Buffer("#go")
	if len(b.Entries) != 2 {
		t.Fatalf("got %d entries", len(b.Entries))
	}
	if got := splitEntry(b.Entries[0]); got.Kind != lineChat || got.Nick != "ronny" || got.Body != "hello" {
		t.Fatalf("chat: %+v", got)
	}
	if got := splitEntry(b.Entries[1]); got.Kind != lineAction || got.Body != "ronny waves" {
		t.Fatalf("action: %+v", got)
	}
}

func TestSplitEntryHandlesRelayLines(t *testing.T) {
	chat := relayEntry(relay.Line{ID: 1, Prefix: "@bob", Message: "hi there", Tags: []string{"irc_privmsg", "nick_bob"}}, true, "me")
	if got := splitEntry(chat); got.Kind != lineChat || got.Nick != "bob" || got.Body != "hi there" {
		t.Fatalf("relay chat: %+v from %q", got, chat.Text)
	}
	action := relayEntry(relay.Line{ID: 2, Prefix: " *", Message: "bob waves", Tags: []string{"irc_action", "nick_bob"}}, true, "me")
	if got := splitEntry(action); got.Kind != lineAction || got.Body != "bob waves" {
		t.Fatalf("relay action: %+v from %q", got, action.Text)
	}
	join := relayEntry(relay.Line{ID: 3, Prefix: "-->", Message: "bob has joined #go", Tags: []string{"irc_join"}}, true, "me")
	if got := splitEntry(join); got.Kind != lineEvent || got.Marker != "-->" || got.Body != "bob has joined #go" {
		t.Fatalf("relay join: %+v from %q", got, join.Text)
	}
	notice := relayEntry(relay.Line{ID: 4, Prefix: "--", Message: "server notice"}, true, "me")
	if got := splitEntry(notice); got.Kind != linePlain && got.Kind != lineAction {
		t.Fatalf("relay server line: %+v from %q", got, notice.Text)
	}
}

func TestSplitEntryIgnoresRelayPaddingBeforeMarkers(t *testing.T) {
	got := splitEntry(core.Entry{Text: " --> bob has joined #go", Kind: core.EventJoin})
	if got.Marker != "-->" || got.Body != "bob has joined #go" {
		t.Fatalf("marker doubled or padding kept: %+v", got)
	}
}

// barColumns returns, per screen row, the x of every "│" drawn on it.
func barColumns(s tcell.SimulationScreen) [][]int {
	cells, w, h := s.GetContents()
	rows := make([][]int, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if c := cells[y*w+x]; len(c.Runes) > 0 && c.Runes[0] == '│' {
				rows[y] = append(rows[y], x)
			}
		}
	}
	return rows
}

func TestClassicRowsAlignTheBarAcrossNickWidths(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	s := renderTo(a, 120, 36)
	defer s.Fini()
	grid := strings.Split(screenGrid(s), "\n")
	var want = -1
	checked := 0
	for y, bars := range barColumns(s) {
		// Chat rows start with a clock; the day and unread dividers do not.
		if y >= len(grid) || len(bars) < 3 || !strings.Contains(grid[y], ":") {
			continue
		}
		if want < 0 {
			want = bars[1]
		}
		if bars[1] != want {
			t.Fatalf("row %d: bar at column %d, want %d\n%s", y, bars[1], want, strings.Join(grid, "\n"))
		}
		checked++
	}
	if checked < 8 {
		t.Fatalf("only %d chat rows checked\n%s", checked, strings.Join(grid, "\n"))
	}
}

func TestClassicWrappedLinesHangUnderTheText(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	s := renderTo(a, 120, 36)
	defer s.Fini()
	grid := strings.Split(screenGrid(s), "\n")
	var start = -1
	for y, line := range grid {
		if strings.Contains(line, "deliberately long message") {
			start = y
		}
	}
	if start < 0 {
		t.Fatal("long message not rendered")
	}
	column := func(line, needle string) int {
		i := strings.Index(line, needle)
		if i < 0 {
			return -1
		}
		return utf8.RuneCountInString(line[:i])
	}
	text := column(grid[start], "this is a deliberately")
	cont := column(grid[start+1], "across more")
	if text < 0 || cont < 0 || text != cont {
		t.Fatalf("continuation starts at column %d, text at %d\n%s\n%s", cont, text, grid[start], grid[start+1])
	}
}

func TestClassicTruncatesLongNicksAndKeepsWidthBounded(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	b := a.networks[0].state.Buffer("#go")
	b.Add(core.Entry{ID: "long", At: time.Date(2026, 11, 15, 9, 10, 0, 0, time.UTC), Text: "<averyveryverylongnicknameindeed> hi"})
	s := renderTo(a, 120, 36)
	defer s.Fini()
	grid := screenGrid(s)
	if !strings.Contains(grid, "averyveryverylo+ │ hi") {
		t.Fatalf("long nick not cut to 16 cells with a +\n%s", grid)
	}
}

func TestClassicHighlightIsBoldAndNickColourDropsWhenDisabled(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	a.visual.ColorChat = false
	s := renderTo(a, 120, 36)
	defer s.Fini()
	cells, w, h := s.GetContents()
	find := func(needle string) (tcell.Style, bool) {
		for y := 0; y < h; y++ {
			var row []rune
			for x := 0; x < w; x++ {
				r := ' '
				if c := cells[y*w+x]; len(c.Runes) > 0 {
					r = c.Runes[0]
				}
				row = append(row, r)
			}
			if i := strings.Index(string(row), needle); i >= 0 {
				return cells[y*w+len([]rune(string(row)[:i]))].Style, true
			}
		}
		return tcell.StyleDefault, false
	}
	hl, ok := find("halfop │")
	if !ok {
		t.Fatal("highlighted nick not drawn")
	}
	if _, _, attr := hl.Decompose(); attr&tcell.AttrBold == 0 {
		t.Fatal("highlighted nick is not bold")
	}
	plain, _ := find("founder │")
	fg, _, attr := plain.Decompose()
	if attr&tcell.AttrBold != 0 || fg != tc(a.palette.Foreground) {
		t.Fatalf("plain nick should use the foreground colour when nick colours are off: %v %v", fg, attr)
	}
}

func TestClassicMentionsWindowShowsSourceAndStaysAligned(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	a.selected = a.mentionsSelection()
	s := renderTo(a, 120, 36)
	defer s.Fini()
	grid := screenGrid(s)
	if !strings.Contains(grid, "halfop │ [libera / #go] me: did you push the fix?") {
		t.Fatalf("mention source tag missing\n%s", grid)
	}
}

func TestClassicRewrapsWhenTheViewIsResized(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	wide := screenGrid(renderTo(a, 120, 36))
	narrow := screenGrid(renderTo(a, 70, 24))
	if strings.Count(narrow, "\n") == strings.Count(wide, "\n") && narrow == wide {
		t.Fatal("render ignored the size")
	}
	for _, line := range strings.Split(narrow, "\n") {
		if cellWidth(line) > 70 {
			t.Fatalf("line wider than the screen: %q", line)
		}
	}
}

func TestClassicNickColumnShrinksInNarrowPanes(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	s := renderTo(a, 80, 24)
	defer s.Fini()
	grid := screenGrid(s)
	if strings.Contains(grid, "日本語ニック │") {
		t.Fatalf("the nick column kept its full width in a 35-cell pane\n%s", grid)
	}
	for _, line := range strings.Split(grid, "\n") {
		if strings.Contains(line, "deliberately") {
			return
		}
	}
	t.Fatalf("wrapped text lost its words in a narrow pane\n%s", grid)
}
