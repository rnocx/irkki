//go:build cgo && !ci

package gioui

import (
	"context"
	"fmt"
	"gioui.org/font"
	"image"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/explorer"

	"github.com/rnocx/irkki/internal/appearance"

	"github.com/rnocx/irkki/internal/completion"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/keybind"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/tunnel"
)

// network is one connection as the window sees it: the toolkit-neutral
// session plus the view state (folded sections, scroll positions) that only
// matters to drawing.
type network struct {
	*session.Network
	collapsed bool
	lastAlert time.Time
	wasUp     bool // connected on the last frame, for outage detection
	views     map[string]*bufView
	demoPing  []irc.PingSample // latency samples for demo mode and tests
	// saved holds a profile edited in Connections while the network was live.
	// The running session keeps its own settings; the saved ones apply the
	// next time it connects.
	saved *core.Profile
	// gone is set when the profile was removed outside this window while the
	// connection was live.
	gone bool
}

// edited is the profile as the user last saved it, which differs from
// Profile while a live connection waits for its next connect.
func (n *network) edited() core.Profile {
	if n.saved != nil {
		return *n.saved
	}
	return n.Profile
}

// adoptSaved makes the saved settings the running ones. Call it right before
// connecting.
func (n *network) adoptSaved() {
	if n.saved != nil {
		n.take(*n.saved)
		n.saved = nil
	}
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
	groups      map[int]*eventGroup // folded join/part/quit runs, by first entry
	openGroups  map[string]bool     // runs the user opened, by first entry key
	openAll     bool
	held        bool // an unsent draft waiting for review
	rebound     bool // the next Enter only says where the line would go
	// typedFor is the host network a line in a relay's buffer was begun for.
	typedFor   string
	visible    []int
	fits       bool
	nearEnd    bool // the last frame showed the bottom, give or take a line
	pageHeight int  // height of the transcript in the last frame, in pixels
	received   int  // lines ever held by the buffer when it was last drawn
	visFor     visKey
	dropped    int    // core.Buffer.Dropped when visible was last built
	nickCols   int    // nickColumn of the entries when visible was built
	nickFor    visKey // the visFor that nickCols belongs to
	jumpKey    string // scroll to this line on the next frame
	rows       *rowSel
}

type visKey struct {
	n          int
	dropped    int
	first      time.Time
	hideEvents bool
	grouped    bool
}

type selection struct {
	net  *network // nil selects the global Mentions view
	name string
}

// App is the whole desktop client. One mutex guards every field: Gio frames
// and the network goroutines both take it, so no state is touched without it.
type App struct {
	// bench is set only while IRKKI_BENCH runs the desktop benchmark.
	bench *benchHost
	mgr   *session.Manager
	win   atomic.Pointer[app.Window]
	wrap  map[*session.Network]*network
	th    *material.Theme
	// textSize is the configured font size, which scales the interface
	// (scale.go); zero means the default.
	textSize int
	// faces is every font the shaper knows; a custom font file is added to it.
	faces []font.FontFace
	// systemFonts lets the shaper fall back to installed fonts.
	systemFonts bool
	col         colors

	sel selection
	// prevSel is the view shown before the current one, for /go with no
	// argument and its shortcut. hasPrev says there is one.
	prevSel     selection
	hasPrev     bool
	showNumbers bool
	helpPane    helpPane
	// nickSel is the member picked in the nicklist with a left click. It only
	// marks the row; menus belong to the right click.
	nickSel nickPick

	showBuffers, showNicks bool
	sideW, nickW           float32 // panel widths in dp, as asked for
	sideDiv, nickDiv       divider
	showEvents             bool
	individualEvents       bool // list every join/part/quit line instead of grouping runs

	input             widget.Editor
	comp              completer
	remoteComp        *completion.State
	completionRequest uint64
	completionBusy    bool
	wantFocus         bool
	copyNext          bool // copy the transcript on the next frame

	sidebar  widget.List
	nicklist widget.List
	clicks   map[string]*widget.Clickable
	selects  map[string]*widget.Selectable
	collapse map[*network]*widget.Clickable

	switcher         switcherState
	connect          connectDialog
	notice           *noticeState
	help             widget.Clickable
	plus             widget.Clickable
	cog              widget.Clickable // the footer's settings button
	disconnectBtn    widget.Clickable
	footerH          int // the drawn height of the sidebar footer, in pixels
	send             widget.Clickable
	draftSend        widget.Clickable
	draftEdit        widget.Clickable
	recoverDetail    widget.Clickable
	recoverClose     widget.Clickable
	attach           widget.Clickable
	scrim, panelTag  struct{ _ byte }
	rootTag          struct{ _ byte }
	mouse            image.Point // last pointer position in window pixels
	ctxTaken         bool        // a right click was handled this frame
	focusTag         any
	focusRetry       int   // frames left to retry a focus request for a widget not drawn yet
	stops, lastStops []any // Tab stops of the frame being drawn and of the last one, in reading order (focus.go)
	stopAt           map[any][]listLevel
	listStack        []listLevel
	seek             *tabSeek
	kbd              bool // the keyboard is being used to move about
	overlaySeen      any
	landing          bool // an overlay opened by keyboard is about to be focused
	tip              tipState
	hovered          map[tipKey]*hoverState // pointer over things that are not buttons
	frameNo          int
	unwatchOTR       func()
	nameWidths       map[nameWidth]int
	mentionList      widget.List
	mentions         []mentionLine
	mentionLines     int // lines held when mentions was last collected

	store         credentials.Store
	vault         *credentials.Vault
	storeErr      error
	prompt        *promptState
	dlg           *dialogState
	scripts       scriptState
	catchUp       catchSettings
	catchTab      int
	catchList     widget.List
	catchBtn      catchButtons
	saved         map[string]struct{}
	keys          keybind.Bindings
	menu          *menuState
	browser       browserState
	savedList     widget.List
	flash         string // a short script notice for the footer
	flashAt       time.Time
	transfer      *transferJob // running upload
	pasteJob      *transferJob // running paced paste
	pasteTag      struct{ _ byte }
	pasteWanted   bool
	pasteForce    bool // /paste with no argument: review whatever is on the clipboard
	pasteSpacing  time.Duration
	clipOut       string
	expl          *explorer.Explorer
	http          *http.Client // nil means the default; tests use a local server
	pickedCleanup func()
	settings      settingsState
	netstat       netstatState
	search        searchState
	searcher      searchFunc
	customThemes  []appearance.CustomTheme
	themeName     string
	colorNicks    bool
	flatNicklist  bool // no rank headings in the nicklist
	compactInput  bool // one-line IRC-style input with a status line
	plainNicklist bool // nicklist names in the text colour
	flatNetworks  bool // bouncer and relay networks level with their connection
	notifyMode    string
	linkPreviews  bool
	customFont    string // typeface name of the loaded font file, or ""
	fontFile      string // its path
	startupNotes  []string
	adaptive      adaptiveState
	wallpaperPath func() (string, error) // replaced in tests
	nickPrefix    string                 // text before a speaker's nick, from [theme]
	nickSuffix    string
	showModes     bool // put the speaker's status symbol before the nick
	hideStamps    bool // no time column in the transcript
	sidebarTabs   bool // the sidebar opens one network at a time
	hideRows      struct{ mentions, catchup, saved, scripts, irkki bool }
	console       console
	mergeIrkki    bool
	serverSaving  bool // one /server change is on its way to disk
	typedLine     string
	typing        typingTarget
	targetBtn     widget.Clickable
	saves         saveQueue // ordered writes to config.toml
	// Saved profiles: those seen in config.toml, writes still queued, and
	// those whose last write failed.
	onDisk     map[string]bool
	saving     map[string]int
	saveFailed map[string]bool
	absent     map[string]time.Time // when a profile was first missing
	// unwritten is what the file still holds after a save that failed.
	unwritten map[string]core.Profile
	// remoteGen drops reads and saves of a remote that something newer has
	// overtaken.
	remoteGen map[string]int
	// unlockPrompt asks for the master password.
	unlockPrompt *promptState
	// queued holds prompts waiting for the one on screen.
	queued []*promptState
	// storeOnce keeps the password store from being opened twice over.
	storeOnce sync.Mutex
	// kept holds drafts of relay chats the host has taken away, and left
	// the chats the user closed lately.
	kept  []keptDraft
	left  map[chatKey]time.Time
	twins map[string]bool
	// hostBusy marks relays with a request to the host out.
	hostBusy map[*session.Network]bool
	// visits counts the views chosen.
	visits int
	// certAsked holds, for each connection attempt made from here, how many
	// views had been chosen when it started.
	certAsked map[string]int
	// starting marks the profiles connected because Irkki started.
	starting map[string]bool
	// moved holds the next Enter in a view with no buffer of its own.
	moved bool
	// quietUntil swallows an Enter that is still being held down, up to
	// quietEnd.
	quietUntil, quietEnd time.Time
	// swallowed is when an Enter was last swallowed.
	swallowed time.Time
	// movedAt is when the view last moved with nothing the user did leading to
	// it.
	movedAt time.Time
	// dropped is what the user last disconnected, and droppedAt when.
	dropped   *session.Network
	droppedAt time.Time
	// frameSel is the view in the last frame drawn, once drawn is set.
	frameSel selection
	drawn    bool
	// homeUses counts lines entered and hosts picked in the Irkki window.
	homeUses int
	// joinFrom is where the user was when joining a relay's channel.
	joinFrom     selection
	cfgWatch     configWatch
	reloads      int       // times config.toml was re-read after an edit
	title        string    // the window title last set
	drag         *bufDrag  // a buffer row being dragged
	tabNet       *network  // the network the tabbed sidebar has open
	plainChat    bool      // draw IRC colour and style codes as plain text
	previewer    previewer // nil means internal/preview
	previewJobs  int
	notifier     func(mode, title, body string)                                    // replaced in tests
	tunnelTester func(ctx context.Context, cfg tunnel.Config, target string) error // replaced in tests

	demo    bool
	demoOTR bool // demo only: show OTR controls without libotr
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
// for a new frame. It is the only way goroutines reach shared state.
func (a *App) update(fn func()) { a.mgr.Update(fn) }

// networks lists the networks in sidebar order, wrapping new ones (bouncer
// children, relay groups) the first time the window sees them.
func (a *App) networks() []*network {
	out := make([]*network, 0, len(a.mgr.Nets))
	for _, sn := range a.mgr.Nets {
		out = append(out, a.netOf(sn))
	}
	return out
}

// listedNetworks is what the sidebar shows: networks that are connected,
// connecting or waiting to reconnect, and the children of those. Saved
// profiles that are offline live in the Connections window only.
func (a *App) listedNetworks() []*network {
	var out []*network
	for _, n := range a.networks() {
		if n.Listed() {
			out = append(out, n)
		}
	}
	return out
}

// keepSelectionListed moves the selection off a network that left the sidebar
// (disconnected by the user, or dropped with no retry) to the next listed
// network, or to Mentions when none is left. Its buffers stay in memory.
func (a *App) keepSelectionListed() {
	if a.sel.net == nil || a.sel.net.Listed() {
		return
	}
	gone := a.sel.net.Network
	asked := a.dropped != nil && (gone == a.dropped || gone.Parent == a.dropped) && time.Since(a.droppedAt) < 2*time.Second
	if l := a.listedNetworks(); len(l) > 0 {
		a.leaveView(l[0], "Server", asked)
		return
	}
	a.leaveView(nil, "", asked)
}

func (a *App) netOf(sn *session.Network) *network {
	if sn == nil {
		return nil
	}
	n, ok := a.wrap[sn]
	if !ok {
		n = &network{Network: sn, views: map[string]*bufView{}}
		a.wrap[sn] = n
	}
	return n
}

func (n *network) view(name string) *bufView {
	key := n.State.Roster.Fold(name)
	v, ok := n.views[key]
	if !ok {
		v = &bufView{histIdx: -1}
		v.list.Axis = layout.Vertical
		v.list.ScrollToEnd = true
		n.views[key] = v
	}
	return v
}

func (a *App) currentBuffer() (*network, *core.Buffer) {
	if a.sel.net == nil {
		return nil, nil
	}
	return a.sel.net, a.sel.net.State.Buffer(a.sel.name)
}

// totals returns unread and mention counts for the sidebar badges.
func bufferCounts(b *core.Buffer) (unread, mentions int) { return b.Unread, b.Highlights }

// selectBuffer makes a buffer current, remembering the unread boundary so the
// "New messages" marker can be drawn, and marks the buffer read.
func (a *App) selectBuffer(n *network, name string) {
	n, name = a.resolveView(n, name)
	// A merged host window has no view of its own.
	var host *network
	if n != nil && a.merged() && n.IsHostWindow(name) {
		host, n, name = n, nil, consoleView
	}
	a.syncHelp()
	// Choosing the view already on screen leaves what is typed there alone.
	if typed := a.input.Text(); a.sel == (selection{n, name}) && sensitiveLine(typed) {
		defer func() { a.input.SetText(typed) }()
	}
	// A hold with no line waiting ends once the user goes elsewhere.
	if old, _ := a.currentBuffer(); old != nil && a.sel != (selection{n, name}) && a.input.Text() == "" {
		old.view(a.sel.name).rebound = false
	}
	a.saveDraft()
	a.moved, a.movedAt = false, time.Time{}
	a.visits++
	if n == nil && name == helpView && (a.sel.net != nil || a.onConsole()) {
		a.helpPane.back = a.sel
	}
	if next := (selection{n, name}); next != a.sel {
		a.prevSel, a.hasPrev = a.sel, true
	}
	a.sel = selection{n, name}
	core.Debugf("select %q network=%t", name, n != nil)
	a.resetCompletion()
	a.target() // drops the host once its window is left
	// Asking for a host's window doesn't say where the input goes, so the next
	// Enter says.
	if host != nil && a.typing.n != host {
		a.typing.held, a.typing.byMove = true, false
	}
	if n == nil {
		a.mgr.SetViewing(nil, "")
		a.mentions = a.collectMentions()
		if a.mentionsOnScreen() {
			// Open at the newest mention, as a buffer does.
			a.mentionList.Position.BeforeEnd = false
			a.viewMentions()
		}
		a.input.SetText("")
		switch name {
		case helpView:
			a.setInput(a.helpPane.view.Query())
		case consoleView:
			a.setInput(a.console.view.draft)
			a.markConsoleRead()
		}
		a.wantFocus = true
		return
	}
	n.Show()
	n.Reopen(name)
	delete(a.left, a.relayKey(n, name))
	b := n.State.Buffer(name)
	v := n.view(name)
	updateDivider := func() {
		v.hasDivider = false
		v.visFor = visKey{}
		for _, e := range b.Entries {
			if e.Unread {
				v.divider, v.hasDivider = e.At, true
				break
			}
		}
	}
	updateDivider()
	v.list.ScrollToEnd = true
	v.list.Position.BeforeEnd = false
	a.input.SetText(v.draft)
	a.input.SetCaret(len([]rune(v.draft)), len([]rune(v.draft)))
	a.mgr.SetViewing(n.Network, name)
	a.mgr.ViewingHeld = false
	a.wantFocus = true
	if n.RefreshWeeChatUnread(name, updateDivider) {
		return
	}
	a.markSelectedRead()
	if len(b.Entries) < 20 && name != "Server" {
		n.RequestHistory(name, false)
	}
}

func (a *App) saveDraft() {
	// A command that may hold a password is not kept once its buffer is left.
	// Chat text is always kept.
	draft := a.input.Text()
	if sensitiveLine(draft) {
		draft = ""
	}
	// Up keeps what was typed aside, where Down would bring it back.
	if v := a.historyView(); v != nil && sensitiveLine(v.histScratch) {
		v.histScratch, v.histIdx = "", -1
	}
	if a.onConsole() {
		a.console.view.draft = draft
	}
	if n, _ := a.currentBuffer(); n != nil {
		if draft == "" {
			n.view(a.sel.name).typedFor = ""
		}
		n.view(a.sel.name).draft = draft
		n.TypingStop()
	}
}

// markSelectedRead marks everything in the buffer on screen as read, as long
// as the window has focus: lines that arrive while it is in the background
// stay unread.
func (a *App) markSelectedRead() {
	if n, _ := a.currentBuffer(); n != nil && a.mgr.Focused {
		n.MarkRead(a.sel.name)
	}
}

func (a *App) collectMentions() []mentionLine {
	var out []mentionLine
	for _, n := range a.networks() {
		for _, b := range n.State.Buffers {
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

// mentionsOnScreen reports whether the Mentions view is what the window shows.
func (a *App) mentionsOnScreen() bool { return a.sel.net == nil && !isPane(a.sel.name) }

// viewMentions keeps the Mentions view current while it is on screen and, if
// the window has focus, counts the mentions listed there as read.
func (a *App) viewMentions() {
	if !a.mentionsOnScreen() {
		return
	}
	// Collecting walks every line, so do it only when something arrived.
	lines := 0
	for _, n := range a.networks() {
		for _, b := range n.State.Buffers {
			lines += b.Dropped + len(b.Entries)
		}
	}
	if lines != a.mentionLines {
		a.mentionLines = lines
		a.mentions = a.collectMentions()
	}
	if !a.mgr.Focused {
		return
	}
	for _, n := range a.networks() {
		for _, b := range n.State.Buffers {
			if b.Highlights > 0 {
				n.MarkHighlightsRead(b.Name)
			}
		}
	}
}

func (a *App) totalMentions() int {
	total := 0
	for _, n := range a.networks() {
		for _, b := range n.State.Buffers {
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
	// The order of the sidebar. A network whose parent isn't listed comes last.
	nets := a.sidebarNetworks()
	for _, n := range a.listedNetworks() {
		if !slices.Contains(nets, n) {
			nets = append(nets, n)
		}
	}
	for _, n := range nets {
		for _, name := range n.Buffers() {
			if a.hiddenRow(n, name) {
				continue
			}
			out = append(out, bufferRef{n, name})
		}
	}
	return out
}

func (a *App) indexOf(refs []bufferRef) int {
	for i, r := range refs {
		if r.net == a.sel.net && a.sel.net != nil && a.sel.net.State.Roster.Same(r.name, a.sel.name) {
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
		b := r.net.State.Buffer(r.name)
		if (mentionsOnly && b.Highlights > 0) || (!mentionsOnly && b.Unread > 0) {
			a.selectBuffer(r.net, r.name)
			return
		}
	}
	// What hosts have said is waiting in the merged window.
	if !mentionsOnly && a.merged() && !a.onConsole() && a.consoleUnread() > 0 {
		a.selectBuffer(nil, consoleView)
	}
}

// closeBuffer closes the current buffer: it parts a channel and hides the
// conversation. Closing Server disconnects the network, except for a network of
// an Injected account, which only leaves the sidebar.
func (a *App) closeBuffer() {
	if a.onHelp() {
		a.closeHelp()
		return
	}
	n, _ := a.currentBuffer()
	if n == nil {
		return
	}
	name := a.sel.name
	if n.Guest() && n.Parent == nil && name == "Server" {
		a.disconnect(n)
		return
	}
	a.noteLeaving(n, name)
	n.CloseBuffer(name)
	if n.IsHostWindow(name) {
		n.Notice("Server", "Closed the host's window here. /go Irkki @ "+n.Label()+" brings it back.")
	}
	switch {
	case name != "Server":
		a.closedTo(n)
	case n.InjectedGroup() || n.Guest() && n.Parent != nil:
		a.closedTo(a.netOf(n.Parent))
	}
}

// totalUnread counts unread lines in every buffer that is not muted. Mentions
// are counted separately, so a muted buffer still contributes only those.
func (a *App) totalUnread() int {
	total := 0
	for _, n := range a.networks() {
		for _, name := range n.Buffers() {
			if !n.Muted(name) && !a.flatHome(n, name) {
				u, _ := bufferCounts(n.State.Buffer(name))
				total += u
			}
		}
	}
	return total
}

// windowTitle is the title of the window: the name, with the mention and
// unread counts in front when there are any.
func windowTitle(mentions, unread int) string {
	var parts []string
	if mentions > 0 {
		parts = append(parts, fmt.Sprintf("%d mentions", mentions))
		if mentions == 1 {
			parts[0] = "1 mention"
		}
	}
	if unread > 0 {
		parts = append(parts, fmt.Sprintf("%d unread", unread))
	}
	if len(parts) == 0 {
		return "Irkki"
	}
	return "(" + strings.Join(parts, ", ") + ") Irkki"
}

// updateTitle puts the counts in the window title. It asks the window only
// when the text changes, never once per frame.
func (a *App) updateTitle() {
	t := windowTitle(a.totalMentions(), a.totalUnread())
	if t == a.title {
		return
	}
	a.title = t
	if w := a.win.Load(); w != nil {
		w.Option(app.Title(t))
	}
}

// nickPick names a member of one channel on one network.
type nickPick struct{ net, channel, nick string }
