//go:build cgo && !ci

package gioui

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Keyboard focus.
//
// Every control is a Tab stop: each frame, a widget that takes the keyboard
// records itself with stop as it is drawn, and Tab walks that record. Where
// Gio draws in another order than the eye reads (a Flex draws its rigid
// children first) the layout is built with ordered, which puts the stops back.
// Lists only draw the rows on screen, so those that hold controls are drawn
// with list, and Tab scrolls them as it goes.

// listLevel is one scrolling list around a stop: the list, the item of it
// that holds the stop and how many items it has.
type listLevel struct {
	list    *widget.List
	item, n int
}

// listEntry stands in the record for a list none of whose rows on screen hold
// a control, while others are out of view. It never takes the focus; walking
// onto it scrolls through the list.
type listEntry struct{ list *widget.List }

// tabSeek is a Tab press still on its way: the list is being scrolled towards
// the next control.
type tabSeek struct {
	level   listLevel // the item to look for, or past in the direction
	back    bool
	outside any            // where to go when the list has nothing further
	around  []*widget.List // lists the walk is already in, outside this one
	steps   int
}

// stop records a control as a Tab stop, in drawing order.
func (a *App) stop(tag any) {
	if slices.Contains(a.stops, tag) {
		return
	}
	a.stops = append(a.stops, tag)
	if len(a.listStack) > 0 {
		a.stopAt[tag] = slices.Clone(a.listStack)
	}
}

// capture draws f and returns the stops it recorded, taking them out of the
// record so the caller can put them where they belong.
func (a *App) capture(f func()) []any {
	saved := a.stops
	a.stops = nil
	f()
	got := a.stops
	a.stops = saved
	return got
}

func (a *App) addStops(stops []any) {
	for _, s := range stops {
		if !slices.Contains(a.stops, s) {
			a.stops = append(a.stops, s)
		}
	}
}

// ordered is a Flex whose Tab stops follow the order of its children.
type ordered struct {
	a    *App
	kids []layout.FlexChild
	got  []*[]any
}

func (a *App) ordered() *ordered { return &ordered{a: a} }

func (o *ordered) keep(w layout.Widget) layout.Widget {
	slot := new([]any)
	o.got = append(o.got, slot)
	return func(gtx layout.Context) (d layout.Dimensions) {
		*slot = o.a.capture(func() { d = w(gtx) })
		return d
	}
}

func (o *ordered) rigid(w layout.Widget) *ordered {
	o.kids = append(o.kids, layout.Rigid(o.keep(w)))
	return o
}

func (o *ordered) flexed(weight float32, w layout.Widget) *ordered {
	o.kids = append(o.kids, layout.Flexed(weight, o.keep(w)))
	return o
}

func (o *ordered) layout(gtx layout.Context, f layout.Flex) layout.Dimensions {
	d := f.Layout(gtx, o.kids...)
	for _, s := range o.got {
		o.a.addStops(*s)
	}
	return d
}

// list is material.List for rows that hold controls.
func (a *App) list(gtx layout.Context, l *widget.List, n int, item layout.ListElement) layout.Dimensions {
	return a.listOf(gtx, l, n, item, func(gtx layout.Context, item layout.ListElement) layout.Dimensions {
		return material.List(a.th, l).Layout(gtx, n, item)
	})
}

// listOf is list for a list that draw lays out some other way.
func (a *App) listOf(gtx layout.Context, l *widget.List, n int, item layout.ListElement, draw func(layout.Context, layout.ListElement) layout.Dimensions) layout.Dimensions {
	before, depth := len(a.stops), len(a.listStack)
	a.listStack = append(a.listStack, listLevel{list: l, n: n})
	// A list scrolled to its end lays items out backwards from there, so the
	// stops are collected per item and recorded in the items' order.
	rows := map[int][]any{}
	var drawn []int
	d := draw(gtx, func(gtx layout.Context, i int) (d layout.Dimensions) {
		a.listStack[depth].item = i
		drawn = append(drawn, i)
		rows[i] = a.capture(func() { d = item(gtx, i) })
		return d
	})
	a.listStack = a.listStack[:depth]
	slices.Sort(drawn)
	for _, i := range slices.Compact(drawn) {
		a.addStops(rows[i])
	}
	if gtx.Enabled() && len(a.stops) == before && n > 0 && (l.Position.Count < n || l.Position.Offset > 0) {
		entry := listEntry{l}
		a.stops = append(a.stops, entry)
		a.stopAt[entry] = append(slices.Clone(a.listStack), listLevel{l, l.Position.First, n})
	}
	return d
}

func (a *App) levelOf(tag any, l *widget.List) (listLevel, bool) {
	for _, lv := range a.stopAt[tag] {
		if lv.list == l {
			return lv, true
		}
	}
	return listLevel{}, false
}

// itemShown reports whether an item of a list was drawn in full.
func itemShown(l *widget.List, i int) bool {
	p := l.Position
	last := p.First + p.Count - 1
	return i >= p.First && i <= last && !(i == p.First && p.Offset > 0) && !(i == last && p.OffsetLast < 0)
}

// revealItem scrolls a list as little as it takes to show an item.
func revealItem(l *widget.List, i int) {
	p := &l.Position
	switch {
	case p.Count == 0 || itemShown(l, i):
	case i == p.First+p.Count-1 && i != p.First && p.OffsetLast < 0:
		p.Offset -= p.OffsetLast
		p.BeforeEnd = true
	default:
		l.ScrollTo(i)
	}
}

// reveal scrolls every list around a stop so that it is in view.
func (a *App) reveal(tag any) {
	for _, lv := range a.stopAt[tag] {
		revealItem(lv.list, lv.item)
	}
}

// focusStop asks for the focus on a recorded stop.
func (a *App) focusStop(tag any) {
	a.reveal(tag)
	a.focusTag, a.focusRetry = tag, 4 // it may not be drawn until a list has scrolled
	if ed, ok := tag.(*widget.Editor); ok && ed.SingleLine && ed != &a.input {
		ed.SetCaret(ed.Len(), 0) // arriving by Tab selects the whole value
	}
}

// tabStop moves the keyboard focus to the next (or previous) control of the
// open overlay, or of the window when there is none, in reading order, and
// wraps around at the ends.
func (a *App) tabStop(gtx layout.Context, back bool) {
	a.kbd, a.seek = true, nil
	stops := a.lastStops
	n := len(stops)
	cur := -1
	for i, t := range stops {
		// A press earlier in this frame has not moved the focus yet.
		if _, entry := t.(listEntry); !entry && (a.focusTag == nil && gtx.Focused(t) || a.focusTag == t) {
			cur = i
		}
	}
	if cur < 0 && !a.overlayOpen() {
		a.focusStop(&a.input) // the window's home
		return
	}
	if n == 0 {
		return
	}
	step := 1
	if back {
		step = n - 1
	}
	if cur < 0 {
		first := 0
		if back {
			first = n - 1
		}
		a.walkTo(stops[first], nil, back, step)
		return
	}
	from := stops[cur]
	in := a.listsOf(from)
	next := (cur + step) % n
	chain := a.stopAt[from]
	if len(chain) > 0 {
		lv := chain[len(chain)-1] // the innermost list
		at := next
		_, stays := a.levelOf(stops[next], lv.list)
		wrapped := !back && next <= cur || back && next >= cur
		if !stays || wrapped {
			more := !back && lv.item < lv.n-1 || back && lv.item > 0
			if more {
				var outside any
				for k := 1; k < n; k++ {
					t := stops[(cur+k*step)%n]
					if _, in := a.levelOf(t, lv.list); !in {
						outside = t
						break
					}
				}
				to := lv.item + 1
				if back {
					to = lv.item - 1
				}
				a.startSeek(listLevel{lv.list, to, lv.n}, back, outside, in[:len(in)-1])
				return
			}
			if stays { // the list is everything there is: start it again
				in = in[:len(in)-1]
			}
		}
		next = at
	}
	a.walkTo(stops[next], in, back, step)
}

// listsOf is the lists around a stop, outermost first.
func (a *App) listsOf(tag any) []*widget.List {
	var out []*widget.List
	for _, lv := range a.stopAt[tag] {
		out = append(out, lv.list)
	}
	return out
}

// walkTo moves to target from a stop inside the given lists. A list being
// entered is started from its near end, however it was left scrolled.
func (a *App) walkTo(target any, in []*widget.List, back bool, step int) {
	_, entry := target.(listEntry)
	for _, lv := range a.stopAt[target] {
		if slices.Contains(in, lv.list) {
			continue
		}
		edge := 0
		if back {
			edge = lv.n - 1
		}
		if entry || lv.item != edge && !itemShown(lv.list, edge) {
			around := a.listsOf(target)
			a.startSeek(listLevel{lv.list, edge, lv.n}, back, a.outsideOf(target, lv.list, step), around[:slices.Index(around, lv.list)])
			return
		}
	}
	if !entry {
		a.focusStop(target)
	}
}

// outsideOf is the first stop after target, in the direction of the walk,
// that is not in the list.
func (a *App) outsideOf(target any, l *widget.List, step int) any {
	n := len(a.lastStops)
	at := slices.Index(a.lastStops, target)
	for k := 1; k < n && at >= 0; k++ {
		t := a.lastStops[(at+k*step)%n]
		if _, in := a.levelOf(t, l); !in {
			return t
		}
	}
	return nil
}

func (a *App) startSeek(lv listLevel, back bool, outside any, around []*widget.List) {
	a.seek = &tabSeek{level: lv, back: back, outside: outside, around: around}
	revealItem(lv.list, lv.item)
}

// finishSeek runs after a frame is drawn: it takes the focus to the control
// the list has scrolled into the record, or scrolls on.
func (a *App) finishSeek(gtx layout.Context) {
	s := a.seek
	if s == nil {
		return
	}
	gtx.Execute(op.InvalidateCmd{})
	l, p := s.level.list, s.level.list.Position
	drawn := s.level.item >= p.First && s.level.item < p.First+p.Count
	for k := range a.lastStops {
		i := k
		if s.back {
			i = len(a.lastStops) - 1 - k
		}
		t := a.lastStops[i]
		if _, entry := t.(listEntry); entry {
			continue
		}
		lv, in := a.levelOf(t, l)
		if in && drawn && (!s.back && lv.item >= s.level.item || s.back && lv.item <= s.level.item) {
			a.seek = nil
			a.focusStop(t)
			return
		}
	}
	s.steps++
	next := s.level.item
	switch {
	case !drawn: // not scrolled there yet
	case s.back:
		next = min(next, p.First) - 1
	default:
		next = max(next+1, p.First+p.Count)
	}
	if next < 0 || next >= s.level.n || s.steps > s.level.n+4 {
		a.seek = nil
		if s.outside != nil {
			step := 1
			if s.back {
				step = len(a.lastStops) - 1
			}
			a.walkTo(s.outside, s.around, s.back, step)
		}
		return
	}
	s.level.item = next
	revealItem(l, next)
}

// overlayID tells the open overlays apart, so that a keyboard user lands in
// one as it opens. It is nil with none open.
func (a *App) overlayID() any {
	switch {
	case a.prompt != nil:
		return a.prompt
	case a.menu != nil:
		return a.menu
	case a.browser.open:
		return "browser"
	case a.netstat.open:
		return "netstat"
	case a.dlg != nil:
		return a.dlg
	case a.scripts.ui.open:
		return "scripts"
	case a.settings.open:
		return "settings"
	case a.search.open:
		return "search"
	case a.notice != nil:
		return a.notice
	case a.connect.open:
		return "connect"
	case a.switcher.open:
		return "switcher"
	}
	return nil
}

// endStops closes the record of a drawn frame.
func (a *App) endStops(gtx layout.Context) {
	a.lastStops = append(a.lastStops[:0], a.stops...)
	a.finishSeek(gtx)
	id := a.overlayID()
	switch {
	case id != a.overlaySeen:
		a.overlaySeen, a.landing = id, id != nil && a.kbd
		if a.landing {
			gtx.Execute(op.InvalidateCmd{})
		}
	case a.landing:
		// The second frame of an overlay has only its own controls recorded.
		a.landing = false
		if a.focusTag == nil && len(a.lastStops) > 0 {
			for _, t := range a.lastStops {
				if _, entry := t.(listEntry); !entry && gtx.Focused(t) {
					return
				}
			}
			if _, entry := a.lastStops[0].(listEntry); !entry {
				a.focusStop(a.lastStops[0])
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
}

// focusRing marks the control that has the keyboard: the accent around its
// edge, and the window colour inside that so it also shows on an accent fill.
func (a *App) focusRing(gtx layout.Context, tag any, size image.Point, radius unit.Dp) {
	if !gtx.Focused(tag) {
		return
	}
	outer, inner := max(2, gtx.Dp(2)), max(1, gtx.Dp(1))
	ring := func(in, width int, c color.NRGBA) {
		r := image.Rect(in, in, size.X-in, size.Y-in)
		if r.Dx() <= width || r.Dy() <= width {
			return
		}
		rr := clip.UniformRRect(r, max(0, min(gtx.Dp(radius)-in, r.Dy()/2)))
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(width)}.Op())
	}
	ring(outer/2, outer, a.col.Accent)
	ring(outer+inner/2, inner, a.col.Bg)
}

// clickable is btn.Layout for a button that takes the keyboard: a Tab stop,
// pressed with Space or Enter, with a focus ring of the given corner radius.
func (a *App) clickable(gtx layout.Context, btn *widget.Clickable, radius unit.Dp, w layout.Widget) layout.Dimensions {
	if gtx.Enabled() {
		a.stop(btn)
	}
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		d := w(gtx)
		a.focusRing(gtx, btn, d.Size, radius)
		return d
	})
}

// tabKey handles Tab outside an overlay's own rules: in the message box it
// completes, and from an empty box, or anywhere else, it walks the controls.
func (a *App) tabKey(gtx layout.Context, ke key.Event) {
	back := ke.Modifiers.Contain(key.ModShift)
	if gtx.Focused(&a.input) && a.input.Text() != "" {
		a.tabComplete(back)
		return
	}
	a.tabStop(gtx, back)
}
