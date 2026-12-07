package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"strings"
	"unicode/utf8"
)

// TextArea exposes a Unicode-safe cursor/selection API. Keep a one-line surface
// and route bracketed paste through review before inserting anything.
type composer struct {
	*tview.TextArea
	paste  func(string)
	done   func(tcell.Key)
	accept func(string, rune) bool
}

func newComposer(paste func(string)) *composer {
	return &composer{TextArea: tview.NewTextArea().SetWrap(false).SetSize(1, 0), paste: paste}
}
func (c *composer) SetText(s string) *composer                  { c.TextArea.SetText(s, true); return c }
func (c *composer) SetDoneFunc(f func(tcell.Key))               { c.done = f }
func (c *composer) SetAcceptanceFunc(f func(string, rune) bool) { c.accept = f }
func (c *composer) cursor() int {
	_, _, end := c.GetSelection()
	return utf8.RuneCountInString(c.GetText()[:end])
}
func (c *composer) setCompletion(s string, cursor int) {
	c.SetText(s)
	r := []rune(s)
	cursor = max(0, min(cursor, len(r)))
	offset := len(string(r[:cursor]))
	c.Select(offset, offset)
}
func (c *composer) insert(s string) {
	if strings.ContainsAny(s, "\r\n") {
		return
	}
	c.TextArea.PasteHandler()(s, func(tview.Primitive) {})
}
func (c *composer) PasteHandler() func(string, func(tview.Primitive)) {
	return func(s string, focus func(tview.Primitive)) {
		if c.paste != nil {
			c.paste(s)
		} else {
			c.insert(s)
		}
	}
}
func (c *composer) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return func(e *tcell.EventKey, focus func(tview.Primitive)) {
		if e.Key() == tcell.KeyEnter {
			if c.done != nil {
				c.done(e.Key())
			}
			return
		}
		before := c.GetText()
		c.TextArea.InputHandler()(e, focus)
		if c.accept != nil && !c.accept(c.GetText(), e.Rune()) {
			c.SetText(before)
		}
	}
}
