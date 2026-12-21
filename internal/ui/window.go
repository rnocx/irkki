package ui

import (
	"context"
	"encoding/json"

	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/layout"

	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/share"
	"github.com/rnocx/irkki/internal/windowfx"
)

// All view state belongs to Fyne's UI goroutine. Workers only hand back results
// through fyne.Do. Each connection has a generation to reject stale callbacks.
type view struct {
	diagnostics       core.Diagnostics
	scriptNotice      *statusNotice // a script's message on the status line
	typing            *core.Typing  // who is typing, per buffer
	typingSender      core.TypingSender
	typingTimer       *time.Timer
	typingHint        *canvas.Text // who is typing, at the right end of the input bar
	rowCache          *messageRowCache
	closedBuffers     core.ClosedBuffers
	tunnelTestCancel  context.CancelFunc
	relayState        *relayState
	relayOwner        *view
	disconnecting     bool
	timeline          timelineState
	bouncerParent     *view
	bouncerControl    bool
	upstreamState     string
	discovery         *networkDiscovery
	sojuNetworks      *sojuNetworksDialog
	olderButton       *widget.Button
	previewJobs       map[string]context.CancelFunc
	groupNicks        bool
	colorNicklist     bool
	nickRows          []nickRow
	adaptiveState     *adaptiveState
	workspace         *workspace
	connectionContext context.Context
	bufferManager     *widget.List
	w                 fyne.Window
	profileBase       []connectionProfile
	profiles          []connectionProfile
	profile           connectionProfile
	sessionPassword   string
	sessionContext    context.Context
	connectionCancel  context.CancelFunc
	sessionID         int
	retry             core.Reconnector
	hidden, closing   map[string]bool
	ignoreRules       []string
	quietEvents       bool
	hideEvents        bool // hide join/part/quit lines
	individualEvents  bool
	hasGroups         bool
	groupsOpen        bool
	eventControls     *fyne.Container
	eventSelect       *widget.Select
	allEvents         *widget.Button
	foldedTail        *widget.Button
	tailStart         int
	discoveryEcho     discoveryOrigin
	selAnchor         *messageBox // row a drag started on
	selRows           []*messageBox
	nickPrefix        string // from the config file only
	nickSuffix        string
	showModes         bool // put the highest status symbol before a nick in chat
	lastSpoke         map[string]time.Time
	browser           *channelBrowser

	bufferWidth, nickWidth           float32
	bufferDivider, nickDivider       *panelDivider
	transfer, pasteQueue             *transferJob
	customThemes                     []customTheme
	fontPath                         string
	chromeLabels                     []*canvas.Text
	surfaces                         []*canvas.Rectangle
	app                              fyne.App
	nextID                           uint64
	pendingEchoes                    map[string][]pendingEcho
	counts                           *core.Counters
	sharedTimer                      *time.Timer
	lastRead                         map[string]uint64
	drafts, topics                   map[string]string
	mentions                         []mentionRef
	mentionsUnseen                   int
	mentionSeenThrough               uint64
	newMessages                      *widget.Button
	mentionsPane                     *widget.List
	transcript                       *fyne.Container // the chat area; panes are stacked into it
	mentionsEmpty                    *widget.Label
	mentionRows                      []networkMention
	joinKeys                         map[string]string // channel keys used this session, kept in memory only so a reconnect can rejoin
	search                           *chatEntry
	searchBar                        *fyne.Container
	searchCount                      *widget.Label
	divider                          uint64
	rendering                        bool
	inputHistory                     map[string][]string
	historyIndex                     int
	historyScratch                   string
	shortcutHandlers                 map[string]func()
	boundShortcuts                   []fyne.Shortcut
	completion                       *completion
	completionRequest                uint64
	completionBusy                   bool
	notifications, timestamps        bool
	highlightWords                   []string
	roster                           *irc.Roster
	memberButton, networkButton      *widget.Button
	back                             *widget.Button
	scriptButton, windowAction       *widget.Button
	recoveryAction                   *widget.Button
	heading                          *fyne.Container
	recovery                         core.Recovery
	heldDrafts                       map[string]bool
	draftReview                      *fyne.Container
	draftDestination                 *widget.Label
	memberList                       *widget.List
	memberTitle                      *canvas.Text
	memberHint                       *widget.Label
	members                          []irc.Member
	nickPanel                        *fyne.Container
	bufferPanel                      *fyne.Container
	frame                            *fyne.Container
	main                             fyne.CanvasObject
	buffersCollapsed, nicksCollapsed bool
	viewMenu                         *fyne.MainMenu
	showNetworks, showMembers        *fyne.MenuItem
	client                           chatClient
	cancel                           context.CancelFunc
	generation                       int
	ready                            bool
	connectionStatus                 string
	connectionError                  string
	connectionBanner                 *widget.Label
	offlineChannels                  []string
	resumeBuffer                     string
	nick, target                     string
	channels                         []string
	history                          map[string][]chatLine
	feed                             *fyne.Container
	title                            *canvas.Text
	subtitle                         *widget.Label
	topicArea                        *fyne.Container
	empty                            fyne.CanvasObject
	emptyTitle                       *canvas.Text
	emptyHint                        *canvas.Text
	emptyAction                      *widget.Button
	sendButton                       *widget.Button
	scroll                           *container.Scroll
	sidebar                          *widget.List
	status                           *widget.Label
	input                            *chatEntry
}

func New(a fyne.App) fyne.Window {
	s := newWorkspace(a)
	s.watchConfig()
	return s.w
}
func textLabel(s string, size float32, c color.Color, bold bool) *canvas.Text {
	t := canvas.NewText(s, c)
	t.TextSize = size * activeFontSize / 13
	t.TextStyle.Monospace = true
	t.TextStyle.Bold = bold
	return t
}
func inset(o fyne.CanvasObject, p float32) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(p, p, p, p), o)
}
func (v *view) surface(o fyne.CanvasObject, c color.Color) fyne.CanvasObject {
	rect := canvas.NewRectangle(c)
	v.surfaces = append(v.surfaces, rect)
	return container.NewStack(rect, o)
}
func flatButton(label string, fn func()) *widget.Button {
	b := widget.NewButton(desktopButtonText(label), fn)
	b.Importance = widget.LowImportance
	return b
}
func newView(a fyne.App) *view { return makeView(a, nil) }
func makeView(a fyne.App, host fyne.Window) *view {
	ownsWindow := host == nil
	if host == nil {
		host = a.NewWindow("Irkki IRC")
	}
	v := &view{w: host, app: a, history: map[string][]chatLine{}, channels: []string{"Server"}, target: "Server", counts: core.NewCounters(), lastRead: map[string]uint64{}, drafts: map[string]string{}, topics: map[string]string{}, inputHistory: map[string][]string{}, historyIndex: -1}
	v.hidden = map[string]bool{}
	v.closing = map[string]bool{}
	v.lastSpoke = map[string]time.Time{}
	_ = json.Unmarshal([]byte(a.Preferences().String("connections")), &v.profiles)
	v.ignoreRules = strings.FieldsFunc(a.Preferences().String("ignoreRules"), func(r rune) bool { return r == ',' || r == '\n' })
	v.quietEvents = a.Preferences().Bool("quietEvents")
	v.hideEvents = a.Preferences().BoolWithFallback("hideEvents", false)
	v.individualEvents = a.Preferences().Bool("individualEvents")
	v.colorNicklist = a.Preferences().BoolWithFallback("colorNicklist", true)
	v.groupNicks = a.Preferences().BoolWithFallback("groupNicks", true)
	v.adaptiveState = &adaptiveState{}
	v.loadAppearance()
	p := a.Preferences()
	v.timestamps = p.BoolWithFallback("timestamps", true)
	v.notifications = p.Bool("notifications")
	v.highlightWords = strings.Split(p.String("highlightWords"), ",")
	v.showModes = p.Bool("showModes")
	if cfg, err := core.LoadConfig(); err == nil {
		if cfg.HighlightKeywords != nil {
			v.highlightWords = append([]string(nil), cfg.HighlightKeywords...)
		}
		v.nickPrefix, v.nickSuffix = cleanNickAffix(cfg.Theme.NickPrefix), cleanNickAffix(cfg.Theme.NickSuffix)
		v.showModes = v.showModes || cfg.Theme.ShowModes
	}
	v.buffersCollapsed = p.Bool("buffersCollapsed")
	v.nicksCollapsed = p.BoolWithFallback("nicksCollapsed", true)
	v.heldDrafts = map[string]bool{}
	v.bufferWidth = savedPanelWidth(p.FloatWithFallback("bufferWidth", 210))
	v.nickWidth = savedPanelWidth(p.FloatWithFallback("nickWidth", 168))
	v.roster = irc.NewRoster()
	v.feed = container.New(&transcriptLayout{})
	v.scroll = container.NewVScroll(v.feed)
	v.status = widget.NewLabel("Offline · ready when you are")
	v.status.Truncation = fyne.TextTruncateEllipsis
	v.title = v.chromeLabel("Server activity", 13, foreground, true)
	v.subtitle = widget.NewLabel("Connection events and network notices")
	v.subtitle.Truncation = fyne.TextTruncateEllipsis
	v.sidebar = widget.NewList(func() int { return len(v.sidebarEntries()) }, func() fyne.CanvasObject { return newSidebarItem() }, func(i widget.ListItemID, o fyne.CanvasObject) {
		rows := v.sidebarEntries()
		if i < len(rows) {
			o.(*sidebarItem).set(rows[i])
		}
	})
	v.sidebar.HideSeparators = true
	v.sidebar.OnSelected = v.chooseSidebarRow
	v.input = newChatEntry()
	v.input.complete = v.completeInput
	v.input.completeBack = func() { v.completeDirection(true) }
	v.input.history = v.cycleHistory
	v.input.shortcut = v.handleShortcut
	v.input.paste = func(text string) bool {
		if share.NeedsGuard(text, v.target) {
			v.reviewPaste(text)
			return true
		}
		return false
	}
	v.input.OnChanged = v.typingChanged
	v.input.OnSubmitted = func(s string) { v.send(s) }
	v.sendButton = iconButton(theme.MailSendIcon(), func() { v.send(v.input.Text) })
	v.sendButton.Importance = widget.HighImportance
	connect := iconButton(theme.ContentAddIcon(), v.connectDialog)
	networkLabel := v.chromeLabel("Networks", 12, muted, true)
	network := horizontalInset(container.NewBorder(nil, nil, nil, connect, container.NewHBox(networkLabel)), 2, 0)
	disconnect := iconButton(theme.LogoutIcon(), v.disconnect)
	footer := container.NewVBox(widget.NewSeparator(), container.NewBorder(nil, nil, nil, container.NewHBox(disconnect, v.settingsButton(theme.SettingsIcon())), v.status))
	side := v.surface(inset(container.NewBorder(network, footer, nil, nil, v.sidebar), 10), panel)
	width := canvas.NewRectangle(color.Transparent)
	width.SetMinSize(fyne.NewSize(sidebarMinimum, 0))
	v.bufferPanel = container.NewStack(width, side)
	v.search = newChatEntry()
	v.search.shortcut = v.handleShortcut
	v.search.SetPlaceHolder("Search messages in this buffer…")
	v.searchCount = widget.NewLabel("")
	v.search.OnChanged = func(string) {
		if !v.rendering {
			v.renderLines()
		}
	}
	v.searchBar = container.NewBorder(nil, nil, nil, container.NewHBox(v.searchCount, iconButton(theme.CancelIcon(), v.toggleSearch)), v.search)
	v.searchBar.Hide()
	v.olderButton = flatButton("Load earlier messages", func() { v.requestHistory(v.target, true) })
	v.olderButton.Hide()
	v.newMessages = flatButton("↓", func() { v.scroll.ScrollToBottom(); v.markRead(v.target) })
	v.newMessages.Hide()
	v.scroll.OnScrolled = func(fyne.Position) {
		v.updateHistoryButton()
		if v.transcriptVisible() && !v.rendering && v.atBottom() && v.search.Text == "" {
			v.markRead(v.target)
		}
		v.updateScrollIndicator()
	}
	v.topicArea = container.NewStack(v.subtitle)
	v.connectionBanner = widget.NewLabel("")
	v.connectionBanner.Wrapping = fyne.TextWrapWord
	v.connectionBanner.TextStyle.Bold = true
	v.connectionBanner.Hide()
	v.initEventControls()
	v.memberButton = flatButton("Members", v.toggleNicks)
	v.memberButton.Hide()
	v.networkButton = flatButton("Networks", v.networkStatus)
	v.scriptButton = flatButton("", func() {
		if v.workspace != nil {
			v.workspace.scriptCommand("/script events")
		}
	})
	v.scriptButton.Hide()
	v.windowAction = flatButton("", func() {})
	v.windowAction.Hide()
	v.back = flatButton("", nil)
	v.back.Hide()
	v.heading = container.NewBorder(nil, nil, horizontalInset(v.title, 6, 2), container.NewHBox(v.back, v.windowAction, iconButton(theme.SearchIcon(), v.toggleSearch), v.allEvents, v.memberButton), v.topicArea)
	header := horizontalInset(v.heading, 14, 0)
	v.memberTitle = v.chromeLabel("Members", 12, muted, false)
	v.memberHint = widget.NewLabel("Waiting for member list…")
	v.memberHint.Wrapping = fyne.TextWrapWord
	v.memberList = widget.NewList(func() int { return len(v.nickRows) }, func() fyne.CanvasObject { n := v.nickTag("", ""); n.compact = true; return n }, func(i widget.ListItemID, o fyne.CanvasObject) { v.updateNickRow(i, o.(*nickTag)) })
	v.memberList.HideSeparators = true
	memberWidth := canvas.NewRectangle(color.Transparent)
	memberWidth.SetMinSize(fyne.NewSize(sidebarMinimum, 0))
	v.nickPanel = container.NewStack(memberWidth, v.surface(inset(container.NewBorder(container.NewVBox(v.memberTitle, v.memberHint), nil, nil, nil, v.memberList), 10), panel))
	v.emptyTitle = v.chromeLabel("Not connected", 13, foreground, true)
	v.emptyHint = v.chromeLabel("Connect to a network to begin.", 13, muted, false)
	v.emptyAction = flatButton("[connect]", v.connectDialog)
	v.empty = container.NewCenter(container.NewVBox(container.NewCenter(v.emptyTitle), container.NewCenter(v.emptyHint), container.NewCenter(v.emptyAction)))

	v.input.TextStyle.Monospace = true
	v.typingHint = v.chromeLabel(defaultHint, 10, muted, false)
	composer := container.NewBorder(nil, nil, iconButton(theme.MailAttachmentIcon(), func() { v.chooseShareFile(v.target) }), container.NewHBox(container.NewCenter(v.typingHint), inset(v.sendButton, 1)), v.input)
	composeArea := horizontalInset(v.roundedPanel(horizontalInset(composer, 4, 1), 8), 8, 3)
	v.mentionsPane = v.newMentionsPane()
	v.mentionsEmpty = widget.NewLabel("No mentions yet")
	v.mentionsEmpty.Hide()
	transcript := container.NewStack(v.scroll, v.empty, v.mentionsPane, container.NewCenter(v.mentionsEmpty))
	v.transcript = transcript
	v.draftDestination = widget.NewLabel("")
	v.draftDestination.Truncation = fyne.TextTruncateEllipsis
	v.draftReview = container.NewBorder(nil, nil, nil, container.NewHBox(flatButton("Keep editing", v.keepEditing), flatButton("Send now", v.sendReviewed)), v.draftDestination)
	v.draftReview.Hide()
	v.recoveryAction = flatButton("Reconnect", v.retryNow)
	v.recoveryAction.Hide()
	actions := container.NewHBox(v.recoveryAction, v.networkButton, v.scriptButton, v.eventControls)
	main := container.NewBorder(container.NewVBox(container.NewBorder(nil, nil, nil, actions, v.connectionBanner), header, v.searchBar, v.olderButton, widget.NewSeparator()), container.NewVBox(v.newMessages, v.draftReview, composeArea), nil, nil, horizontalInset(transcript, 16, 8))

	v.main = main
	v.bufferDivider = newPanelDivider(v, false)
	v.nickDivider = newPanelDivider(v, true)
	v.frame = container.NewWithoutLayout(v.bufferPanel, v.bufferDivider, main, v.nickDivider, v.nickPanel)
	v.frame.Layout = &panelLayout{view: v}
	if ownsWindow {
		v.w.SetContent(v.frame)
		v.w.Resize(fyne.NewSize(1120, 740))
		v.w.SetOnClosed(v.disconnect)
		v.installShortcuts()
	}
	a.Lifecycle().SetOnEnteredForeground(func() {
		fyne.Do(func() {
			if windowfx.Supported(v.w) {
				_ = windowfx.Apply(v.w, a.Preferences().FloatWithFallback("opacity", 1))
			}
			v.refreshAdaptive(true)
		})
	})
	v.sidebar.Select(0)
	v.updateComposer()
	v.refreshMembers()
	return v
}
func (v *view) updateComposer() {
	v.refreshDraftReview()
	v.updateHistoryButton()
	v.emptyTitle.Text = "Not connected"
	v.emptyHint.Text = "Connect to a network to begin."
	v.emptyAction.Show()
	v.emptyAction.SetText("Connect to a network")
	v.emptyAction.OnTapped = v.connectDialog
	if v.ready {
		v.emptyTitle.Text = "Connected"
		v.emptyHint.Text = "/join #channel to start a conversation"
		v.emptyAction.SetText("Join a channel")
		v.emptyAction.OnTapped = v.joinDialog
		if v.target != "Server" {
			v.emptyTitle.Text = "Welcome to " + v.target
			v.emptyHint.Text = "The conversation starts with a hello."
			v.emptyAction.Hide()
		}
	}
	v.emptyTitle.Refresh()
	v.emptyHint.Refresh()

	if v.workspace != nil && v.workspace.paneShowing(v) {
		v.input.Disable()
		v.sendButton.Disable()
		return
	}
	if v.recovery.Active && v.target != "Server" {
		v.sendButton.SetIcon(theme.DocumentIcon())
		v.sendButton.SetText("Keep draft")
	} else if v.sendButton.Text != "" {
		v.sendButton.SetText("")
		v.sendButton.SetIcon(theme.MailSendIcon())
	}
	v.input.Enable()
	v.sendButton.Enable()
	if remote, ok := v.client.(*relayCommands); ok {
		if gate, ok := remote.session.(interface{ APIScopeAllowed(string) bool }); ok && !gate.APIScopeAllowed("send") {
			v.sendButton.Disable()
			v.input.SetPlaceHolder("Read-only Injected token · /help for local commands")
			return
		}
	}

	if !v.ready {
		v.input.SetPlaceHolder("Offline · draft a message or use /help")
		if v.recovery.Active && v.target != "Server" {
			v.input.SetPlaceHolder("Draft only · " + v.target)
		}
	} else if v.target == "Server" {
		v.input.SetPlaceHolder("/join #channel · /query nickname · /help")
	} else if isChannel(v.target) && !v.roster.Has(v.target) {
		v.input.SetPlaceHolder("/join " + v.target + " to rejoin")
	} else {
		v.input.SetPlaceHolder("Message " + v.target)
	}

}
func (v *view) disconnect() { v.disconnectSession(false) }
func (v *view) disconnectSession(recovering bool) {
	v.closeSojuNetworksDialog()
	if v.tunnelTestCancel != nil {
		v.tunnelTestCancel()
		v.tunnelTestCancel = nil
	}
	if v.disconnecting {
		return
	}
	if v.relayOwner != nil && !v.relayOwner.disconnecting {
		v.relayOwner.disconnect()
		return
	}
	if !recovering {
		v.recovery = core.Recovery{}
	}
	if v.ready || v.client != nil {
		v.diagnostics.End(v.diagnosticIRC(), nil)
	}
	v.disconnecting = true
	defer func() { v.disconnecting = false }()
	if v.ready {
		v.emitScript("disconnect")
	}
	v.profile.SSHSecret = ""
	v.profile.RelayTOTP = ""
	if v.workspace != nil {
		v.workspace.disconnectChildren(v)
	}
	v.cancelPreviews()
	v.timeline.pending = nil
	v.discovery = nil
	v.sessionID++
	v.sessionPassword = ""
	v.stopBrowser()
	if v.connectionCancel != nil {
		v.connectionCancel()
	}
	v.cancelTransfers()
	v.generation++
	v.ready = false
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	if v.client != nil {
		v.client.Close()
		v.client = nil
	}
	v.roster = irc.NewRoster()
	v.suspendConnectionBuffers()
	v.refreshMembers()
	v.setConnectionStatus("Offline · disconnected")
	if v.workspace != nil {
		v.workspace.refreshTab(v)
	}
	v.updateComposer()
}

// event handles one thing the server sent. Scripts hear about joins, parts and
// quits first, and get a fresh view of the network afterwards.
func (v *view) event(e irc.Event) {
	v.emitMembership(e)
	v.handleEvent(e)
	v.scriptsChanged()
}
func (v *view) handleEvent(e irc.Event) {
	if e.Status != "" {
		target := "Server"
		if e.StatusPeer != "" {
			for _, ch := range v.channels {
				if v.roster.Same(ch, e.StatusPeer) {
					target = ch
					break
				}
			}
		}
		v.append(target, e.Status)
		return
	}
	if e.Err != nil {
		v.connectionLost(e.Err)
		return
	}
	if e.History != nil {
		v.receiveHistory(e.History)
		return
	}
	if e.Netsplit {
		v.emitScript("netsplit")
		return
	}
	m := e.Message
	v.awayEvent(m)
	if v.typingMessage(m) {
		return
	}
	if v.timelineMessage(m) || v.bouncerMessage(m) {
		return
	}
	if (m.Command == "442" || m.Command == "403") && len(m.Params) > 1 {
		channel := v.canonical(m.Params[1])
		wasClosing := v.closing[channel]
		delete(v.closing, channel)
		if wasClosing {
			v.roster.Apply(irc.Message{Prefix: v.nick, Command: "PART", Params: []string{channel}}, v.nick)
			v.closeLocalBuffer(channel)
		}
	}
	if v.closedBuffers.Swallows(v.roster, v.nick, m) {
		// Keep protocol membership current without reopening a locally closed tab.
		v.roster.Apply(m, v.nick)
		return
	}
	affected := v.channelsForNick(m.Nick())
	v.roster.Apply(m, v.nick)
	if v.presenceEvent(m) {
		return
	}
	v.refreshMembers()
	v.updateComposer()
	if m.Command == "001" {
		v.ready = true
		v.diagnostics.Connected(v.diagnosticIRC())
		v.connectionError = ""
		v.restoreConnectionBuffers()
		v.emitScript("connect")
		v.retry.Reset()
		if v.workspace != nil {
			v.workspace.refreshTab(v)
		}
		if len(m.Params) > 0 {
			v.nick = m.Params[0]
		}
		v.status.SetText("Connected as " + v.nick)
		v.setConnectionStatus(v.status.Text)
		if v.upstreamState != "" {
			v.status.SetText(v.profile.Name + " · upstream " + v.upstreamState)
		}
		v.updateComposer()
		v.registeredTimeline()
		v.finishRecovery()
		if !v.bouncerControl {
			v.autojoin()
		}
	}
	if m.Command == "NICK" && v.roster.Same(m.Nick(), v.nick) && len(m.Params) > 0 {
		v.nick = m.Params[0]
		v.status.SetText("Connected as " + v.nick)
		v.refreshMembers()
	}
	if m.Command == "JOIN" && len(m.Params) > 0 && v.roster.Same(m.Nick(), v.nick) {
		v.rememberChannel(m.Params[0], true)
		v.ensureBuffer(m.Params[0], v.target == "Server" && v.isForegroundView())
		v.requestHistory(m.Params[0], false)
	}
	if target, topic, ok := core.TopicChange(m); ok {
		if topic == "" {
			delete(v.topics, v.canonical(target))
		} else {
			v.topics[v.canonical(target)] = topic
		}
		if v.roster.Same(v.target, target) {
			v.render()
		}
		return
	}
	if v.browserMessage(m) {
		return
	}
	if v.membershipNotice(m, affected) {
		return
	}
	if m.Command == "TAGMSG" {
		return
	} // Tag-only traffic is not a chat line.
	if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(m.Params) >= 2 {
		if v.ignored(m.Prefix) && !v.roster.Same(m.Nick(), v.nick) {
			return
		}
		v.lastSpoke[v.roster.Fold(m.Nick())] = time.Now()
		target := m.Params[0]
		if m.Command == "NOTICE" && !strings.Contains(m.Prefix, "!") {
			target = "Server"
		}
		if v.roster.Same(target, v.nick) {
			target = m.Nick()
		}
		text := m.Params[1]
		action := strings.HasPrefix(text, "\x01ACTION ") && strings.HasSuffix(text, "\x01")
		if action {
			text = strings.TrimSuffix(strings.TrimPrefix(text, "\x01ACTION "), "\x01")
		}
		// Other CTCP requests are status messages, not chat or executable commands.
		if !action && strings.HasPrefix(text, "\x01") {
			kind := "request"
			if m.Command == "NOTICE" {
				kind = "reply"
			}
			v.append("Server", m.Nick()+" CTCP "+kind+": "+plainIRC(strings.Trim(text, "\x01")))
			return
		}
		v.ensureBuffer(target, false)
		line := chatLine{Author: m.Nick(), Text: text, Action: action, At: m.Time(time.Now()), ServerTime: m.HasServerTime(), Account: m.Tags["account"], MessageID: m.Tags["msgid"], Lock: otr.ParseLock(m.Tags[otr.LockTag])}
		own := v.roster.Same(m.Nick(), v.nick)
		if own && m.Command == "PRIVMSG" && v.reconcileIRCPending(target, line) {
			return
		}
		v.addLine(target, line, !own)
		return
	}
	if m.Command == "353" || m.Command == "366" {
		return
	}
	if target, text, ok := core.StandardReply(m); ok {
		if target != "Server" {
			v.ensureBuffer(target, false)
		}
		v.addLine(target, chatLine{Text: text, At: m.Time(time.Now())}, false)
		return
	}

	v.addLine("Server", chatLine{Text: m.Prefix + " " + m.Command + " " + strings.Join(m.Params, " "), At: m.Time(time.Now())}, false)
}
func (v *view) addChannel(s string) { v.ensureBuffer(s, true) }
func (v *view) joinDialog() {
	e := widget.NewEntry()
	e.SetText("#")
	key := widget.NewPasswordEntry()
	key.SetPlaceHolder("only if the channel has one")
	dialog.NewForm("Join channel", "Join", "Cancel", []*widget.FormItem{widget.NewFormItem("Channel", e), widget.NewFormItem("Key", key)}, func(ok bool) {
		if ok {
			channel, secret := strings.TrimSpace(e.Text), key.Text
			v.reopenClosedBuffer(channel)
			if secret != "" {
				v.rememberJoinKey(channel, secret)
			}
			v.perform(func(c chatClient) error { return c.JoinKey(channel, secret) }, nil)
		}
	}, v.w).Show()
}
func (v *view) perform(fn func(chatClient) error, success func()) {
	if v.client == nil || !v.ready {
		dialog.ShowInformation("Not ready", "Connect and wait for registration first.", v.w)
		return
	}
	c, gen := v.client, v.generation
	go func() {
		err := fn(c)
		if err == nil && success == nil {
			return
		}
		fyne.Do(func() {
			if gen != v.generation {
				return
			}
			if err != nil {
				dialog.ShowError(err, v.w)
			} else if success != nil {
				success()
			}
		})
	}()
}

func (v *view) performChat(fn func(chatClient) error, success, failure func()) {
	if v.client == nil || !v.ready {
		dialog.ShowInformation("Not ready", "Connect and wait for registration first.", v.w)
		if failure != nil {
			failure()
		}
		return
	}
	c, gen := v.client, v.generation
	go func() {
		err := fn(c)
		if err == nil && success == nil {
			return
		}
		fyne.Do(func() {
			if gen != v.generation {
				return
			}
			if err != nil {
				dialog.ShowError(err, v.w)
				if failure != nil {
					failure()
				}
			} else if success != nil {
				success()
			}
		})
	}()
}

// reconcileIRCPending settles a line shown when you pressed Enter against the
// server's echo of it, so the message appears once. It reports whether the echo
// matched something you sent from this window.
func (v *view) reconcileIRCPending(target string, authoritative chatLine) bool {
	for key, queue := range v.pendingEchoes {
		if !v.roster.Same(key, target) {
			continue
		}
		for i, p := range queue {
			if !irc.EchoMatches(p.text, authoritative.Text) || p.action != authoritative.Action {
				continue
			}
			v.pendingEchoes[key] = append(queue[:i], queue[i+1:]...)
			canonical := v.canonical(target)
			for j := range v.history[canonical] {
				if v.history[canonical][j].ID != p.lineID {
					continue
				}
				authoritative.ID = p.lineID
				authoritative.Unread = v.history[canonical][j].Unread
				v.history[canonical][j] = authoritative
				if v.target == canonical {
					v.renderLines()
				}
				return true
			}
			// The pending line was trimmed from history; show the echo instead.
			return false
		}
	}
	return false
}
