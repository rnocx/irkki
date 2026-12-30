package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/core"
)

func TestTextStyleFollowsTags(t *testing.T) {
	for _, tt := range []struct {
		text string
		want textStyle
	}{
		{"plain [red[] text", textStyle{}},
		{"[red:#112233:BUILDSRbu]x", textStyle{fg: "red", bg: "#112233", flags: "bu"}},
		{"[red:blue:b]x[-:-:BUILDSR]", textStyle{}},
		{"[::u:https://example.com/a:b?c=[red]x", textStyle{flags: "u", url: "https://example.com/a:b?c=[red"}},
		{"[red::u:https://example.com]x[:::-]", textStyle{fg: "red", flags: "u"}},
		{"[red:blue:bu]x[::-]", textStyle{fg: "red", bg: "blue"}},
	} {
		var s textStyle
		s.read(tt.text)
		if s != tt.want {
			t.Errorf("%q gives %+v, want %+v", tt.text, s, tt.want)
		}
		var again textStyle
		if again.read(s.tag()); again != s {
			t.Errorf("%q restores %+v, want %+v", s.tag(), again, s)
		}
	}
}

func TestClassicWrappedStyleStaysOutOfTheGutter(t *testing.T) {
	const link = "https://wiki.example.org/projects/chat/setup/weechat-relay-behind-a-reverse-proxy-with-certificates-and-a-name-that-goes-on-for-a-while.html#step-4"
	for name, entry := range map[string]core.Entry{
		"link":      {Text: "<maja> Docs: " + link + " if you need it"},
		"highlight": {Text: "<maja> Docs: " + link + " if you need it", Highlight: true},
		"reversed":  {Text: "<maja> \x16\x1f" + strings.Repeat("reversed words ", 14) + "\x0f end"},
	} {
		t.Run(name, func(t *testing.T) {
			a := renderFixture(t)
			a.setClassic(true)
			entry.ID, entry.At = "wrapped", time.Now()
			a.selected.n.state.Buffer(a.selected.name).Add(entry)
			s := renderTo(a, 112, 32)
			defer s.Fini()
			a.drawChatSelection(s)
			f := a.chatFrame
			bar := len(a.clockFormat()) + 1 + a.chatCache.nickWidth + 1
			top, _ := a.chat.GetScrollOffset()
			row := a.chatCache.rows[a.chatCache.position("wrapped")]
			if row.height < 2 {
				t.Fatalf("message did not wrap: %+v", row)
			}
			covered := 0
			for i := 0; i < row.height; i++ {
				y := row.start - top + i
				if c := f.cells[y*f.w+bar]; c.main != '│' {
					t.Fatalf("line %d has %q where the divider goes", i, c.main)
				}
				_, _, first, _ := s.GetContent(f.x+bar, f.y+y)
				_, wantBG, _ := first.Decompose()
				for x := 0; x < bar+2; x++ {
					_, _, style, _ := s.GetContent(f.x+x, f.y+y)
					_, bg, attrs := style.Decompose()
					if style != style.Underline(false) || style != style.Url("") || attrs&tcell.AttrReverse != 0 || bg != wantBG {
						t.Fatalf("line %d column %d keeps the text style", i, x)
					}
					if got := a.linkAt(f.x+x, f.y+y); got != "" {
						t.Fatalf("line %d column %d is part of link %q", i, x, got)
					}
				}
				if name != "reversed" && a.linkAt(f.x+bar+2+8, f.y+y) == link {
					covered++
				}
				_, _, style, _ := s.GetContent(f.x+bar+2+8, f.y+y)
				if name == "reversed" {
					if style == style.Underline(false) {
						t.Fatalf("line %d lost the text style", i)
					}
					continue
				}
				fg, bg, _ := style.Decompose()
				want := a.linkColor(a.palette.Foreground, bg, false)
				if fg.String() != want || style == style.Url("") || style != style.Underline(false) {
					t.Fatalf("line %d: link drawn in %s, want %s without an underline", i, fg, want)
				}
			}
			if name != "reversed" && covered != row.height {
				t.Fatalf("whole link opens from %d of %d lines", covered, row.height)
			}
			y := row.start - top
			sel := chatSelection{classic: true, frame: f, start: chatPoint{0, y}, end: chatPoint{f.w - 1, y + 1}}
			copied := strings.Split(sel.text(), "\n")
			if !strings.Contains(copied[0], "│") || strings.Contains(copied[1], "│") {
				t.Fatalf("copied %q", copied)
			}
		})
	}
}
