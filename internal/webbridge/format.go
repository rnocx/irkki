package webbridge

import (
	"encoding/json"
	"fmt"
	"image/color"
	"strings"
	"sync"

	"github.com/rnocx/irkki/internal/appearance"
)

// Fallback for feeds without a terminal palette.
var chatPalette = sync.OnceValue(func() appearance.Palette {
	return appearance.Catalog(nil)["Catppuccin Mocha"]
})

// Only resolved colours cross the wire, never the custom theme source.
type Theme struct{ Palette appearance.Palette }

func (t Theme) MarshalJSON() ([]byte, error) {
	p := t.Palette
	if p.Background.A == 0 {
		p = chatPalette()
	}
	selected, _ := appearance.FieldColors(p, p.Selection)
	ansi := func(i int) string { return hexColor(appearance.Readable(p.ANSI[i], p)) }
	return json.Marshal(map[string]string{
		"base": hexColor(p.Background), "ink": hexColor(p.Foreground),
		"accent": hexColor(appearance.Readable(p.Accent, p)), "selection": hexColor(p.Selection), "selected": hexColor(selected),
		"pink": ansi(1), "green": ansi(2), "amber": ansi(3), "blue": ansi(4), "purple": ansi(5), "cyan": ansi(6), "muted": ansi(8), "mode": ansi(12),
	})
}

// Style the isolated copy of the requested transcript, never published data.
func (s *Snapshot) Style() {
	if s.Theme.Palette.Background.A == 0 {
		return
	}
	for i := range s.Mentions {
		s.Mentions[i].Line.palette = &s.Theme.Palette
	}
	for _, n := range s.Networks {
		for _, b := range n.Buffers {
			for i := range b.Lines {
				b.Lines[i].palette = &s.Theme.Palette
			}
		}
	}
}

type run struct {
	Text      string
	FG        string `json:",omitempty"`
	BG        string `json:",omitempty"`
	ArtFG     string `json:",omitempty"`
	ArtBG     string `json:",omitempty"`
	Bold      bool   `json:",omitempty"`
	Italic    bool   `json:",omitempty"`
	Underline bool   `json:",omitempty"`
	Strike    bool   `json:",omitempty"`
}

type displayLine struct {
	lineFields
	Nick string `json:",omitempty"`
	Art  bool   `json:",omitempty"`
	Runs []run  `json:",omitempty"`
}

// lineFields has the raw line's fields without its JSON method.
type lineFields Line

// MarshalJSON formats only the requested history window, off the UI loop.
// Text keeps the complete readable line for search and older clients.
// Styled runs cover the body only, after the optional <nick> prefix.
func (l Line) MarshalJSON() ([]byte, error) {
	return json.Marshal(l.display())
}

func (l Line) display() displayLine {
	out := displayLine{lineFields: lineFields(l)}
	if l.Mode {
		out.Text = appearance.Plain(l.Text)
		return out
	}
	spans := appearance.Parse(l.Text)
	var plain strings.Builder
	for _, s := range spans {
		plain.WriteString(s.Text)
	}
	out.Text = plain.String()
	if strings.HasPrefix(out.Text, "<") {
		if nick, _, ok := strings.Cut(out.Text[1:], "> "); ok && nick != "" {
			out.Nick = nick
			// The bracketed nickname can itself contain style transitions.
			skip := len(nick) + 3
			for skip > 0 {
				if skip < len(spans[0].Text) {
					spans[0].Text = spans[0].Text[skip:]
					break
				}
				skip -= len(spans[0].Text)
				spans = spans[1:]
			}
		}
	}
	out.Art = appearance.IsArt(spans, strings.ContainsAny(l.Text, "\x02\x03\x04\x0f\x16\x1b\x1d\x1e\x1f"))
	if len(spans) == 0 || len(spans) == 1 && spans[0].Style == (appearance.Style{}) {
		return out
	}
	p := chatPalette()
	if l.palette != nil {
		p = *l.palette
	}
	if out.Art {
		p.ANSI = appearance.ArtANSI
	}
	for _, span := range spans {
		out.Runs = append(out.Runs, styledRun(span, p, out.Art))
	}
	return out
}

func styledRun(s appearance.Span, p appearance.Palette, art bool) run {
	st := s.Style
	r := run{Text: s.Text, Bold: st.Bold, Italic: st.Italic, Underline: st.Underline, Strike: st.Strike}
	if st.FG == "" && st.BG == "" && !st.Reverse {
		return r
	}
	fg, bg, hasBG := p.SpanColors(st, p.Foreground, p.Foreground, art)
	r.FG = hexColor(fg)
	if hasBG {
		r.BG = hexColor(bg)
	}
	// Adjacent art can turn a caption into part of a picture. Preserve
	// original colours for those rows without duplicating matching ones.
	if !art {
		p.ANSI = appearance.ArtANSI
		ink, paper, _ := p.SpanColors(st, p.Foreground, p.Foreground, true)
		if ink != fg {
			r.ArtFG = hexColor(ink)
		}
		if hasBG && paper != bg {
			r.ArtBG = hexColor(paper)
		}
	}
	return r
}

func hexColor(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
