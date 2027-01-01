//go:build cgo && !ci

package gioui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// dialogState is a small, general overlay: a title, a few paragraphs, an
// optional read-only preview, form rows and a row of buttons. The paste guard,
// upload review, link preview and similar confirmations are all built from it.
type dialogState struct {
	extra   layout.Widget
	title   string
	paras   []string
	preview string
	list    widget.List
	rows    []*dlgRow
	actions []*dlgAction
	err     string
	// progress, when shown, is a bar from 0 to 1.
	progress     float32
	showProgress bool
	width        unit.Dp
	scrollRows   bool    // rows scroll inside a fixed-height area, for long lists
	rowsMax      unit.Dp // height of that area; zero means 300
	rowList      widget.List
	tall         bool // a taller preview area, for source code
	// image, when set, is drawn under the paragraphs, scaled down to fit.
	image   image.Image
	imageOp paint.ImageOp
	// refresh, when set, runs before every layout to recompute text.
	refresh func()
	// onClose runs for Escape and a click outside the panel.
	onClose func()
}

type dlgAction struct {
	label    string
	primary  bool
	disabled bool
	run      func()
	btn      widget.Clickable
}

// dlgRow is one labelled line of a dialog: a text field, a choice or a check box.
type dlgRow struct {
	label   string
	ed      *widget.Editor
	hint    string
	choices []string
	sel     int
	onPick  func(int)
	check   *widget.Bool
	text    string // checkbox label
}

func (a *App) openDialog(d *dialogState) {
	if d.width == 0 {
		d.width = 640
	}
	d.list.Axis = layout.Vertical
	a.dlg = d
	for _, r := range d.rows {
		if r.ed != nil {
			a.focusTag = r.ed
			break
		}
	}
}

func (a *App) closeDialog() {
	if a.dlg != nil {
		a.dlg = nil
		a.wantFocus = true
	}
}

// dismissDialog is Escape: it runs the dialog's own close handler.
func (a *App) dismissDialog() {
	d := a.dlg
	if d == nil {
		return
	}
	if d.onClose != nil {
		d.onClose()
	}
	if a.dlg == d {
		a.closeDialog()
	}
}

func textRow(label, hint string, secret bool, initial string) *dlgRow {
	r := &dlgRow{label: label, hint: hint, ed: new(widget.Editor)}
	r.ed.SingleLine, r.ed.Submit = true, true
	if secret {
		r.ed.Mask = '•'
	}
	r.ed.SetText(initial)
	return r
}

func (a *App) layoutDialog(gtx layout.Context) {
	d := a.dlg
	if d.refresh != nil {
		d.refresh()
	}
	// Enter in a field moves to the next one, and from the last one runs the
	// dialog's main button.
	var enter *dlgRow
	for _, r := range d.rows {
		if r.ed != nil {
			for {
				ev, ok := r.ed.Update(gtx)
				if !ok {
					break
				}
				if _, is := ev.(widget.SubmitEvent); is {
					enter = r
				}
			}
		}
	}
	if enter != nil {
		a.quiet()
		next := false
		for _, r := range d.rows {
			if next && r.ed != nil {
				a.focusTag = r.ed
				enter = nil
				break
			}
			next = next || r == enter
		}
		if enter != nil {
			a.quiet()
			for _, act := range d.actions {
				if act.primary && !act.disabled {
					act.run()
					break
				}
			}
			if a.dlg != d {
				return
			}
		}
	}
	for _, act := range d.actions {
		if !act.disabled && act.btn.Clicked(gtx) {
			act.run()
			if a.dlg != d {
				return
			}
		}
	}
	if a.modal(gtx, d.width, 70, func(gtx layout.Context) layout.Dimensions {
		var items []layout.Widget
		items = append(items, a.bold(16, a.col.Fg, d.title).Layout)
		if d.image != nil {
			items = append(items, spacer(0, 10), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(320))
				return widget.Image{Src: d.imageOp, Fit: widget.ScaleDown, Position: layout.W}.Layout(gtx)
			})
		}
		for _, p := range d.paras {
			items = append(items, spacer(0, 8), a.sans(13, a.col.Muted, p).Layout)
		}
		if d.preview != "" {
			items = append(items, spacer(0, 10), a.previewBox(d))
		}
		items = append(items, spacer(0, 12))
		if d.scrollRows {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				h := gtx.Dp(300)
				if d.rowsMax > 0 {
					h = gtx.Dp(d.rowsMax)
				}
				// Leave room for the buttons under the rows.
				gtx.Constraints.Max.Y = max(0, min(gtx.Constraints.Max.Y-gtx.Dp(60), h))
				d.rowList.Axis = layout.Vertical
				return a.list(gtx, &d.rowList, len(d.rows), func(gtx layout.Context, i int) layout.Dimensions {
					return a.dialogRow(d.rows[i])(gtx)
				})
			})
		} else {
			for _, r := range d.rows {
				r := r
				items = append(items, a.dialogRow(r))
			}
		}
		if d.extra != nil {
			items = append(items, d.extra)
		}
		if d.showProgress {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					pb := material.ProgressBar(a.th, d.progress)
					pb.Color, pb.TrackColor = a.col.Accent, a.col.Hover
					return pb.Layout(gtx)
				})
			})
		}
		if d.err != "" {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 10}.Layout(gtx, a.sans(13, a.col.ANSI[1], d.err).Layout)
			})
		}
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 2*len(d.actions))
			for i, act := range d.actions {
				act := act
				if i > 0 {
					children = append(children, layout.Rigid(spacer(8, 0)))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if act.disabled {
						gtx = gtx.Disabled()
						return layout.Inset{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return background(gtx, mix(a.col.Hover, a.col.Bg, .5), 16, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: 18, Right: 18, Top: 7, Bottom: 7}.Layout(gtx, a.bold(13, a.col.Muted, act.label).Layout)
							})
						})
					}
					return a.button(&act.btn, act.label, act.primary)(gtx)
				}))
			}
			return rightAlign(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, children...)
			})
		})
		children := make([]layout.FlexChild, len(items))
		for i, it := range items {
			children[i] = layout.Rigid(it)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}) {
		a.dismissDialog()
	}
}

// previewBox shows read-only monospace text in a framed, scrolling area.
func (a *App) previewBox(d *dialogState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		maxH := gtx.Dp(190)
		if d.tall {
			maxH = gtx.Dp(420)
		}
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, maxH)
		return background(gtx, mix(a.col.Bg, a.col.Fg, .06), 8, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return material.List(a.th, &d.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return a.mono(12, a.col.Fg, d.preview).Layout(gtx)
				})
			})
		})
	}
}

func (a *App) dialogRow(r *dlgRow) layout.Widget {
	switch {
	case r.ed != nil:
		return a.formRow(r.label, a.field(r.ed, r.hint))
	case r.check != nil:
		return a.formRow(r.label, a.check(r.check, r.text))
	}
	return a.formRow(r.label, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(r.choices))
		for i, c := range r.choices {
			i, c := i, c
			children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				clicked, dims := a.chip(gtx, "dlg:"+r.label+":"+c, c, r.sel == i)
				if clicked && r.sel != i {
					r.sel = i
					if r.onPick != nil {
						r.onPick(i)
					}
				}
				return dims
			})
		}
		return layout.Flex{}.Layout(gtx, children...)
	})
}
