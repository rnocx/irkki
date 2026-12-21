package ui

import (
	"fmt"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type reviewPane struct {
	host         *view
	body         *fyne.Container
	tab          string
	tabs         map[string]*widget.Button
	rows         []reviewResult
	list         *widget.List
	empty, count *widget.Label
	query        *chatEntry
	scope        *widget.Select
	index        int
}

func (v *view) openReview(tab, query string, all bool) {
	s := v.workspace
	if s == nil {
		return
	}
	kind := "catchup"
	switch tab {
	case "Saved":
		kind = "saved"
	case "Search":
		kind = "find"
	default:
		if !s.catchUp.enabled {
			v.catchSettingsDialog()
			return
		}
	}
	s.closePane()
	p := &reviewPane{host: v, tab: tab, tabs: map[string]*widget.Button{}}
	p.count = widget.NewLabel("")
	p.empty = widget.NewLabel("")
	p.empty.Alignment = fyne.TextAlignCenter
	p.list = widget.NewList(func() int { return len(p.rows) }, func() fyne.CanvasObject {
		head := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		line := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
		head.Truncation = fyne.TextTruncateEllipsis
		line.Truncation = fyne.TextTruncateEllipsis
		return container.NewBorder(nil, nil, nil, flatButton("Remove", nil), container.NewVBox(head, line))
	}, p.updateRow)
	p.list.OnSelected = func(i int) { p.jump(i) }
	controls := container.NewHBox()
	closeButton := iconButton(theme.CancelIcon(), s.closePane)
	var top fyne.CanvasObject
	if tab == "Search" {
		p.query = newChatEntry()
		p.query.shortcut = v.handleShortcut
		p.query.escape = s.closePane
		p.query.SetPlaceHolder("Search loaded messages")
		p.query.setTextAtEnd(query)
		p.query.history = p.move
		p.query.OnSubmitted = func(string) { p.jump(p.index) }
		p.scope = widget.NewSelect([]string{"This buffer", "All networks"}, nil)
		if all {
			p.scope.SetSelectedIndex(1)
		} else {
			p.scope.SetSelectedIndex(0)
		}
		p.scope.OnChanged = func(string) { p.refresh() }
		p.query.OnChanged = func(string) { p.refresh() }
		p.count.Alignment = fyne.TextAlignTrailing
		p.count.Truncation = fyne.TextTruncateEllipsis
		controls.Add(iconButton(theme.NavigateBackIcon(), func() { p.move(-1) }))
		controls.Add(iconButton(theme.NavigateNextIcon(), func() { p.move(1) }))
		hints := widget.NewLabel("from:nick   in:#channel   network:name   has:link")
		hints.Wrapping = fyne.TextWrapWord
		top = container.NewVBox(container.NewBorder(nil, nil, nil, closeButton, p.query), container.NewBorder(nil, nil, p.scope, controls, p.count), hints)
	} else {
		if s.catchUp.enabled {
			for _, name := range []string{"Unread", "Mentions", "Saved"} {
				b := flatButton(name, func() {
					p.tab = name
					if name == "Saved" {
						s.pane = "saved"
					} else {
						s.pane = "catchup"
					}
					v.paintPaneHeader(s.pane)
					s.refreshTree()
					p.list.ScrollToTop()
				})
				p.tabs[name] = b
				controls.Add(b)
			}
			controls.Add(flatButton("Channels", v.catchSettingsDialog))
		}
		controls.Add(p.count)
		top = container.NewBorder(nil, nil, nil, closeButton, container.NewHScroll(controls))
	}
	p.body = container.NewBorder(top, nil, nil, nil, container.NewStack(p.list, container.NewCenter(p.empty)))
	s.openPane(kind)
	s.review = p
	v.transcript.Add(p.body)
	p.refresh()
	if p.query != nil {
		v.w.Canvas().Focus(p.query)
	}
}

func (p *reviewPane) updateRow(i int, obj fyne.CanvasObject) {
	if i >= len(p.rows) {
		return
	}
	row := p.rows[i]
	box := obj.(*fyne.Container)
	labels := box.Objects[0].(*fyne.Container)
	head := labels.Objects[0].(*widget.Label)
	head.SetText(row.label())
	head.Importance = widget.MediumImportance
	if p.query != nil && p.index == i {
		head.Importance = widget.HighImportance
	}
	head.Refresh()
	text := plainIRC(row.line.Text)
	if row.ref.ID == 0 {
		text = "Open buffer to review older activity"
	} else if row.line.Author != "" {
		text = "<" + row.line.Author + "> " + text
	}
	labels.Objects[1].(*widget.Label).SetText(text)
	remove := box.Objects[1].(*widget.Button)
	if p.tab == "Saved" {
		remove.OnTapped = func() { row.view.toggleSaved(row.ref) }
		remove.Show()
	} else {
		remove.Hide()
	}
}

func (p *reviewPane) refresh() {
	for name, b := range p.tabs {
		b.Importance = widget.LowImportance
		if name == p.tab {
			b.Importance = widget.HighImportance
		}
		b.Refresh()
	}
	var query string
	if p.query != nil {
		query = p.query.Text
	}
	p.rows = p.host.workspace.reviewRows(p.tab, query, p.scope != nil && p.scope.SelectedIndex() == 1)
	p.index = 0
	p.list.UnselectAll()
	p.list.Refresh()
	p.empty.Hide()
	if len(p.rows) == 0 {
		msg := map[string]string{"Unread": "All caught up", "Mentions": "No mentions", "Saved": "Click a timestamp in chat to save a line.", "Search": "No matches"}[p.tab]
		if p.query != nil && strings.TrimSpace(query) == "" {
			msg = "Enter a search term"
		}
		p.empty.SetText(msg)
		p.empty.Show()
	}
	p.move(0)
}

func (p *reviewPane) move(step int) {
	size := len(p.rows)
	if p.query == nil || size == 0 {
		p.count.SetText(fmt.Sprintf("%d results", size))
		return
	}
	old := p.index
	p.index = (old + size + step) % size
	p.count.SetText(fmt.Sprintf("%d of %d", p.index+1, size))
	p.list.RefreshItem(old)
	p.list.RefreshItem(p.index)
	p.list.ScrollTo(p.index)
}

func (p *reviewPane) jump(i int) {
	if i < 0 || i >= len(p.rows) {
		return
	}
	r := p.rows[i]
	v := r.view
	if !slices.ContainsFunc(p.host.workspace.networks, func(n *networkTab) bool { return n.view == v }) || !slices.Contains(v.channels, r.ref.Buffer) {
		p.refresh()
		return
	}
	v.workspace.closePane()
	v.jumpBuffer(r.ref.Buffer)
	v.offerReviewBack(p)
	if r.ref.ID == 0 {
		return
	}
	v.changeGroups(r.ref.ID, true)
	for _, o := range v.feed.Objects {
		if box, ok := o.(*messageBox); ok && box.line.ID == r.ref.ID {
			v.scroll.ScrollToOffset(fyne.NewPos(0, max(0, o.Position().Y-32)))
			v.clearRowSelection()
			box.setSelected(true)
			v.selRows = []*messageBox{box}
			return
		}
	}
	v.flashStatus("This line is no longer in scrollback")
}

func (v *view) clearReviewBack() {
	if v.back != nil && v.back.Visible() {
		v.back.Hide()
		v.back.OnTapped = nil
	}
}

// Keep only the navigation details, never a reference to the previous result list.
func (v *view) offerReviewBack(p *reviewPane) {
	tab, index := p.tab, p.index
	var query string
	if p.query != nil {
		query = p.query.Text
	}
	all := p.scope != nil && p.scope.SelectedIndex() == 1
	v.back.SetText("← " + tab)
	v.back.OnTapped = func() {
		v.openReview(tab, query, all)
		if current := v.workspace.review; current != nil && current.query != nil && index < len(current.rows) {
			current.move(index)
		}
	}
	v.back.Show()
	v.heading.Refresh()
}
