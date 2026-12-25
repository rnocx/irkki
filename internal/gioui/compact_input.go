//go:build cgo && !ci

package gioui

import (
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// layoutCompactInput is the IRC-style input: one flat line with the nick as a
// prompt, and a thin status line under it. Enter sends, so there is no send
// button. It is the desktop setting "Compact input".
func (a *App) layoutCompactInput(gtx layout.Context) layout.Dimensions {
	return a.ordered().
		rigid(func(gtx layout.Context) layout.Dimensions {
			// A flat rule above the line stands in for the pill's outline and
			// turns to the accent colour while the field has focus.
			c := a.col.Border
			if gtx.Focused(&a.input) {
				c = a.col.Accent
			}
			h := max(1, gtx.Dp(1))
			fill(gtx, c, image.Pt(gtx.Constraints.Max.X, h))
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		}).
		rigid(a.compactPromptRow).
		rigid(a.compactStatus).
		layout(gtx, layout.Flex{Axis: layout.Vertical})
}

func (a *App) compactPromptRow(gtx layout.Context) layout.Dimensions {
	nick := ""
	if n, _ := a.currentBuffer(); n != nil {
		nick = n.State.Nick
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fill(gtx, mix(a.col.Bg, a.col.Panel, .5), gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.ordered().
					rigid(func(gtx layout.Context) layout.Dimensions {
						if nick == "" {
							return layout.Dimensions{}
						}
						l := a.mono(chatSize, a.col.Accent, nick+">")
						return layout.Inset{Right: 8}.Layout(gtx, oneLine(l).Layout)
					}).
					flexed(1, func(gtx layout.Context) layout.Dimensions {
						if gtx.Enabled() {
							a.stop(&a.input)
						}
						ed := material.Editor(a.th, &a.input, a.inputHint())
						ed.Font.Typeface = a.stack(monoTypeface)
						ed.TextSize = unit.Sp(chatSize)
						ed.Color = a.col.Fg
						ed.HintColor = a.col.Muted
						ed.SelectionColor = a.col.Lit
						return ed.Layout(gtx)
					}).
					rigid(spacer(8, 0)).
					rigid(func(gtx layout.Context) layout.Dimensions { return a.attachButtonSized(gtx, 20) }).
					layout(gtx, layout.Flex{Alignment: layout.Middle})
			})
		},
	)
}

// compactStatus is the line under the prompt: connection, buffer, channel
// modes, member count, away state and who is typing.
func (a *App) compactStatus(gtx layout.Context) layout.Dimensions {
	n, _ := a.currentBuffer()
	h := gtx.Dp(20)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, h)
	gtx.Constraints.Max.Y = h
	fill(gtx, a.col.Panel, gtx.Constraints.Min)
	if n == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	var parts []string
	if isChannel(a.sel.name) {
		parts = append(parts, a.sel.name)
		if f := n.State.Roster.ChannelFlags(a.sel.name); f != "" {
			parts = append(parts, "["+f+"]")
		}
		if m := len(n.State.Roster.Members(a.sel.name)); m > 0 {
			parts = append(parts, strconv.Itoa(m)+" members")
		}
	} else if a.sel.name != "Server" {
		parts = append(parts, a.sel.name)
	}
	if n.Away {
		parts = append(parts, "away")
	}
	typing := n.TypingLine(a.sel.name, time.Now())
	dot := a.col.Muted
	if n.Ready {
		dot = a.col.ANSI[2]
	}
	return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.ordered().
			rigid(func(gtx layout.Context) layout.Dimensions {
				d := gtx.Dp(7)
				defer clip.Ellipse{Max: image.Pt(d, d)}.Push(gtx.Ops).Pop()
				fill(gtx, dot, image.Pt(d, d))
				return layout.Dimensions{Size: image.Pt(d, d)}
			}).
			rigid(spacer(6, 0)).
			rigid(oneLine(a.sans(11, a.col.Muted, n.Profile.Name+"  "+strings.Join(parts, "  "))).Layout).
			flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}).
			rigid(func(gtx layout.Context) layout.Dimensions {
				if typing == "" {
					return layout.Dimensions{}
				}
				return oneLine(a.sans(11, a.col.Muted, typing)).Layout(gtx)
			}).
			layout(gtx, layout.Flex{Alignment: layout.Middle})
	})
}
