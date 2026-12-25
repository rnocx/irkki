//go:build cgo && !ci

package gioui

import (
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/crashlog"
)

// modal draws a panel over a dimmed window. A press outside the panel is
// reported through the returned bool; presses inside never reach the UI below.
func (a *App) modal(gtx layout.Context, width unit.Dp, top unit.Dp, content layout.Widget) (outside bool) {
	return a.panel(gtx, width, top, 20, 0, content)
}

// panel is modal with a choice of padding and, when height is set, a fixed
// panel height (shrunk to fit the window) that content must fill.
func (a *App) panel(gtx layout.Context, width, top, pad, height unit.Dp, content layout.Widget) (outside bool) {
	size := gtx.Constraints.Max
	scrim := a.col.Bg
	scrim.A = 190
	fill(gtx, scrim, size)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.scrim)
	area.Pop()
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.scrim, Kinds: pointer.Press}); !ok {
			break
		}
		outside = true
	}
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.panelTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	w := min(gtx.Dp(width), size.X-gtx.Dp(32))
	maxH := size.Y - gtx.Dp(top) - gtx.Dp(24)
	pgtx := gtx
	pgtx.Constraints = layout.Constraints{Max: image.Pt(w, maxH)}
	if height > 0 {
		h := min(gtx.Dp(height), maxH)
		pgtx.Constraints = layout.Constraints{Min: image.Pt(w, h), Max: image.Pt(w, h)}
	}
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(pad).Layout(pgtx, content)
	call := m.Stop()
	off := image.Pt((size.X-dims.Size.X)/2, gtx.Dp(top))
	defer op.Offset(off).Push(gtx.Ops).Pop()
	fillRound(gtx, mix(a.col.Bg, a.col.Panel, .8), dims.Size, gtx.Dp(14))
	panel := clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(14)).Push(gtx.Ops)
	event.Op(gtx.Ops, &a.panelTag)
	panel.Pop()
	call.Add(gtx.Ops)
	strokeRound(gtx, a.col.Border, dims.Size, gtx.Dp(14), gtx.Dp(1))
	return outside
}

// ---- notice ----------------------------------------------------------------

type noticeState struct {
	title, text string
	// copyText, when set, adds a Copy button that puts it on the clipboard.
	copyText string
	ok, copy widget.Clickable
	mono     bool
}

// showCrash tells the user the last run ended in a crash and where the report is.
func (a *App) showCrash(report, path string) {
	lines := strings.Split(strings.TrimSpace(crashlog.Excerpt(report, path)), "\n")
	shown := lines
	if len(shown) > 14 {
		shown = append(shown[:14:14], "…")
	}
	a.notice = &noticeState{
		title:    "Irkki closed unexpectedly last time",
		text:     "This is what it recorded. The full report is saved to " + path + ".1\n\n" + strings.Join(shown, "\n"),
		copyText: crashlog.Excerpt(report, path),
		mono:     true,
	}
}

func (a *App) showNotice(title, text string) { a.notice = &noticeState{title: title, text: text} }

func (a *App) layoutNotice(gtx layout.Context) {
	n := a.notice
	if n.ok.Clicked(gtx) {
		a.notice = nil
		a.wantFocus = true
		return
	}
	if n.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(n.copyText))})
	}
	width := unit.Dp(440)
	if n.mono {
		width = 760
	}
	if a.modal(gtx, width, 120, func(gtx layout.Context) layout.Dimensions {
		body := a.sans(14, a.col.Fg, n.text)
		if n.mono {
			body = a.mono(12, a.col.Fg, n.text)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.bold(16, a.col.Fg, n.title).Layout),
			layout.Rigid(spacer(0, 10)),
			layout.Rigid(body.Layout),
			layout.Rigid(spacer(0, 16)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return rightAlign(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.copyText == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 8}.Layout(gtx, a.button(&n.copy, "Copy", false))
						}),
						layout.Rigid(a.button(&n.ok, "OK", true)),
					)
				})
			}),
		)
	}) {
		a.notice = nil
		a.wantFocus = true
	}
}

// button draws a pill button.
func (a *App) button(c *widget.Clickable, label string, primary bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return a.clickable(gtx, c, 16, func(gtx layout.Context) layout.Dimensions {
			bg, fg := a.col.Hover, a.col.Fg
			if primary {
				bg, fg = a.col.Accent, a.col.Bg
			}
			if c.Hovered() && !primary {
				bg = mix(bg, a.col.Fg, .08)
			}
			return background(gtx, bg, 16, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 18, Right: 18, Top: 7, Bottom: 7}.Layout(gtx, a.bold(13, fg, label).Layout)
			})
		})
	}
}

// ---- switcher --------------------------------------------------------------

type switcherState struct {
	open    bool
	ed      widget.Editor
	sel     int
	results []bufferRef
	labels  []string
	rows    []widget.Clickable
}

func (a *App) openSwitcher() {
	s := &a.switcher
	s.open = true
	s.ed.SingleLine, s.ed.Submit = true, true
	s.ed.SetText("")
	s.sel = 0
	a.focusTag = &s.ed
}

func (a *App) closeSwitcher() {
	a.switcher.open = false
	a.wantFocus = true
}

// refreshSwitcher ranks all buffers against the query with core.RankFuzzy.
func (a *App) refreshSwitcher() {
	s := &a.switcher
	refs := a.allBuffers()
	labels := make([]string, len(refs))
	for i, r := range refs {
		labels[i] = r.net.Label() + " · " + r.name
	}
	order := core.RankFuzzy(s.ed.Text(), labels)
	s.results, s.labels = s.results[:0], s.labels[:0]
	for _, i := range order {
		s.results = append(s.results, refs[i])
		s.labels = append(s.labels, labels[i])
	}
	if len(s.rows) < len(s.results) {
		s.rows = append(s.rows, make([]widget.Clickable, len(s.results)-len(s.rows))...)
	}
	s.sel = min(max(s.sel, 0), max(len(s.results)-1, 0))
}

func (a *App) pickSwitcher(i int) {
	s := &a.switcher
	if i >= 0 && i < len(s.results) {
		r := s.results[i]
		a.closeSwitcher()
		a.selectBuffer(r.net, r.name)
		return
	}
	a.closeSwitcher()
}

func (a *App) layoutSwitcher(gtx layout.Context) {
	s := &a.switcher
	for {
		ev, ok := s.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			a.refreshSwitcher()
			a.pickSwitcher(s.sel)
			return
		case widget.ChangeEvent:
			s.sel = 0
		}
	}
	a.refreshSwitcher()
	if a.modal(gtx, 520, 110, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ed := material.Editor(a.th, &s.ed, "Switch to buffer…")
				ed.Font.Typeface = a.stack(monoTypeface)
				ed.TextSize = 15
				ed.Color, ed.HintColor, ed.SelectionColor = a.col.Fg, a.col.Muted, a.col.Lit
				return layout.Inset{Bottom: 10}.Layout(gtx, ed.Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) }),
			layout.Rigid(spacer(0, 6)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				n := min(len(s.results), 12)
				if n == 0 {
					return a.sans(14, a.col.Muted, "No matching buffer").Layout(gtx)
				}
				children := make([]layout.FlexChild, n)
				for i := 0; i < n; i++ {
					i := i
					children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.switcherRow(gtx, i) })
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
		)
	}) {
		a.closeSwitcher()
	}
}

func (a *App) switcherRow(gtx layout.Context, i int) layout.Dimensions {
	s := &a.switcher
	if s.rows[i].Clicked(gtx) {
		a.pickSwitcher(i)
	}
	r := s.results[i]
	b := r.net.State.Buffer(r.name)
	return s.rows[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		row := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return oneLine(a.mono(14, a.col.Fg, s.labels[i])).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.listPadlock(gtx, r.net, r.name) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case b.Highlights > 0:
							return a.badge(gtx, b.Highlights, true)
						case b.Unread > 0:
							return a.badge(gtx, b.Unread, false)
						}
						return layout.Dimensions{}
					}),
				)
			})
		}
		if i == s.sel {
			return background(gtx, a.col.Lit, 8, row)
		}
		return row(gtx)
	})
}
