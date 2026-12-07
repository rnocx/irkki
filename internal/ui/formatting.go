package ui

import (
	"github.com/rnocx/irkki/internal/appearance"
	"image/color"
	"net/url"
	"strings"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type ircStyle struct {
	bold, italic, underline, strike, reverse bool
	fg, bg                                   string
}
type ircSpan struct {
	text  string
	style ircStyle
}

func toShared(s ircStyle) appearance.Style {
	return appearance.Style{Bold: s.bold, Italic: s.italic, Underline: s.underline, Strike: s.strike, Reverse: s.reverse, FG: s.fg, BG: s.bg}
}
func fromShared(s appearance.Style) ircStyle {
	return ircStyle{s.Bold, s.Italic, s.Underline, s.Strike, s.Reverse, s.FG, s.BG}
}
func parseIRC(text string) []ircSpan {
	out := []ircSpan{}
	for _, s := range appearance.Parse(text) {
		out = append(out, ircSpan{s.Text, fromShared(s.Style)})
	}
	return out
}
func applySGR(s *ircStyle, raw string) {
	shared := toShared(*s)
	appearance.ApplySGR(&shared, raw)
	*s = fromShared(shared)
}
func plainIRC(text string) string { return appearance.Plain(text) }
func formatColor(spec string, fallback color.Color) color.Color {
	return appearance.Color(spec, fallback, activePalette)
}

type formatWord struct {
	widget.BaseWidget
	text    *canvas.Text
	bg      *canvas.Rectangle
	link    *url.URL
	newline bool
	// Text, style and font size are fixed once a word is built, so keep its
	// size. Asking Fyne again costs a font-metrics lookup.
	size     fyne.Size
	measured bool
}

func (w *formatWord) measure() fyne.Size {
	if !w.measured {
		w.size, w.measured = w.MinSize(), true
	}
	return w.size
}

func (w *formatWord) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(w.bg, w.text))
}
func (w *formatWord) Tapped(*fyne.PointEvent) {
	if w.link != nil {
		fyne.CurrentApp().OpenURL(w.link)
	}
}

type formattedText struct {
	widget.BaseWidget
	words      []*formatWord
	width      float32
	singleLine bool
	// Wrapped height for one width. Layout and MinSize ask for it several
	// times per pass, and only a new width changes it.
	sizedWidth, sizedHeight float32
}
type formatRenderer struct {
	owner *formattedText
	// Width the words were last placed at. Same width, skip the move pass.
	placedWidth float32
}

func newFormattedText(text string) *formattedText {
	f := &formattedText{width: 400}
	for _, span := range parseIRC(text) {
		fg, bg := formatColor(span.style.fg, foreground), formatColor(span.style.bg, color.Transparent)
		if span.style.reverse {
			fg, bg = formatColor(span.style.bg, background), formatColor(span.style.fg, foreground)
		}
		// Preserve word wrapping and clickable links, including long URLs split into
		// bounded chunks. No escape sequences reach a terminal or external process.
		tokens := splitFormatWords(span.text)
		for _, token := range tokens {
			raw := strings.TrimRight(token, ".,!?;:)]}")
			var link *url.URL
			if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
				u, e := url.Parse(raw)
				if e == nil && u.Hostname() != "" {
					link = u
				}
			}
			runes := []rune(token)
			if token == "\n" {
				runes = nil
				f.words = append(f.words, &formatWord{newline: true})
				continue
			}
			for len(runes) > 0 {
				n := min(len(runes), 24)
				word := &formatWord{text: textLabel(string(runes[:n]), 13, fg, false), bg: canvas.NewRectangle(bg), link: link}
				word.text.TextStyle = fyne.TextStyle{Monospace: true, Bold: span.style.bold, Italic: span.style.italic, Underline: span.style.underline || link != nil, Strikethrough: span.style.strike}
				if activeFont != nil && (span.style.bold || span.style.italic) {
					word.text.FontSource = theme.DefaultTheme().Font(word.text.TextStyle)
				}
				word.ExtendBaseWidget(word)
				f.words = append(f.words, word)
				runes = runes[n:]
			}
		}
	}
	f.ExtendBaseWidget(f)
	return f
}
func splitFormatWords(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range s {
		if unicode.IsSpace(r) {
			flush()
			if r == '\t' {
				out = append(out, "    ")
			} else {
				out = append(out, string(r))
			}
		} else {
			b.WriteRune(r)
		}
	}
	flush()
	return out
}
func (f *formattedText) CreateRenderer() fyne.WidgetRenderer { return &formatRenderer{owner: f} }
func (r *formatRenderer) pack(width float32, move bool) float32 {
	width = max(24, width)
	if !move && r.owner.sizedWidth == width {
		return r.owner.sizedHeight
	}
	x, y, h := float32(0), float32(0), activeFontSize+5
	stopped := false
	for _, word := range r.owner.words {
		if word.newline {
			if r.owner.singleLine {
				stopped = true
			} else {
				x = 0
				y += h
			}
			continue
		}
		size := word.measure()
		if r.owner.singleLine && (stopped || x+size.Width > width) {
			stopped = true
			if move {
				word.Hide()
			}
			continue
		}
		if x > 0 && x+size.Width > width {
			x = 0
			y += h
		}
		if move {
			word.Show()
			word.Move(fyne.NewPos(x, y))
			word.Resize(size)
		}
		x += size.Width
	}
	r.owner.sizedWidth, r.owner.sizedHeight = width, y+h
	return y + h
}
func (r *formatRenderer) Layout(size fyne.Size) {
	old := r.pack(r.owner.width, false)
	r.owner.width = max(24, size.Width)
	if r.placedWidth == r.owner.width {
		return
	}
	height := r.pack(r.owner.width, true)
	r.placedWidth = r.owner.width
	if old != height {
		r.owner.Refresh()
	}
}
func (r *formatRenderer) MinSize() fyne.Size { return fyne.NewSize(32, r.pack(r.owner.width, false)) }
func (r *formatRenderer) Refresh()           { r.Layout(r.owner.Size()); canvas.Refresh(r.owner) }
func (r *formatRenderer) Objects() []fyne.CanvasObject {
	var objects []fyne.CanvasObject
	for _, word := range r.owner.words {
		if !word.newline {
			objects = append(objects, word)
		}
	}
	return objects
}
func (r *formatRenderer) Destroy() {}
