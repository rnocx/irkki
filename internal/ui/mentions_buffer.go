package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"sort"
	"strings"
)

// networkMention is one highlighted line and where it came from.
type networkMention struct {
	view *view
	ref  mentionRef
	line chatLine
}

// Mentions and Scripts work like buffers. Each takes over the chat area of the
// network that is showing, stays read-only in the input, and gives the area
// back when any real buffer is picked.

// paneRows lists the pane rows the network list shows, top to bottom.
func (s *workspace) paneRows() []string {
	var rows []string
	if s.catchUp.enabled {
		rows = append(rows, "catchup")
	}
	if s.mentionsRow {
		rows = append(rows, "mentions")
	}
	rows = append(rows, "saved")
	if s.scriptsRow && s.scripting.mgr != nil {
		rows = append(rows, "scripts")
	}
	for _, w := range s.scripting.windows {
		rows = append(rows, windowPrefix+w.key)
	}
	return rows
}

// openMentions shows the mentions buffer in the active view.
func (s *workspace) openMentions() { s.openPane("mentions") }

// openPane puts a pane over the chat area of the active view.
func (s *workspace) openPane(kind string) {
	if s.active == nil {
		return
	}
	s.closePane()
	s.pane = kind
	v := s.active.view
	v.clearReviewBack()
	s.activate(v)
	v.scroll.Hide()
	v.empty.Hide()
	switch kind {
	case "mentions":
		v.mentionsPane.Show()
	case "scripts":
		if d := s.scripting.dialog; d != nil {
			d.host = v
			v.transcript.Add(d.body)
		}
	default:
		if w := s.windowForPane(kind); w != nil {
			w.host = v
			v.transcript.Add(w.body)
			w.body.Refresh()
			w.body.ScrollToBottom()
		}
	}
	v.paintPaneHeader(kind)
	s.refreshMentions()
	s.refreshTree()
}

// closePane puts the normal chat pane back.
func (s *workspace) closePane() {
	if s.pane == "" {
		return
	}
	s.pane = ""
	review := s.review
	s.review = nil
	for _, n := range s.networks {
		v := n.view
		changed := false
		if review != nil && review.host == v {
			v.transcript.Remove(review.body)
			changed = true
		}
		if v.mentionsPane != nil && v.mentionsPane.Visible() {
			v.mentionsPane.Hide()
			changed = true
		}
		if d := s.scripting.dialog; d != nil && d.host == v {
			v.transcript.Remove(d.body)
			d.host = nil
			s.scripting.dialog = nil
			changed = true
		}
		for _, w := range s.scripting.windows {
			if w.host == v {
				v.transcript.Remove(w.body)
				w.host = nil
				changed = true
			}
		}
		if changed {
			v.scroll.Show()
			v.render()
		}
	}
}

func (s *workspace) paneShowing(v *view) bool {
	return s.pane != "" && s.active != nil && s.active.view == v
}

// collectMentions gathers the highlights of every network, oldest first.
func (s *workspace) collectMentions() []networkMention {
	var all []networkMention
	for _, n := range s.networks {
		if len(n.view.offlineChannels) > 0 {
			continue
		}
		for _, ref := range n.view.mentions {
			if line, ok := n.view.findLine(ref); ok {
				all = append(all, networkMention{n.view, ref, line})
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].line.At.Before(all[j].line.At) })
	if len(all) > mentionLimit {
		all = all[len(all)-mentionLimit:]
	}
	return all
}

// refreshMentions redraws the open mentions buffer and counts everything in it
// as seen.
func (s *workspace) refreshMentions() {
	if s.pane != "mentions" || s.active == nil {
		return
	}
	for _, n := range s.networks {
		n.view.mentionSeenThrough = n.view.nextID
		n.view.mentionsUnseen = 0
	}
	v := s.active.view
	v.mentionRows = s.collectMentions()
	v.mentionsPane.UnselectAll()
	v.mentionsPane.Refresh()
	if len(v.mentionRows) > 0 {
		v.mentionsPane.ScrollToBottom()
	}
	if len(v.mentionRows) > 0 {
		v.mentionsEmpty.Hide()
	} else {
		v.mentionsEmpty.Show()
	}
	if v.sidebar != nil {
		v.sidebar.Refresh()
	}
}

// paintPaneHeader sets the title and locks the composer, so nothing typed
// here lands in the buffer that was open before.
func (v *view) paintPaneHeader(kind string) {
	v.draftReview.Hide()
	v.windowAction.Hide()
	title, hint := "Mentions", "Highlights from all networks · pick one to jump to it"
	switch kind {
	case "catchup":
		title, hint = "Catch up", "Unread conversations and mentions"
	case "saved":
		title, hint = "Saved", "Bookmarks in this session"
	case "find":
		title, hint = "Search", "Loaded messages"
	}
	if kind == "scripts" {
		title, hint = "Scripts", "Lua scripts"
	}
	if w := v.workspace.windowForPane(kind); w != nil {
		if w.action != "" {
			v.windowAction.SetText(w.action)
			v.windowAction.OnTapped = func() { v.workspace.runOwned(w.script, w.command) }
			v.windowAction.Show()
		}
		title, hint = w.title, "Written by the "+w.script+" script · read-only · /close closes it"
	}
	v.title.Text = title
	v.title.Refresh()
	v.subtitle.SetText(hint)
	if v.topicArea != nil {
		v.topicArea.Objects = []fyne.CanvasObject{v.subtitle}
		v.topicArea.Refresh()
	}
	v.layoutPanels()
	v.input.SetPlaceHolder("Pick a conversation to chat.")
	v.input.Disable()
	v.sendButton.Disable()
}

func (v *view) newMentionsPane() *widget.List {
	list := widget.NewList(func() int { return len(v.mentionRows) }, func() fyne.CanvasObject { return newMentionRow() }, func(i widget.ListItemID, o fyne.CanvasObject) {
		if i < len(v.mentionRows) {
			o.(*mentionRow).set(v.mentionRows[i])
		}
	})
	list.HideSeparators = true
	list.OnSelected = func(i widget.ListItemID) {
		if i < 0 || i >= len(v.mentionRows) {
			return
		}
		m := v.mentionRows[i]
		m.view.jumpBuffer(m.ref.Buffer)
		for _, o := range m.view.feed.Objects {
			if box, ok := o.(*messageBox); ok && box.line.ID == m.ref.ID {
				m.view.scroll.ScrollToOffset(fyne.NewPos(0, o.Position().Y))
				break
			}
		}
	}
	list.Hide()
	return list
}

// mentionRow is one line of the mentions buffer, colored like the chat itself:
// a muted time, the network and buffer it came from, the author in their own
// color, then the message.
type mentionRow struct {
	widget.BaseWidget
	at, network, buffer, author *canvas.Text
	text                        *widget.Label
}

func newMentionRow() *mentionRow {
	r := &mentionRow{
		at:      textLabel("", 12, muted, false),
		network: textLabel("", 12, readable(activePalette.ANSI[4]), true),
		buffer:  textLabel("", 12, readable(activePalette.ANSI[6]), false),
		author:  textLabel("", 12, foreground, true),
		text:    widget.NewLabel(""),
	}
	r.text.Truncation = fyne.TextTruncateEllipsis
	r.ExtendBaseWidget(r)
	return r
}
func (r *mentionRow) CreateRenderer() fyne.WidgetRenderer {
	head := container.NewHBox(r.at, r.network, r.buffer, r.author)
	return widget.NewSimpleRenderer(container.NewBorder(nil, nil, head, nil, r.text))
}
func (r *mentionRow) set(m networkMention) {
	r.at.Text = m.line.At.Format("15:04")
	r.network.Text = m.view.profile.Name
	r.buffer.Text = m.ref.Buffer
	r.author.Text = "<" + m.line.Author + ">"
	r.author.Color = nickColor(m.line.Author)
	r.text.SetText(plainIRC(m.line.Text))
	for _, t := range []*canvas.Text{r.at, r.network, r.buffer, r.author} {
		t.Refresh()
	}
}

// closeShownPane closes whatever pane is on screen: a window goes away, and
// Mentions or Scripts leave the network list until they are opened again.
func (s *workspace) closeShownPane() {
	if isWindowPane(s.pane) {
		s.dropWindow(strings.TrimPrefix(s.pane, windowPrefix))
		return
	}
	s.closePaneRow(s.pane)
}

// closePaneRow takes a Mentions or Scripts pane out of the way. If it is on
// screen the chat area goes back to the buffer it covered, and its row leaves
// the network list. Settings brings the row back, and so does /script.
func (s *workspace) closePaneRow(kind string) {
	if s.pane == kind {
		s.closePane()
	}
	if s.unified { // tabs have no rows to hide
		switch kind {
		case "mentions":
			s.setMentionsRow(false)
		case "scripts":
			s.setScriptsRow(false)
		}
	}
	s.refreshTree()
}

// paneMenu is the right-click menu of a Mentions or Scripts row.
func (s *workspace) paneMenu(kind string, pos fyne.Position) {
	if s.w == nil || (kind != "mentions" && kind != "scripts") {
		return
	}
	menu := fyne.NewMenu("", fyne.NewMenuItem("Close", func() { s.closePaneRow(kind) }))
	widget.ShowPopUpMenuAtPosition(menu, s.w.Canvas(), pos)
}
