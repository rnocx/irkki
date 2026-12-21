//go:build cgo && !ci

package gioui

import (
	"context"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/irc"
)

// network is one connection and everything shown for it. All fields are
// guarded by App.mu.
type network struct {
	id        string
	profile   core.Profile
	state     *core.State
	client    *irc.Client
	cancel    context.CancelFunc
	gen       int // bumped on every connect/disconnect; stale goroutines compare it
	status    string
	ready     bool
	collapsed bool
	closed    core.ClosedBuffers
	retry     core.Reconnector
	views     map[string]*bufView
	lastSpoke map[string]time.Time
	// joinFocus, when set, is a channel to switch to once we have joined it.
	joinFocus string
	secret    string
}

// bufView is per-buffer view state: scroll position, divider, draft, history.
type bufView struct {
	list        widget.List
	divider     time.Time
	hasDivider  bool
	draft       string
	history     []string
	histIdx     int
	histScratch string
	visible     []int
	fits        bool
	visFor      visKey
}

type visKey struct {
	n          int
	first      time.Time
	hideEvents bool
}

type selection struct {
	net  *network // nil selects the global Mentions view
	name string
}

// App is the whole desktop client. One mutex guards every field: Gio frames
// and the network goroutines both take it, so no state is touched without it.
type App struct {
	mu  sync.Mutex
	win *app.Window
	th  *material.Theme
	col colors

	nets []*network
	sel  selection

	showBuffers, showNicks bool
	showEvents             bool

	input     widget.Editor
	comp      completer
	wantFocus bool

	sidebar  widget.List
	nicklist widget.List
	clicks   map[string]*widget.Clickable
	collapse map[*network]*widget.Clickable

	switcher        switcherState
	connect         connectDialog
	notice          *noticeState
	help            widget.Clickable
	plus            widget.Clickable
	send            widget.Clickable
	scrim, panelTag struct{ _ byte }
	focusTag        any
	mentionList     widget.List
	mentions        []mentionLine

	store    credentials.Store
	storeErr error

	demo bool
}

// mentionLine is one line of the global Mentions view.
type mentionLine struct {
	net    *network
	buffer string
	entry  core.Entry
}

func (a *App) click(key string) *widget.Clickable {
	if c, ok := a.clicks[key]; ok {
		return c
	}
	c := new(widget.Clickable)
	a.clicks[key] = c
	return c
}

// update runs fn under the lock on behalf of a background goroutine and asks
// for a new frame. It is the only way network goroutines reach shared state.
func (a *App) update(fn func()) {
	a.mu.Lock()
	fn()
	a.mu.Unlock()
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (n *network) view(name string) *bufView {
	key := n.state.Roster.Fold(name)
	v, ok := n.views[key]
	if !ok {
		v = &bufView{histIdx: -1}
		v.list.Axis = layout.Vertical
		v.list.ScrollToEnd = true
		n.views[key] = v
	}
	return v
}

func (n *network) label() string {
	if n.profile.Name != "" {
		return n.profile.Name
	}
	return n.profile.Address
}

// bufferNames lists the visible buffers of the network in display order.
func (n *network) bufferNames() []string {
	var names []string
	for _, b := range n.state.Buffers {
		if b.Name != "Server" && n.closed.Has(n.state.Roster, b.Name) {
			continue
		}
		names = append(names, b.Name)
	}
	return orderBuffers(names, n.profile.BufferOrder, n.state.Roster.Fold)
}

// notice appends a local line to a buffer of the network.
func (n *network) notice(buffer, text string) {
	n.state.Buffer(buffer).Add(core.Entry{Text: text, At: time.Now()})
}

func (a *App) currentBuffer() (*network, *core.Buffer) {
	if a.sel.net == nil {
		return nil, nil
	}
	return a.sel.net, a.sel.net.state.Buffer(a.sel.name)
}

// totals returns unread and mention counts for the sidebar badges.
func bufferCounts(b *core.Buffer) (unread, mentions int) { return b.Unread, b.Highlights }

// selectBuffer makes a buffer current, remembering the unread boundary so the
// "New messages" marker can be drawn, and marks the buffer read.
func (a *App) selectBuffer(n *network, name string) {
	a.saveDraft()
	a.sel = selection{n, name}
	a.comp.reset()
	if n == nil {
		a.mentions = a.collectMentions()
		a.input.SetText("")
		a.wantFocus = true
		return
	}
	b := n.state.Buffer(name)
	v := n.view(name)
	v.hasDivider = false
	for _, e := range b.Entries {
		if e.Unread {
			v.divider, v.hasDivider = e.At, true
			break
		}
	}
	v.list.ScrollToEnd = true
	v.list.Position.BeforeEnd = false
	a.input.SetText(v.draft)
	a.input.SetCaret(len([]rune(v.draft)), len([]rune(v.draft)))
	a.markSelectedRead()
	a.wantFocus = true
}

func (a *App) saveDraft() {
	if n, _ := a.currentBuffer(); n != nil {
		n.view(a.sel.name).draft = a.input.Text()
	}
}

// markSelectedRead marks everything in the buffer on screen as read.
func (a *App) markSelectedRead() {
	if n, b := a.currentBuffer(); n != nil && len(b.Entries) > 0 && (b.Unread > 0 || b.Highlights > 0) {
		b.MarkRead(b.Entries[len(b.Entries)-1].At)
	}
}

func (a *App) collectMentions() []mentionLine {
	var out []mentionLine
	for _, n := range a.nets {
		for _, b := range n.state.Buffers {
			for _, e := range b.Entries {
				if e.Highlight {
					out = append(out, mentionLine{n, b.Name, e})
				}
			}
		}
	}
	// Oldest first, like every buffer.
	sortMentions(out)
	if len(out) > 500 {
		out = out[len(out)-500:]
	}
	return out
}

func (a *App) totalMentions() int {
	total := 0
	for _, n := range a.nets {
		for _, b := range n.state.Buffers {
			total += b.Highlights
		}
	}
	return total
}

// bufferRef identifies a buffer anywhere, for the switcher and navigation.
type bufferRef struct {
	net  *network
	name string
}

// allBuffers lists every visible buffer across networks in sidebar order.
func (a *App) allBuffers() []bufferRef {
	var out []bufferRef
	for _, n := range a.nets {
		for _, name := range n.bufferNames() {
			out = append(out, bufferRef{n, name})
		}
	}
	return out
}

func (a *App) indexOf(refs []bufferRef) int {
	for i, r := range refs {
		if r.net == a.sel.net && a.sel.net != nil && a.sel.net.state.Roster.Same(r.name, a.sel.name) {
			return i
		}
	}
	return -1
}

// step moves the selection by delta through the sidebar order, wrapping.
func (a *App) step(delta int) {
	refs := a.allBuffers()
	if len(refs) == 0 {
		return
	}
	i := a.indexOf(refs)
	if i < 0 {
		i = 0
		if delta < 0 {
			i = len(refs)
		}
	}
	i = (i + delta + len(refs)) % len(refs)
	a.selectBuffer(refs[i].net, refs[i].name)
}

// nextUnread jumps to the next buffer with unread lines; mentionsOnly limits it
// to buffers with mentions.
func (a *App) nextUnread(mentionsOnly bool) {
	refs := a.allBuffers()
	start := a.indexOf(refs)
	for k := 1; k <= len(refs); k++ {
		r := refs[(start+k+len(refs))%len(refs)]
		b := r.net.state.Buffer(r.name)
		if (mentionsOnly && b.Highlights > 0) || (!mentionsOnly && b.Unread > 0) {
			a.selectBuffer(r.net, r.name)
			return
		}
	}
}

// closeBuffer closes the current buffer: it parts a channel and hides the
// conversation. Closing Server disconnects the network.
func (a *App) closeBuffer() {
	n, _ := a.currentBuffer()
	if n == nil {
		return
	}
	name := a.sel.name
	if name == "Server" {
		a.disconnect(n)
		return
	}
	if isChannel(name) && n.client != nil && n.ready {
		c := n.client
		go func() { _ = c.Part(name, "") }()
	}
	n.closed = n.closed.Close(n.state.Roster, name)
	a.selectBuffer(n, "Server")
}

func (n *network) fold(s string) string { return strings.ToLower(s) }
