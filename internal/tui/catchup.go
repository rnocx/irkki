package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

type panelKind int

const (
	panelClosed panelKind = iota
	panelUnread
	panelMentions
	panelSaved
	panelNick
)

// References stay in memory and point at the original buffer, even for
// identically named channels on two different networks.
type lineRef struct {
	target selection
	key    string
}

type catchRow struct {
	ref       lineRef
	entry     core.Entry
	highlight bool
}

type panelHit struct {
	x, y, width int
	run         func()
}

type classicPanel struct {
	choices    []string
	binding    int64
	kind       panelKind
	box        *tview.Box
	nick       string
	source     selection
	generation int
	rows       []catchRow
	pos        int
	hits       []panelHit
}

func (a *app) savedRef(i int) lineRef {
	c := a.transcript()
	return lineRef{a.selected, entryKey(c.entries[c.rows[i].index])}
}

func (a *app) toggleSaved(i int) {
	c := a.transcript()
	if c == nil || i < 0 || i >= len(c.rows) {
		return
	}
	r := c.rows[i]
	if r.end > r.index+1 {
		a.jumpResult(a.selected, entryKey(c.entries[r.index]))
		return
	}
	ref := a.savedRef(i)
	if k := slices.Index(a.chrome.saved, ref); k >= 0 {
		a.chrome.saved = slices.Delete(a.chrome.saved, k, k+1)
	} else {
		a.chrome.saved = append([]lineRef{ref}, a.chrome.saved...)
	}
	a.render()
}

func (a *app) drawSaved(screen tcell.Screen, f chatFrame) {
	c := a.transcript()
	gap := len(a.clockFormat())
	if c == nil || len(a.chrome.saved) == 0 || f.w <= gap {
		return
	}
	marked := make(map[string]bool)
	for _, ref := range a.chrome.saved {
		if ref.target == a.selected {
			marked[ref.key] = true
		}
	}
	if len(marked) == 0 {
		return
	}
	top, _ := a.chat.GetScrollOffset()
	for _, r := range c.rows {
		y := r.start - top
		if y >= f.h {
			break
		}
		if y < 0 || !marked[entryKey(c.entries[r.index])] {
			continue
		}
		_, _, style, _ := screen.GetContent(f.x+gap, f.y+y)
		screen.SetContent(f.x+gap, f.y+y, '★', nil, style.Foreground(a.rankColor(3)).Bold(true))
	}
}

// Resolve marks in one pass per bookmarked buffer. Do not retain messages
// after they fall out of scrollback or the buffer closes.
func (a *app) resolveSaved() []catchRow {
	if len(a.chrome.saved) == 0 {
		return nil
	}
	wanted := make(map[lineRef]core.Entry, len(a.chrome.saved))
	targets := make(map[selection]bool)
	for _, ref := range a.chrome.saved {
		wanted[ref] = core.Entry{}
		targets[ref.target] = true
	}
	for s := range targets {
		if !a.selectionExists(s) || s.n.closed.Has(s.n.state.Roster, s.name) {
			continue
		}
		for _, e := range s.n.state.Buffer(s.name).Entries {
			ref := lineRef{s, entryKey(e)}
			if _, ok := wanted[ref]; ok {
				wanted[ref] = e
			}
		}
	}
	var rows []catchRow
	kept := a.chrome.saved[:0]
	for _, ref := range a.chrome.saved {
		e := wanted[ref]
		if e == (core.Entry{}) {
			continue
		}
		kept = append(kept, ref)
		if a.chrome.panel.kind == panelSaved {
			rows = append(rows, catchRow{ref, e, e.Highlight})
		}
	}
	clear(a.chrome.saved[len(kept):])
	a.chrome.saved = kept
	return rows
}

// Skip virtual aggregates so that each result jumps directly to its source.
func (a *app) catchRows(kind panelKind) []catchRow {
	var rows []catchRow
	for _, s := range a.jumpList() {
		if !a.catchUpIncludes(s) {
			continue
		}
		b := s.n.state.Buffer(s.name)
		if kind == panelUnread && !a.badgeShown(s.n, b) {
			continue
		}
		hidden := a.eventsHidden(s)
		muted := s.n.profile.BufferFlag(s.n.state.Roster, s.name, core.FlagMute)
		row := catchRow{ref: lineRef{target: s}, highlight: b.Highlights > 0}
		for _, e := range b.Entries {
			if kind == panelMentions {
				if e.Highlight && e.Kind == core.EventNone {
					rows = append(rows, catchRow{lineRef{s, entryKey(e)}, e, true})
				}
				continue
			}
			if e.Unread && (!muted || e.Highlight) && !(hidden && e.Kind.Hideable()) {
				row.ref.key = entryKey(e)
				row.entry = e
				break
			}
		}
		// A relay hotlist can include unread lines older than loaded history.
		if kind == panelUnread {
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].highlight != rows[j].highlight {
			return rows[i].highlight
		}
		return rows[i].entry.At.After(rows[j].entry.At)
	})
	return rows
}

func (a *app) showPanel(kind panelKind, nick string) {
	a.clearChatSelection()
	p := &a.chrome.panel
	p.kind, p.nick, p.pos, p.source = kind, nick, 0, a.selected
	p.hits = nil
	if kind == panelNick {
		p.choices = nicknameChoices(a.selected, nick)
		if a.selected.n != nil {
			p.binding = int64(a.selected.n.remote[a.selected.name])
		}
	}
	p.rows = nil
	if a.selected.n != nil {
		p.generation = a.selected.n.generation
	}
	if p.box == nil {
		p.box = tview.NewBox().SetDrawFunc(a.drawPanel)
	}
	a.relayout()
	a.render()
	if kind == panelClosed {
		if a.chrome.cursor != "" {
			a.ui.SetFocus(a.chat)
		} else {
			a.ui.SetFocus(a.input)
		}
	} else {
		a.ui.SetFocus(p.box)
	}
}

func (a *app) refreshPanel() {
	p := &a.chrome.panel
	if p.kind == panelNick && p.source != a.selected {
		p.kind = panelClosed
		a.relayout()
		a.ui.SetFocus(a.input)
	}
	saved := a.resolveSaved()
	if p.kind == panelClosed || p.kind == panelNick {
		return
	}
	var ref lineRef
	if p.pos < len(p.rows) {
		ref = p.rows[p.pos].ref
	}
	if p.kind == panelSaved {
		p.rows = saved
	} else {
		p.rows = a.catchRows(p.kind)
	}
	for i, r := range p.rows {
		if r.ref == ref {
			p.pos = i
			break
		}
	}
	p.pos = min(p.pos, max(0, len(p.rows)-1))
}

func (a *app) activateCatch(row catchRow) {
	a.showPanel(panelClosed, "")
	if !a.selectionExists(row.ref.target) {
		a.message("Buffer closed")
		return
	}
	a.jumpTo(row.ref.target)
	if row.ref.key != "" {
		a.jumpResult(row.ref.target, row.ref.key)
	}
}

var nickChoices = []string{"Address", "Query", "WHOIS", "Find lines"}

func (a *app) runNickAction(i int) {
	p := &a.chrome.panel
	if i < 0 || i >= len(p.choices) {
		return
	}
	chosen := p.choices[i]
	name := p.nick
	valid := a.selected == p.source && a.selected.n != nil && a.selected.n.generation == p.generation
	if valid && p.source.n.profile.Backend == "irkki" {
		valid = int64(p.source.n.remote[p.source.name]) == p.binding && slices.Contains(nicknameChoices(p.source, name), chosen)
	}
	a.showPanel(panelClosed, "")
	if !valid || name == "" || strings.ContainsAny(name, " ,:\r\n\t\x00\x01") {
		a.message("Select a nickname again")
		return
	}
	a.performNickAction(chosen, name)
}

func (a *app) performNickAction(chosen, name string) {
	switch chosen {
	case "Copy":
		a.copyTerminalText(clean(name), "Nickname copied")
	case "Address":
		a.input.SetText(clean(name) + ": " + a.input.GetText())
		a.ui.SetFocus(a.input)
	case "Query":
		a.send("/query " + name)
	case "WHOIS":
		a.send("/whois " + name)
	case "Find lines":
		a.findAuthor(name)
	case "Op", "Deop", "Voice", "Devoice", "Kick":
		a.send("/" + strings.ToLower(chosen) + " " + name)
	}
}

func (a *app) panelKey(e *tcell.EventKey) bool {
	p := &a.chrome.panel
	if p.kind == panelClosed {
		return false
	}
	if e.Key() == tcell.KeyEscape {
		a.showPanel(panelClosed, "")
		return true
	}
	if a.ui.GetFocus() != p.box {
		return false
	}
	n := len(p.rows)
	if p.kind == panelNick {
		n = len(p.choices)
	}
	switch e.Key() {
	case tcell.KeyLeft, tcell.KeyRight, tcell.KeyTab, tcell.KeyBacktab:
		delta := 1
		if e.Key() == tcell.KeyLeft || e.Key() == tcell.KeyBacktab {
			delta = -1
		}
		if p.kind == panelNick {
			p.pos = (p.pos + delta + n) % n
		} else if a.visual.CatchUp {
			a.showPanel(1+(p.kind-1+panelKind(delta)+3)%3, "")
		}
	case tcell.KeyDown, tcell.KeyUp:
		if n > 0 {
			delta := 1
			if e.Key() == tcell.KeyUp {
				delta = -1
			}
			p.pos = (p.pos + delta + n) % n
		}
	case tcell.KeyEnter:
		if p.kind == panelNick {
			a.runNickAction(p.pos)
		} else if n > 0 {
			a.activateCatch(p.rows[p.pos])
		}
	case tcell.KeyDelete:
		if p.kind == panelSaved && n > 0 {
			ref := p.rows[p.pos].ref
			a.chrome.saved = slices.DeleteFunc(a.chrome.saved, func(r lineRef) bool { return r == ref })
			a.render()
		}
	default:
		return false
	}
	return true
}

func (a *app) panelClick(x, y int) bool {
	p := &a.chrome.panel
	if p.kind == panelClosed || !p.box.InRect(x, y) {
		return false
	}
	for _, hit := range p.hits {
		if y == hit.y && x >= hit.x && x < hit.x+hit.width {
			hit.run()
			break
		}
	}
	return true
}

func (a *app) drawPanel(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
	p := &a.chrome.panel
	p.hits = nil
	if w < 1 || h < 1 {
		return x, y, w, h
	}
	fill := func(row int) {
		for col := x; col < x+w; col++ {
			screen.SetContent(col, row, ' ', nil, a.selectedStyle())
		}
	}
	fill(y)
	button := func(col, row int, label string, active bool, run func()) {
		width := min(cellWidth(label), x+w-col)
		if width <= 0 {
			return
		}
		color := a.accentColor()
		if active {
			color = a.rankColor(3)
			label = "[::bu]" + label + "[-::BU]"
		}
		tview.Print(screen, label, col, row, width, tview.AlignLeft, color)
		p.hits = append(p.hits, panelHit{col, row, width, run})
	}
	button(x+w-1, y, "×", false, func() { a.showPanel(panelClosed, "") })
	if p.kind == panelNick {
		s := p.source
		prefix := core.HighestPrefix(s.n.state.Roster.Prefix(s.name, p.nick))
		title := prefix + p.nick + "  " + a.mentionSource(s.n, s.name)
		tview.Print(screen, tview.Escape(clean(title)), x+1, y, max(0, w-3), tview.AlignLeft, a.accentColor())
		col, row := x+1, y+1
		for i, label := range p.choices {
			if col+len(label) > x+w && col > x+1 {
				col = x + 1
				row++
			}
			if row >= y+h {
				break
			}
			button(col, row, label, i == p.pos, func() { a.runNickAction(i) })
			col += len(label) + 2
		}
		return x, y, w, h
	}
	col := x + 1
	labels := []string{"Unread", "Mentions", "Saved"}
	if w < 28 {
		labels = []string{"New", "Hits", "Saved"}
	}
	for i, label := range labels {
		kind := panelKind(i + 1)
		if !a.visual.CatchUp && kind != panelSaved {
			continue
		}
		if kind == p.kind && w >= 34 {
			label += fmt.Sprintf(" %d", len(p.rows))
		}
		if col+len(label) >= x+w-1 {
			break
		}
		button(col, y, label, kind == p.kind, func() { a.showPanel(kind, "") })
		col += len(label) + 2
	}
	if len(p.rows) == 0 && h > 1 {
		empty := "All caught up"
		if p.kind == panelSaved {
			empty = "No saved lines"
		} else if p.kind == panelMentions {
			empty = "No mentions"
		}
		tview.Print(screen, empty, x+1, y+1, max(0, w-1), tview.AlignLeft, a.dimColor())
	}
	start := max(0, p.pos-h+2)
	for i := start; i < len(p.rows) && i < start+h-1; i++ {
		r := p.rows[i]
		row := y + 1 + i - start
		if i == p.pos {
			fill(row)
		}
		s := r.ref.target
		source := strings.ReplaceAll(a.mentionSource(s.n, s.name), " / ", "/")
		stamp := "--:--"
		text := "Open buffer for older messages"
		if r.ref.key != "" {
			stamp = r.entry.At.Local().Format("15:04")
			text = appearance.Plain(r.entry.Text)
		}
		color := a.accentColor()
		if r.highlight {
			color = a.rankColor(1)
		}
		sw := min(18, max(6, w/3), max(0, w-9))
		tview.Print(screen, stamp, x+1, row, min(5, max(0, w-1)), tview.AlignLeft, a.dimColor())
		tview.Print(screen, tview.Escape(clean(fitCells(source, sw))), x+7, row, sw, tview.AlignLeft, color)
		tview.Print(screen, tview.Escape(clean(text)), x+8+sw, row, max(0, w-8-sw), tview.AlignLeft, tc(a.palette.Foreground))
		p.hits = append(p.hits, panelHit{x, row, w, func() { a.activateCatch(r) }})
	}
	return x, y, w, h
}
