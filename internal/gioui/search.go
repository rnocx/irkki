//go:build cgo && !ci

package gioui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/remote"
)

// searchRow is one result line.
type searchRow struct {
	where string // "Network/#channel" for history hits, empty for the buffer
	text  string
	at    time.Time
	net   *network
	name  string
	entry core.Entry // the line, for find-in-buffer; opened by key, not position, because lines can be trimmed or folded
	found bool       // entry is set (a find-in-buffer row)
}

// searchState is the search overlay: /search over the saved log and Ctrl+F
// inside the current buffer share it.
type searchState struct {
	remote  bool
	open    bool
	history bool // true: /search over the log, false: find in this buffer
	ed      widget.Editor
	list    widget.List
	rows    []searchRow
	title   string
	status  string
	busy    bool
	gen     int
	closeB  widget.Clickable
}

// searchFunc runs a log search. Tests and the demo replace it.
type searchFunc func(core.SearchSpec, []core.SearchNet) ([]core.SearchHit, error)

func (a *App) openSearch(historyMode bool, query string) {
	s := &a.search
	s.gen++
	s.remote = false
	s.open, s.history = true, historyMode
	s.ed.SingleLine, s.ed.Submit = true, true
	s.ed.SetText(query)
	s.ed.SetCaret(len([]rune(query)), len([]rune(query)))
	s.list.Axis = layout.Vertical
	s.rows, s.status, s.busy = nil, "", false
	if historyMode {
		s.title = "Search saved history"
		s.status = core.SearchUsage
		if query != "" {
			a.runHistorySearch(query)
		}
	} else {
		s.title = "Find in this buffer"
		a.runFind()
	}
	a.focusTag = &s.ed
}

func (a *App) closeSearch() {
	a.search.gen++
	a.search.open = false
	a.wantFocus = true
}

// runFind lists the lines of the current buffer that contain every word typed.
func (a *App) runFind() {
	s := &a.search
	s.rows = nil
	n, b := a.currentBuffer()
	words := strings.Fields(strings.ToLower(s.ed.Text()))
	if a.onConsole() {
		for _, l := range a.consoleLines() {
			if text := formatPlain(l.Entry, l.Tag); containsAll(text, words) && len(words) > 0 {
				s.rows = append(s.rows, searchRow{text: text, at: l.At, name: consoleView, entry: l.Entry, found: true})
			}
		}
		s.status = fmt.Sprintf("%d match(es) in %s", len(s.rows), a.bufferLabel())
		return
	}
	if b == nil || len(words) == 0 {
		s.status = "Type words to find in " + a.bufferLabel()
		return
	}
	for _, e := range b.Entries {
		plain := strings.ToLower(formatPlain(e, ""))
		match := true
		for _, w := range words {
			match = match && strings.Contains(plain, w)
		}
		if match {
			s.rows = append(s.rows, searchRow{text: formatPlain(e, ""), at: e.At, net: n, name: a.sel.name, entry: e, found: true})
		}
	}
	s.status = fmt.Sprintf("%d match(es) in %s", len(s.rows), a.bufferLabel())
}

func (a *App) bufferLabel() string {
	if a.onConsole() {
		return "Irkki"
	}
	if n, _ := a.currentBuffer(); n != nil {
		return a.sel.name
	}
	return "Mentions"
}

// runHistorySearch parses args as /search does and runs it off the UI goroutine.
func (a *App) runHistorySearch(args string) {
	s := &a.search
	s.gen++
	s.busy = false
	spec, err := core.ParseSearch(args)
	if err != nil {
		s.status, s.rows = err.Error(), nil
		return
	}
	nets := a.mgr.SearchNets()
	run := a.searcher
	if s.remote {
		n, target := a.sel.net, a.sel.name
		if n == nil {
			s.status = "Select a WeeChat buffer"
			return
		}
		if spec.In != "" {
			target = spec.In
		}
		client, id, label := n.Relay, n.WeeChatBufferID(target), n.Profile.Name
		if spec.Net != "" && !strings.EqualFold(spec.Net, label) && !strings.EqualFold(spec.Net, n.WeeChatMetadata(target).Local["server"]) {
			s.status = "Select that WeeChat network first"
			s.rows = nil
			return
		}
		run = func(q core.SearchSpec, _ []core.SearchNet) ([]core.SearchHit, error) {
			return core.SearchWeeChat(client, id, label, target, q)
		}
	}
	if run == nil {
		run = core.RunSearch
	}
	gen := s.gen
	s.busy, s.status = true, "Searching…"
	go func() {
		hits, err := run(spec, nets)
		a.update(func() {
			if gen != s.gen {
				return
			}
			s.busy = false
			if err != nil {
				s.status, s.rows = err.Error(), nil
				return
			}
			s.rows = s.rows[:0]
			for _, h := range hits {
				s.rows = append(s.rows, a.hitRow(h))
			}
			s.status = fmt.Sprintf("%d result(s), newest first", len(hits))
			if len(hits) == 0 {
				s.status = "Nothing found."
			}
			s.list.Position = layout.Position{}
		})
	}()
}

func (a *App) hitRow(h core.SearchHit) searchRow {
	r := searchRow{where: h.Net + "/" + h.Record.Buffer, at: h.Record.At, name: h.Record.Buffer, text: h.Line()}
	for _, n := range a.networks() {
		if n.Profile.Name == h.Net {
			r.net = n
		}
	}
	return r
}

func (a *App) openSearchRow(r searchRow) {
	a.closeSearch()
	if r.net == nil {
		if r.found && r.name == consoleView {
			a.selectBuffer(nil, consoleView)
			key := rowKey(r.entry)
			if i := slices.IndexFunc(a.consoleLines(), func(l remote.Line) bool { return rowKey(l.Entry) == key }); i >= 0 {
				a.console.view.list.Position = layout.Position{First: i, BeforeEnd: true}
			}
		}
		return
	}
	a.selectBuffer(r.net, r.name)
	if !a.search.history && r.found {
		// applyJump finds the row by key on the next frame, so a trimmed
		// buffer, a folded join/part run or hidden events cannot misplace it.
		v := r.net.view(r.name)
		v.fits = false
		v.visFor = visKey{}
		v.jumpKey = rowKey(r.entry)
	}
}

func (a *App) layoutSearch(gtx layout.Context) {
	s := &a.search
	if s.closeB.Clicked(gtx) {
		a.closeSearch()
		return
	}
	for {
		ev, ok := s.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			if s.history {
				a.runHistorySearch(s.ed.Text())
			} else if len(s.rows) > 0 {
				a.openSearchRow(s.rows[0])
				return
			}
		case widget.ChangeEvent:
			if !s.history {
				a.runFind()
			}
		}
	}
	if a.modal(gtx, 760, 60, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.bold(16, a.col.Fg, s.title).Layout),
			layout.Rigid(spacer(0, 10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				hint := "words to find"
				if s.history {
					hint = "[from:nick] [in:#channel] [net:network] words, then Enter"
				}
				return layout.Inset{Bottom: 8}.Layout(gtx, a.field(&s.ed, hint))
			}),
			layout.Rigid(a.sans(12, a.col.Muted, s.status).Layout),
			layout.Rigid(spacer(0, 8)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(330))
				if len(s.rows) == 0 {
					return layout.Dimensions{}
				}
				return a.list(gtx, &s.list, len(s.rows), func(gtx layout.Context, i int) layout.Dimensions {
					r := s.rows[i]
					btn := a.click(fmt.Sprintf("hit:%d", i))
					if btn.Clicked(gtx) {
						a.openSearchRow(r)
					}
					return a.clickable(gtx, btn, 6, func(gtx layout.Context) layout.Dimensions {
						row := func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.mono(12.5, a.col.Fg, r.text).Layout(gtx)
							})
						}
						if btn.Hovered() {
							return background(gtx, a.col.Hover, 6, row)
						}
						return row(gtx)
					})
				})
			}),
			layout.Rigid(spacer(0, 12)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return rightAlign(gtx, a.button(&s.closeB, "Close", true))
			}),
		)
	}) {
		a.closeSearch()
	}
}

// containsAll reports whether every lower-case word is in the text.
func containsAll(text string, words []string) bool {
	plain := strings.ToLower(text)
	for _, w := range words {
		if !strings.Contains(plain, w) {
			return false
		}
	}
	return true
}
