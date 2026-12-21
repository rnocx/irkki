package ui

import (
	"encoding/json"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"image/color"
	"strings"
)

type sidebarEntry struct {
	view   *view
	buffer string
	root   bool // a connection or network row that opens a status window and collapses
	// pane names a row that opens a pane over the chat area ("mentions" or
	// "scripts"). It is not a buffer.
	pane  string
	depth int // how far the row is indented in the tree
}

func (v *view) sidebarEntries() []sidebarEntry {
	if v.workspace != nil && v.workspace.unified {
		var rows []sidebarEntry
		for _, kind := range v.workspace.paneRows() {
			rows = append(rows, sidebarEntry{view: v, pane: kind})
		}
		return append(rows, v.workspace.entries()...)
	}
	entries := []sidebarEntry{}
	for _, ch := range v.visibleBuffers() {
		entries = append(entries, sidebarEntry{view: v, buffer: ch})
	}
	return entries
}
func (s *workspace) groupKey(v *view) string {
	if v.profile.ID != "" {
		return v.profile.ID
	}
	return "unsaved"
}

// relayParent returns the connection a relay network came from, or nil if the
// view stands alone. Each network is its own view, but the sidebar draws it
// under that connection.
func (s *workspace) relayParent(v *view) *view {
	if v.profile.ParentID == "" || !strings.Contains(v.profile.ID, "/relay/") {
		return nil
	}
	for _, n := range s.networks {
		if n.view.profile.ID == v.profile.ParentID {
			return n.view
		}
	}
	return nil
}
func (s *workspace) entries() []sidebarEntry {
	entries := []sidebarEntry{}
	// Nested puts networks one level under the connection. Flat makes them
	// sibling rows, and each still collapses by itself.
	networkDepth, channelDepth := 1, 2
	if s.flatNetworks {
		networkDepth, channelDepth = 0, 1
	}
	for _, network := range s.networks {
		v := network.view
		if s.hidesUmbrella(v) || s.relayParent(v) != nil {
			continue
		}
		entries = append(entries, sidebarEntry{view: v, buffer: "Server", root: true})
		children := func() {
			for _, other := range s.networks {
				child := other.view
				if s.relayParent(child) != v {
					continue
				}
				entries = append(entries, sidebarEntry{view: child, buffer: "Server", root: true, depth: networkDepth})
				if s.collapsed[s.groupKey(child)] {
					continue
				}
				for _, ch := range child.visibleBuffers() {
					if ch != "Server" {
						entries = append(entries, sidebarEntry{view: child, buffer: ch, depth: channelDepth})
					}
				}
			}
		}
		if s.collapsed[s.groupKey(v)] {
			if s.flatNetworks {
				children() // collapsing the connection leaves its networks alone
			}
			continue
		}
		// Core and plugin buffers first, then a row per network with its
		// channels below.
		for _, ch := range v.visibleBuffers() {
			if ch != "Server" {
				entries = append(entries, sidebarEntry{view: v, buffer: ch, depth: 1})
			}
		}
		children()
	}
	return entries
}
func (s *workspace) unseenMentions() int {
	total := 0
	for _, n := range s.networks {
		total += n.view.mentionsUnseen
	}
	return total
}

// openRow is what clicking a pane row does.
func (s *workspace) openRow(kind string) {
	if kind == "catchup" {
		s.active.view.openReview("Unread", "", false)
		return
	}
	if kind == "saved" {
		s.active.view.openReview("Saved", "", false)
		return
	}
	if kind == "scripts" {
		s.showScripts()
		return
	}
	if isWindowPane(kind) {
		s.openPane(kind)
		return
	}
	s.openMentions()
}
func (s *workspace) setScriptsRow(value bool) {
	if s.scriptsRow == value {
		return
	}
	s.scriptsRow = value
	s.app.Preferences().SetBool("scriptsInList", value)
	s.refreshTree()
}
func (s *workspace) setMentionsRow(value bool) {
	if s.mentionsRow == value {
		return
	}
	s.mentionsRow = value
	s.app.Preferences().SetBool("mentionsInList", value)
	s.refreshTree()
}
func (s *workspace) setFlatNetworks(value bool) {
	if s.flatNetworks == value {
		return
	}
	s.flatNetworks = value
	s.app.Preferences().SetBool("flatNetworkList", value)
	s.refreshTree()
}
func (s *workspace) toggleGroup(v *view) {
	key := s.groupKey(v)
	s.collapsed[key] = !s.collapsed[key]
	data, _ := json.Marshal(s.collapsed)
	s.app.Preferences().SetString("collapsedNetworks", string(data))
	s.refreshTree()
}
func (s *workspace) refreshTree() {
	if s.review != nil && s.review.query == nil && !s.syncing {
		s.review.refresh()
	}
	s.selectionChanged()
	if !s.unified || s.active == nil || s.syncing {
		return
	}
	s.syncing = true
	defer func() { s.syncing = false }()
	v := s.active.view
	v.sidebar.UnselectAll()
	v.sidebar.Refresh()
	rows := s.paneRows()
	if s.pane != "" {
		for i, kind := range rows {
			if kind == s.pane {
				v.sidebar.Select(i)
			}
		}
		return
	}
	offset := len(rows)
	for i, row := range s.entries() {
		if row.view == v && row.buffer == v.target {
			v.sidebar.Select(i + offset)
			return
		}
	}
}
func (s *workspace) setUnified(value bool) {
	s.unified = value
	// A frame must have only one layout owner. Hidden tabs otherwise resize
	// the unified window content while their own canvas is detached.
	for _, n := range s.networks {
		if value {
			n.item.Content = container.NewWithoutLayout()
		} else {
			n.item.Content = n.view.frame
		}
	}
	s.tabs.Refresh()
	s.updateTabLabels()
	s.app.Preferences().SetBool("unifiedSidebar", value)
	s.syncing = true
	for _, n := range s.networks {
		n.view.sidebar.UnselectAll()
		n.view.sidebar.Refresh()
	}
	s.syncing = false
	if s.active != nil {
		s.activate(s.active.view)
		s.active.view.render()
	}
}
func (v *view) chooseSidebarRow(i int) {
	if v.workspace != nil && v.workspace.syncing {
		return
	}
	rows := v.sidebarEntries()
	if i < 0 || i >= len(rows) {
		return
	}
	row := rows[i]
	if row.pane != "" {
		v.workspace.openRow(row.pane)
		return
	}
	if v.workspace != nil {
		v.workspace.activate(row.view)
	}
	row.view.selectBuffer(row.buffer)
	if v.workspace != nil {
		v.workspace.refreshTree()
	}
}

// sidebarIndent is the indent per tree level, in pixels.
const sidebarIndent = 14

type sidebarItem struct {
	widget.BaseWidget
	label     *widget.Label
	indent    *canvas.Rectangle // pushes the row in by its depth in the tree
	twist     *widget.Button    // leading collapse glyph on network rows
	badge     *canvas.Text
	badgeFill *canvas.Rectangle
	badgeBox  *fyne.Container
	dot       *canvas.Circle
	dotBox    *fyne.Container
	content   *fyne.Container
	entry     sidebarEntry
}

func newSidebarItem() *sidebarItem {
	r := &sidebarItem{label: widget.NewLabel("")}
	r.label.Truncation = fyne.TextTruncateEllipsis
	// Only the glyph on the left collapses a network; the name opens its status
	// window and the button on the right closes a buffer.
	r.twist = flatButton("▾", func() {
		if r.entry.root && r.entry.view != nil {
			r.entry.view.workspace.toggleGroup(r.entry.view)
		}
	})
	r.twist.Hide()
	r.badge = canvas.NewText("", foreground)
	r.badge.TextSize = 11
	r.badge.TextStyle.Bold = true
	r.badgeFill = canvas.NewRectangle(accent)
	r.badgeFill.CornerRadius = 7
	r.badgeBox = container.NewStack(r.badgeFill, horizontalInset(r.badge, 6, 1))
	r.badgeBox.Hide()
	r.dot = canvas.NewCircle(accent)
	r.dotBox = container.NewCenter(container.NewGridWrap(fyne.NewSize(6, 6), r.dot))
	r.dotBox.Hide()
	r.indent = canvas.NewRectangle(color.Transparent)
	r.content = container.NewBorder(nil, nil, container.NewHBox(r.indent, r.twist, r.dotBox), container.NewHBox(r.badgeBox), r.label)
	r.ExtendBaseWidget(r)
	return r
}
func (r *sidebarItem) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(r.content)
}

// Handle primary taps explicitly: this row also owns secondary taps, so it
// can receive pointer events before the enclosing List selection wrapper.
func (r *sidebarItem) Tapped(*fyne.PointEvent) {
	entry := r.entry
	if entry.view == nil {
		return
	}
	if entry.pane != "" {
		entry.view.workspace.openRow(entry.pane)
		return
	}
	if entry.view.workspace != nil {
		entry.view.workspace.activate(entry.view)
	}
	entry.view.selectBuffer(entry.buffer)
	entry.view.refreshBufferList()
}
func (r *sidebarItem) TappedSecondary(e *fyne.PointEvent) {
	if r.entry.view != nil && r.entry.pane == "" {
		r.entry.view.bufferMenu(r.entry.buffer, e.AbsolutePosition)
	} else if r.entry.view != nil && isWindowPane(r.entry.pane) {
		r.entry.view.workspace.windowMenu(r.entry.pane, e.AbsolutePosition)
	} else if r.entry.view != nil {
		r.entry.view.workspace.paneMenu(r.entry.pane, e.AbsolutePosition)
	}
}
func (r *sidebarItem) set(entry sidebarEntry) {
	r.entry = entry
	v := entry.view
	if entry.pane != "" {
		r.indent.SetMinSize(fyne.NewSize(0, 0))
		r.dotBox.Hide()
		r.twist.Hide()
		r.badgeBox.Hide()
		label, unseen := "Scripts", 0
		if isWindowPane(entry.pane) {
			label = v.workspace.windowLabel(entry.pane)
		}
		if entry.pane == "catchup" {
			label = "Catch up"
			unseen = v.workspace.catchCount()
			if unseen > 0 {
				label += fmt.Sprintf(" · %d", unseen)
			}
		}
		if entry.pane == "saved" {
			label = "Saved"
		}
		if entry.pane == "mentions" {
			label, unseen = "Mentions", v.workspace.unseenMentions()
			if unseen > 0 {
				label = fmt.Sprintf("Mentions · %d", unseen)
			}
		}
		r.label.Importance = widget.MediumImportance
		r.label.TextStyle.Bold = unseen > 0
		r.label.SetText(label)
		r.Refresh()
		return
	}
	name := entry.buffer
	count := v.counts.Unread(name)
	highlight := v.counts.Highlights(name) > 0
	r.indent.SetMinSize(fyne.NewSize(float32(entry.depth)*sidebarIndent, 0))
	if entry.root {
		name = v.profile.Name
		// Drop the "Connection / " prefix, the tree already shows it.
		if parent := v.workspace.relayParent(v); parent != nil {
			name = strings.TrimPrefix(name, parent.profile.Name+" / ")
		}
		if name == "" {
			name = "Not connected"
		}
		r.dotBox.Show()
		r.dot.FillColor = accent
		if !v.ready {
			r.dot.FillColor = muted
		}
		r.dot.Refresh()
		count = 0
		highlight = false
		if !v.ready {
			name += " · " + v.connectionLabel()
		}
		r.twist.Show()
		if v.workspace.collapsed[v.workspace.groupKey(v)] {
			r.twist.SetText("▸")
		} else {
			r.twist.SetText("▾")
		}
	} else {
		r.dotBox.Hide()
		r.twist.Hide()
		if name == "Server" {
			count = 0
			highlight = false
			name = "Server activity"
		}
	}
	if count > 0 {
		r.badge.Text = fmt.Sprintf("%d", count)
		r.badge.Color = foreground
		r.badgeFill.FillColor = mix(background, accent, .22)
		if highlight {
			r.badgeFill.FillColor = mix(background, activePalette.ANSI[1], .3)
		}
		r.badgeFill.Refresh()
		r.badge.Refresh()
		r.badgeBox.Show()
	} else {
		r.badgeBox.Hide()
	}
	r.label.Importance = widget.MediumImportance
	if !entry.root && name != "Server activity" && v.profile.BufferFlag(v.roster, entry.buffer, core.FlagMute) {
		// Muted buffers read dimmer and say so.
		name += " · muted"
		r.label.Importance = widget.LowImportance
	}
	r.label.TextStyle.Bold = entry.root || count > 0
	r.label.SetText(name)
	r.Refresh()
}
func (v *view) toggleBuffers() {
	value := !v.buffersCollapsed
	v.workspace.emitScript("layout_changed", map[string]any{"network": v.profile.Name, "buffer": v.target, "members": !v.nicksCollapsed, "networks": !value, "split": "", "horizontal": false})
	if v.workspace != nil {
		for _, n := range v.workspace.networks {
			n.view.buffersCollapsed = value
			n.view.layoutPanels()
		}
	} else {
		v.buffersCollapsed = value
		v.layoutPanels()
	}
}
func (v *view) toggleNicks() {
	value := !v.nicksCollapsed
	v.workspace.emitScript("layout_changed", map[string]any{"network": v.profile.Name, "buffer": v.target, "members": !value, "networks": !v.buffersCollapsed, "split": "", "horizontal": false})
	if v.workspace != nil {
		for _, n := range v.workspace.networks {
			n.view.nicksCollapsed = value
			n.view.layoutPanels()
		}
	} else {
		v.nicksCollapsed = value
		v.layoutPanels()
	}
}

// hidesUmbrella leaves a connected soju account out of the sidebar once its
// networks are listed, since the account row only repeats them (BouncerServ is
// reachable from any network). It stays while disconnected, while it has no
// networks and while it is the active buffer, so status and errors stay visible.
func (s *workspace) hidesUmbrella(v *view) bool {
	if v.profile.Bouncer != "soju" || v.profile.NetworkID != "" || v.profile.ParentID != "" || v.profile.ID == "" || !v.ready || (s.active != nil && s.active.view == v) {
		return false
	}
	for _, other := range s.networks {
		if other.view.profile.ParentID == v.profile.ID {
			return true
		}
	}
	return false
}
