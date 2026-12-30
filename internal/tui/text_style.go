package tui

import (
	"regexp"
	"strings"

	"github.com/rivo/tview"
)

var styleTag = regexp.MustCompile(`\[(-|#[0-9a-fA-F]{6}|[a-zA-Z][a-zA-Z0-9]*)?(?::(-|#[0-9a-fA-F]{6}|[a-zA-Z][a-zA-Z0-9]*)?)?(?::(-|[buildsrBUILDSR]*))?(?::([^\]]*))?\]`)

// textStyle is the tview style in effect at some point in a tagged text. An
// empty field means the default.
type textStyle struct{ fg, bg, flags, url string }

// read follows the style tags in text.
func (s *textStyle) read(text string) {
	set := func(field *string, value string) {
		if value == "-" {
			*field = ""
		} else if value != "" {
			*field = value
		}
	}
	for _, m := range styleTag.FindAllStringSubmatch(text, -1) {
		set(&s.fg, m[1])
		set(&s.bg, m[2])
		set(&s.url, m[4])
		if m[3] == "-" {
			s.flags = ""
			continue
		}
		for _, f := range m[3] {
			on := strings.ToLower(string(f))
			s.flags = strings.ReplaceAll(s.flags, on, "")
			if string(f) == on {
				s.flags += on
			}
		}
	}
}

// tag switches the style back on in text that starts from the default.
func (s textStyle) tag() string {
	if s == (textStyle{}) {
		return ""
	}
	tag := "[" + s.fg + ":" + s.bg + ":" + s.flags
	if s.url != "" {
		tag += ":" + s.url
	}
	return tag + "]"
}

// linkInTags returns the link that covers a screen column of a tagged line.
func linkInTags(line string, column int) string {
	var style textStyle
	at, x := 0, 0
	for _, m := range styleTag.FindAllStringIndex(line, -1) {
		x += tview.TaggedStringWidth(line[at:m[0]])
		if column < x {
			return style.url
		}
		style.read(line[m[0]:m[1]])
		at = m[1]
	}
	return ""
}
