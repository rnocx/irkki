// Package tui is Irkki's terminal frontend. All mutable view/state access is
// confined to tview's event loop; workers only submit immutable results.
package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/completion"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/keybind"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/termquery"
	"github.com/rnocx/irkki/internal/tunnel"
	"github.com/rnocx/irkki/internal/upgrade"
	"github.com/rnocx/irkki/internal/webbridge"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type network struct {
	hostBusy   bool // a host report is on its way
	unattended bool // connected from elsewhere
	// askCert marks a connection attempt made from here, until it first fails.
	askCert         bool
	askedAt         askState
	usedCode        bool   // signed in with a one-time code
	hideHost        bool   // its host window is shown in the merged Irkki window
	noted           string // the last relay state written to the Irkki window
	whois           map[string]*irc.Roster
	masks           *core.MaskList
	maskServer      string
	merged          core.TranscriptCache
	windows         relay.Windows
	loadingUnread   map[relay.ID]*core.Buffer
	weeChatClock    string
	diagnostics     core.Diagnostics
	monitors        map[string]bool
	metadata        map[string]relay.Buffer
	secret          string
	retry           core.Reconnector
	recovery        core.Recovery
	status          string
	away            bool // set by the server's 305 and 306 replies, read by scripts
	connectionError string
	offlineBuffers  []*core.Buffer
	resumeBuffer    string
	// shown and kept serve a relay guest: labels and drafts that outlive a
	// reconnect. See remote_drafts.go.
	shown map[string]relay.Buffer
	kept  map[string]keptDraft
	// forgetDrafts is set when the remote's address changes. leaving is the
	// buffer the user last closed, at leftAt.
	forgetDrafts      bool
	leaving           string
	leftAt            time.Time
	resumeSplitBuffer string
	views             map[string]*bufferView
	closed            core.ClosedBuffers
	joinKeys          map[string]string // channel keys used this session; kept in memory only, to rejoin after a reconnect
	historyPending    map[string]bool
	remoteWindows     map[relay.ID]remoteWindow
	// Guest only: the newest line seen on this connection, for alerts, and who
	// is typing in each buffer.
	remoteSeen    uint64
	remoteAlerts  bool
	remoteTyping  map[string]string
	ctx           context.Context
	profile       core.Profile
	state         *core.State
	cancel        context.CancelFunc
	irc           *irc.Client
	relay         relay.Session
	ids           map[relay.ID]string
	scriptIDs     *sync.Map // buffer names by relay id, readable off the UI goroutine
	remote        map[string]relay.ID
	parkedQueries map[relay.ID]relay.Buffer // Injected history without an active conversation
	awaited       *awaitedQuery             // a script's /query on a relay
	groups        map[string]relay.Group
	sojuNetworks  map[string]core.DiscoveredNetwork
	zncNetworks   map[string]core.DiscoveredNetwork
	znc           zncDiscovery
	play          core.Replay
	playDirty     bool
	generation    int
	typing        *core.Typing // who is typing, per buffer
	pending       map[string][]pendingEcho
	pendingSeq    uint64
	lastAlert     time.Time
	topicAsked    map[string]time.Time // channels where a bare /topic is waiting for the server's answer
	fset          *fsetSession
}

type pendingEcho struct {
	target, text string
	action       bool
	created      time.Time
	lineID       string
}
type selection struct {
	n    *network
	name string
}
type app struct {
	usedNicks                      usedNicks
	native                         relayControl
	remoteSaving                   map[string]bool
	remoteStartupDone              bool
	relayAutoDone                  bool
	remoteGeneration               map[string]uint64
	browser                        webControl
	web, nativeView                *webView
	remoteSearch                   uint64
	nickCtx                        selection // the buffer being drawn, so nicks can show their status symbol
	posting                        bool
	redrawTimer                    *time.Timer
	chatCache                      *transcriptCache
	credentialStorePending         bool
	hostReading                    bool            // a password read for a guest
	hostChanging                   map[string]bool // networks a guest is changing
	bannerNetworks                 []*network
	retryWatch                     atomic.Bool
	studio                         scriptStudio
	scriptBusy                     bool
	scriptRowsCache                []scriptRow
	scripts                        *script.Manager                // Lua scripts; nil when there is no config folder
	scriptCtx                      atomic.Pointer[script.Context] // read-only view for script goroutines
	scriptMembersAt                time.Time                      // when member lists were last copied into scriptCtx
	scriptMembersDue               bool                           // a deferred refresh is scheduled
	scriptIn                       chan func()                    // input filters, one at a time, in order
	scriptOut                      chan func()                    // script sends, one at a time, in order
	scriptUI                       chan func()                    // script output for the UI; see scriptPost
	statusKeys                     string                         // shortcut hints shown after a network status in the bar
	statusWithKeys                 bool                           // the current message is a network status that keeps the hints
	statusBase                     string                         // what the status bar shows when no typing indicator is using it
	statusAt                       time.Time                      // when a message last set the status bar
	typingShown                    bool                           // the status bar currently shows who is typing
	typingSender                   core.TypingSender              // our own typing notifications
	typingNet                      *network                       // the network typingSender last sent on
	typingQuiet                    bool                           // composer text set by Irkki, not typed
	typingWatch                    atomic.Bool                    // something is waiting on the clock
	previous                       selection                      // the buffer read before the current one (for Alt+/)
	escAt                          time.Time                      // when Esc was last pressed, for the Esc-then-key fallback
	keys                           keybind.Bindings
	completion                     *completion.State
	completionRequest              uint64
	completionBusy                 bool
	fsetRows                       []fsetOption
	clipboard                      func(context.Context, string) error
	chatSelection                  *chatSelection
	chatFrame                      chatFrame
	chatTitle                      string
	screen                         tcell.Screen
	keychain                       credentials.Store
	vault                          *credentials.Vault // set when saved passwords live in the encrypted file
	job                            *shareJob
	visual                         visualSettings
	palette                        appearance.Palette
	profileBase                    []core.Profile
	dismissed                      map[string]bool
	persist                        bool
	afterDismiss                   func() // runs once, the next time a dialog closes
	saveTimer                      *time.Timer
	shown                          selection
	rendered                       selection
	ui                             *tview.Application
	pages                          *tview.Pages
	tree                           *tview.TreeView
	chat, splitChat, nicks, status *tview.TextView
	connectionBanner               *tview.TextView
	connectionBannerRows           int
	input                          *composer
	fileButton                     *tview.Button
	layout                         *tview.Flex
	networks                       []*network
	mentions                       *network
	scriptsNet                     *network
	help                           helpBuffer
	windowsNet                     *network // hidden home of script windows
	consoleNet                     *network // home of the Irkki window
	consoleTarget                  *network // the remote the merged window types to
	pressed                        uint     // keys pressed, to tell whether anything was done
	targetGeneration               int
	targetHeld                     bool           // hold one Enter after the target went away
	homeUses                       int            // lines entered and targets picked in the Irkki window
	heldByMove                     bool           // the held Enter is only for an unasked move there
	writes                         sync.WaitGroup // password and settings writes still running
	serverSaving                   bool           // one change to the saved servers at a time
	settingsChanged                func(string)   // tells an open settings page what a command reported
	scriptsCursor                  string
	scriptCode                     *scripthost.Code // the code on screen in the Scripts buffer, when one is being read
	scriptCodeTop, scriptCodeLeft  int
	selected                       selection
	bufferLayouts                  []core.BufferLayout
	splitSelection                 selection
	splitActive                    bool
	splitHorizontal                bool
	splitRatio                     int
	profiles                       []core.Profile
	ctx                            context.Context
	cancel                         context.CancelFunc
	showBuffers, showNicks         bool
	widths                         [2]int
	glyphCells                     map[[2]int]bool    // screen cells holding a collapse glyph, from the last draw
	resizing                       int                // panel being dragged: 0 buffers, 1 users, -1 none
	chrome                         classicChrome      // separators and title bars used by the classic layout
	root, composerRow              *tview.Flex        // the screen: panes, then the bars and input below them
	now                            func() time.Time   // replaces the clock in the infobar when set
	upgrading                      bool               // /upgrade is looking, or on its way out
	quitting                       bool               // the goodbyes for a restart are going out
	restart                        *upgrade.Request   // what Run returns once closed down
	resumption                     *handoff           // what the last program left, until it is put back
	carried                        map[string]carried // by remote name, until it connects
	rowNickWidth, rowWidth         int                // classic row metrics for the view being rendered
	wrapWidths                     [2]int             // chat and split view widths the text was last wrapped to
}

func Run() error {
	a := newApp()
	defer a.cancel()
	defer a.stopWeb()
	defer a.stopRelay()
	profiles, err := core.LoadProfiles()
	if err != nil && !core.MissingProfiles(err) {
		return err
	}
	a.profiles = profiles
	a.profileBase = core.CloneProfiles(profiles)
	a.persist = true
	if Resume != nil {
		a.takeOver(Resume)
		Resume = nil
	}
	a.chooseCredentialStore()
	// Before the screen starts: the terminal answers on its input.
	if colors, ok := termquery.Query(time.Second); ok {
		if p, ok := appearance.TerminalPalette(colors.Foreground, colors.Background, colors.ANSI); ok {
			appearance.SetTerminal(p)
		}
	}
	a.loadVisual()
	go a.typingTicker()
	a.statusKeys = fmt.Sprintf("Ctrl+N connect · Ctrl+P switch · %s+1-9 jump · Tab complete · F2 settings · /help · Ctrl+Q quit", keybind.AltLabel(runtime.GOOS))
	a.statusBase, a.statusWithKeys = "Irkki terminal", true
	a.status.SetText(a.statusLine())
	a.loadKeybindings()
	a.usedNicks.load()
	a.startScripts()
	if a.scripts != nil {
		defer a.scripts.Close()
	}
	if err := a.ui.Run(); err != nil || a.restart == nil {
		return err
	}
	tunnel.Drain(2 * time.Second)
	return a.restart
}
func newApp() *app {
	ctx, cancel := context.WithCancel(context.Background())
	a := &app{studio: scriptStudio{keys: map[string]string{"events": "F8"}}, keys: keybind.Defaults(true), ui: tview.NewApplication(), keychain: credentials.OS{}, dismissed: map[string]bool{}, ctx: ctx, cancel: cancel, showBuffers: true, showNicks: true,
		visual: defaultVisual(), widths: [2]int{19, 16}, splitRatio: 50, resizing: -1,
	}
	a.mentions = &network{profile: core.Profile{ID: globalMentionsID, Name: "Mentions"}, state: core.NewState("")}
	a.scriptsNet = &network{profile: core.Profile{ID: globalScriptsID, Name: scriptsName}, state: core.NewState("")}
	a.help.net = &network{profile: core.Profile{ID: globalHelpID, Name: helpName}, state: core.NewState("")}
	a.windowsNet = &network{profile: core.Profile{ID: globalWindowsID, Name: "Windows"}, state: core.NewState(""), views: map[string]*bufferView{}}
	a.consoleNet = &network{profile: core.Profile{ID: globalConsoleID, Name: consoleName}, state: core.NewState(""), views: map[string]*bufferView{}}
	if os.Getenv("IRKKI_DEBUG") == "1" {
		core.DebugEnable()
	}
	a.tree = tview.NewTreeView()
	a.tree.SetBorder(true).SetTitle(" Networks ")
	a.chat = tview.NewTextView().SetScrollable(true).SetWrap(true).SetDynamicColors(true)
	a.chat.SetBorder(true).SetTitle(" Irkki ")
	a.splitChat = tview.NewTextView().SetScrollable(true).SetWrap(true).SetDynamicColors(true)
	a.splitChat.SetBorder(true).SetTitle(" Split ")
	a.nicks = tview.NewTextView().SetScrollable(true).SetDynamicColors(true)
	a.nicks.SetBorder(true).SetTitle(" Users ")
	a.status = tview.NewTextView()
	a.connectionBanner = tview.NewTextView().SetWrap(false)
	a.input = newComposer(a.pasteText)
	a.input.SetLabel("> ")
	a.input.SetBorder(true)
	a.fileButton = tview.NewButton("File").SetSelectedFunc(func() { a.uploadDialog("") })
	a.input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			text := a.input.GetText()
			a.noteLeaving(text)
			if a.holdOfflineDraft(text) {
				return
			}
			if _, _, ok := localAccess(text); !ok {
				a.recordInput(text)
			}
			a.typingSender.Sent()
			a.input.SetText("")
			a.send(text)
		}
	})
	a.tree.SetSelectedFunc(func(node *tview.TreeNode) {
		// Only the glyph (or Left/Right) collapses a row; selecting the row opens
		// its status window.
		a.activateTreeNode(node)
	})
	a.tree.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		node := a.tree.GetCurrentNode()
		if node == nil || len(node.GetChildren()) == 0 {
			return e
		}
		switch e.Key() {
		case tcell.KeyLeft:
			node.SetExpanded(false)
			a.render()
			return nil
		case tcell.KeyRight:
			node.SetExpanded(true)
			a.render()
			return nil
		}
		return e
	})
	a.layout = tview.NewFlex()
	a.layout.SetDrawFunc(a.fitClassic)
	a.relayout()
	a.composerRow = tview.NewFlex().AddItem(a.input, 0, 1, true).AddItem(a.fileButton, 8, 0, false)
	a.root = tview.NewFlex().SetDirection(tview.FlexRow)
	a.buildRoot()
	a.pages = tview.NewPages().AddPage("main", a.root, true, true)
	a.ui.SetRoot(screenRoot{a.pages}, true).EnableMouse(true).EnablePaste(true)
	a.tree.SetDrawFunc(a.treeInner)
	a.ui.SetAfterDrawFunc(func(screen tcell.Screen) {
		a.rewrapIfResized()
		a.drawBufferNumbers(screen)
		a.drawChatSelection(screen)
		a.drawScrollIndicator(screen)
	})
	a.ui.SetMouseCapture(a.chatMouse)
	a.ui.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		a.pressed++
		if a.pages.HasPage("dialog") {
			return e
		}
		if a.classic() && a.scripts != nil {
			if a.studioKey(e) {
				return nil
			}
			if a.studio.open && (a.ui.GetFocus() == a.studio.editor || a.ui.GetFocus() == a.studio.preview) {
				return e
			}
		}
		if a.classic() && a.classicKey(e) {
			return nil
		}
		if a.scriptsKey(e) || a.helpKey(e) {
			return nil
		}
		if e.Key() == tcell.KeyEscape {
			a.escAt = time.Now()
		} else {
			e = a.escMeta(e)
		}
		if a.chatSelection != nil && a.ui.GetFocus() == a.chat {
			switch e.Key() {
			case tcell.KeyUp, tcell.KeyDown, tcell.KeyLeft, tcell.KeyRight, tcell.KeyHome, tcell.KeyEnd:
				a.clearChatSelection()
				a.render()
			}
		}
		switch e.Key() {
		case tcell.KeyCtrlC:
			if a.chatSelection != nil {
				a.copyChat()
				return nil
			}
			if a.ui.GetFocus() == a.chat {
				a.message("Drag to select chat text, then Ctrl+C to copy; Ctrl+Q quits")
				return nil
			}
			return nil
		case tcell.KeyEscape:
			if a.chatSelection != nil {
				a.clearChatSelection()
				a.render()
				return nil
			}

		}
		action := a.keys.Match(terminalStroke(e))
		switch action {
		case "quit":
			a.shutdown()
			return nil
		case "connections":
			a.connectionDialog()
			return nil
		case "buffers":
			a.toggleBuffers()
			a.relayout()
			return nil
		case "nicks":
			if !a.channelSelected() {
				return nil
			}
			a.toggleNicks()
			return nil
		case "focus_split":
			if a.splitSelection.n != nil {
				a.focusSplit()
				return nil
			}
			return e
		case "switch_target":
			if isConsole(a.selected) && a.merged() {
				a.switchTarget()
				return nil
			}
			return e
		case "switcher":
			a.switcher()
			return nil
		case "close":
			a.closeBuffer()
			return nil
		case "unread":
			a.nextUnread(false)
			return nil
		case "mentions":
			a.nextUnread(true)
			return nil
		case "previous":
			a.jumpRelative(-1)
			return nil
		case "next":
			a.jumpRelative(1)
			return nil
		case "last":
			a.jumpLast()
			return nil
		case "nick_actions":
			a.nickActions()
			return nil
		case "settings":
			a.settingsHub()
			return nil
		}
		if n, ok := altNumber(e); ok && action == "" {
			a.jumpNumber(n)
			return nil
		}
		switch e.Key() {
		case tcell.KeyPgUp, tcell.KeyPgDn:
			a.clearChatSelection()
			if a.selected.n != nil {
				a.view(a.selected).Hold = true
				a.chat.InputHandler()(e, func(tview.Primitive) {})
				row, col := a.chat.GetScrollOffset()
				if e.Key() == tcell.KeyPgUp && row <= 0 {
					a.remoteScrollTop()
				}
				if a.followAtEnd(row) {
					return nil
				}
				a.view(a.selected).Row = row
				a.view(a.selected).Column = col
				a.updateScrollIndicator()
			}
			return nil
		case tcell.KeyEnd:
			if e.Modifiers()&tcell.ModCtrl == 0 {
				return e
			}
			if a.selected.n != nil {
				a.view(a.selected).Hold = false
				a.render()
			}
			return nil
		case tcell.KeyBacktab:
			if a.ui.GetFocus() == a.input && a.input.GetText() != "" {
				a.completeDirection(true)
				return nil
			}
			if a.buffersVisible() {
				a.ui.SetFocus(a.tree)
			} else {
				a.ui.SetFocus(a.chat)
			}
			return nil
		case tcell.KeyTab:
			if a.ui.GetFocus() == a.input && a.input.GetText() != "" {
				a.complete()
				return nil
			}
			focus := a.ui.GetFocus()
			switch focus {
			case a.input:
				if a.buffersVisible() {
					a.ui.SetFocus(a.tree)
				} else {
					a.ui.SetFocus(a.chat)
				}
			case a.tree:
				a.ui.SetFocus(a.chat)
			case a.chat:
				if a.nicksVisible() && a.channelSelected() {
					a.ui.SetFocus(a.nicks)
				} else {
					a.ui.SetFocus(a.fileButton)
				}
			case a.nicks:
				a.ui.SetFocus(a.fileButton)
			default:
				a.ui.SetFocus(a.input)
			}
			return nil
		}
		return e
	})
	// Bracketed paste is delivered separately from Enter. Multiline pastes are
	// held for review and only a single-line version can be sent deliberately.
	a.input.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		if e.Key() == tcell.KeyUp || e.Key() == tcell.KeyDown {
			a.recall(e.Key() == tcell.KeyUp)
			return nil
		}
		return e
	})
	a.input.SetAcceptanceFunc(func(text string, _ rune) bool {
		if strings.ContainsAny(text, "\r\n") {
			a.message("Multiline paste blocked; send one reviewed line at a time")
			return false
		}
		return true
	})

	a.input.SetChangedFunc(a.typingChanged)
	a.applyVisual()
	return a
}
func (a *app) relayout() {
	a.layout.Clear()
	a.applyBorders()
	a.buildRoot()
	if a.classic() {
		a.classicLayout()
		return
	}
	if a.showBuffers {
		a.layout.AddItem(a.tree, a.widths[0], 0, false)
	}
	if a.splitSelection.n != nil {
		chats := tview.NewFlex()
		if a.splitHorizontal {
			chats.SetDirection(tview.FlexRow)
		}
		first, second := a.splitRatio, 100-a.splitRatio
		if a.visual.SplitActivePane {
			active, inactive := a.splitRatio, 100-a.splitRatio
			if a.splitActive {
				first, second = active, inactive
			} else {
				first, second = inactive, active
			}
		}
		if a.splitActive {
			chats.AddItem(a.chat, 0, first, false).AddItem(a.splitChat, 0, second, false)
		} else {
			chats.AddItem(a.splitChat, 0, first, false).AddItem(a.chat, 0, second, false)
		}
		a.layout.AddItem(chats, 0, 1, false)
	} else {
		a.layout.AddItem(a.chat, 0, 1, false)
	}
	if a.sidePaneShown() {
		a.layout.AddItem(a.nicks, a.widths[1], 0, false)
	}
}
func (a *app) shutdown() {
	a.stopRelay()
	a.stopWeb()
	if a.redrawTimer != nil {
		a.redrawTimer.Stop()
	}
	if a.job != nil {
		a.job.cancel()
	}
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveSettingsNow()
	a.cancel()
	for _, n := range a.networks {
		if n.cancel != nil {
			n.cancel()
		}
		if n.irc != nil {
			n.irc.Close()
		}
		if n.relay != nil {
			a.restoreFSet(n)
			n.relay.Close()
		}
	}
	a.ui.Stop()
}
func (a *app) post(fn func()) {
	if a.ctx.Err() != nil {
		return
	}
	a.ui.QueueUpdateDraw(func() {
		if a.ctx.Err() == nil {
			fn()
		}
	})
}

func (a *app) postEvent(fn func()) {
	if a.ctx.Err() != nil {
		return
	}
	a.ui.QueueUpdate(func() {
		if a.ctx.Err() == nil {
			a.posting = true
			fn()
			a.posting = false
			a.scheduleDraw()
		}
	})
}

// message shows text in the status bar. It also becomes what the bar returns to
// once a typing indicator that borrowed the bar goes away.
func (a *app) message(text string) {
	a.statusBase = clean(text)
	a.statusWithKeys = false
	a.statusAt = time.Now()
	a.typingShown = false
	a.status.SetText(a.statusLine())
}

// networkMessage is message for a network's state. It keeps the shortcut hints
// after the text, so the bar reads "Libera | Ctrl+N connect · ...".
func (a *app) networkMessage(text string) {
	a.message(text)
	a.statusWithKeys = true
	a.status.SetText(a.statusLine())
}

// statusLine is the full text of the bar when no typing indicator is using it.
func (a *app) statusLine() string {
	if a.statusWithKeys && a.statusKeys != "" {
		return a.statusBase + " | " + a.statusKeys
	}
	return a.statusBase
}
func clean(s string) string { return scripthost.Clean(s) }
func (a *app) render() {
	if a.posting {
		return
	}
	if a.web != nil || a.nativeView != nil {
		defer a.publishWebView()
	}
	if s := a.splitSelection; a.classic() && s.n != nil && !isVirtual(s) && (!a.selectionExists(s) || s.n.closed.Has(s.n.state.Roster, s.name)) {
		a.splitSelection = selection{}
		a.splitActive = false
		a.relayout()
	}
	a.noteRemotes()
	if a.syncMerged() {
		return
	}
	a.refreshConnectionBanner()
	a.refreshScriptContextOnRender()
	a.syncMonitors()
	visible := false
	for i := 0; i < a.layout.GetItemCount(); i++ {
		if a.layout.GetItem(i) == a.nicks {
			visible = true
			break
		}
	}
	if visible != a.sidePaneShown() {
		a.clearChatSelection()
		a.relayout()
		if !a.channelSelected() && a.ui.GetFocus() == a.nicks {
			a.ui.SetFocus(a.input)
		}
	}
	a.updatePrompt()
	if a.chatSelection != nil && a.chatSelection.buffer != a.selected {
		a.clearChatSelection()
	}
	root := a.styleNode(tview.NewTreeNode("Irkki"))
	old := a.tree.GetRoot()
	expanded := map[any]bool{}
	if old != nil {
		old.Walk(func(node, parent *tview.TreeNode) bool {
			switch ref := node.GetReference().(type) {
			case *network:
				expanded[ref] = node.IsExpanded()
			case bufferGroup:
				expanded[ref] = node.IsExpanded()
			}
			return true
		})
	}
	if a.consoleShown() {
		if isConsole(a.selected) && a.chatSelection == nil && !a.view(a.selected).Hold {
			a.markConsoleRead()
		}
		count := a.consoleUnread()
		label := consoleName
		if !a.classic() {
			label += badge(count, 0)
		}
		root.AddChild(a.styleNode(tview.NewTreeNode(label).SetReference(a.consoleSelection())))
	}
	if a.mentionsWindowFor() {
		if isMentions(a.selected) && a.chatSelection == nil {
			// The window lists every highlight, so the reader sees them all.
			a.markMentionsRead()
		}
		count := a.unreadMentions()
		label := mentionsName
		if !a.classic() {
			label += badge(count, count)
		}
		node := a.flagNode(a.styleNode(tview.NewTreeNode(label).SetReference(a.mentionsSelection())), count)
		root.AddChild(node)
	}
	if a.scripts != nil && !a.visual.HideScripts {
		root.AddChild(a.styleNode(tview.NewTreeNode(scriptsName).SetReference(a.scriptsSelection())))
	}
	for _, w := range a.windowSelections() {
		root.AddChild(a.styleNode(tview.NewTreeNode(tview.Escape(clean(w.name))).SetReference(w)))
	}
	for _, n := range a.networks {
		if a.hidesUmbrella(n) {
			continue
		}
		unread, highlights := a.networkUnread(n)
		open, ok := expanded[n]
		if !ok {
			open = true
		}
		title := n.displayName()
		if n.status != "connected" {
			title += " · " + n.status
		}
		text := tview.Escape(clean(title))
		label := rowLabel(open, text) + badge(unread, highlights)
		if a.classic() {
			// The row opens the network's status window, and its buffers each show
			// their own counts just below, so a total here would count them twice.
			label, unread, highlights = text, 0, 0
		}
		node := a.flagNode(a.styleNode(tview.NewTreeNode(label).SetReference(n)), highlights)
		if a.classic() {
			node.SetTextStyle(a.networkStyle(false)).SetSelectedTextStyle(a.networkStyle(true))
		}
		a.orderBuffers(n)
		node.SetExpanded(open)
		a.networkBuffers(n, node, expanded)
		if a.flat(n) && promotable(n, node) {
			for _, child := range node.GetChildren() {
				if _, group := child.GetReference().(bufferGroup); !group {
					child.SetText(strings.TrimLeft(child.GetText(), " "))
				}
				root.AddChild(child)
			}
			continue
		}
		// With nothing to list, a remote that was let go has no row either.
		if a.flat(n) && len(node.GetChildren()) == 0 && n.letGo() {
			continue
		}
		root.AddChild(node)
	}
	if a.help.open {
		// Last, so opening it leaves the other buffer numbers alone.
		root.AddChild(a.styleNode(tview.NewTreeNode(helpName).SetReference(a.helpSelection())))
	}
	if a.classic() {
		flattenTree(root)
	}
	a.tree.SetRoot(root).SetTopLevel(1)
	var current *tview.TreeNode
	if previous := a.tree.GetCurrentNode(); previous != nil {
		ref := previous.GetReference()
		root.Walk(func(node, parent *tview.TreeNode) bool {
			if node.GetReference() == ref {
				current = node
			}
			return true
		})
	}
	if a.classic() && !a.tree.HasFocus() {
		for _, row := range root.GetChildren() {
			if sel, ok := nodeSelection(row); ok && sel == a.selected {
				current = row
				break
			}
		}
	}
	if current == nil && len(root.GetChildren()) > 0 {
		current = root.GetChildren()[0]
	}
	a.tree.SetCurrentNode(current)
	a.refreshPanel()
	if isMentions(a.selected) {
		a.renderMentions()
		return
	}
	if isScripts(a.selected) {
		a.renderScripts()
		return
	}
	if isWindow(a.selected) {
		a.renderWindow()
		return
	}
	if isHelp(a.selected) {
		a.renderHelp()
		return
	}
	if isConsole(a.selected) {
		a.renderConsole()
		a.renderSplit()
		return
	}
	if a.selected.n == nil {
		return
	}
	n := a.selected.n
	b := n.state.Buffer(a.selected.name)
	if n.profile.Backend == "weechat" && n.profile.WeeChat.StructuredFSet && isFSetBuffer(a.selected.name) {
		a.ensureFSet(n, a.selected.name)
		a.renderFSet(n, b)
		return
	}
	v := a.view(a.selected)
	if a.rendered == a.selected {
		v.Row, v.Column = a.chat.GetScrollOffset()
	}
	if v.Divider == "" && b.Unread > 0 {
		for _, e := range b.Entries {
			if e.Unread && !(a.eventsHidden(a.selected) && e.Kind.Hideable()) {
				v.Divider = entryKey(e)
				break
			}
		}
	}
	transcript := a.transcriptText(n.weeChatTranscript(b), v)
	if a.chrome.cursor != "" && a.chatCache.position(a.chrome.cursor) < 0 {
		a.chrome.cursor = ""
	}
	title := a.place(selection{n, b.Name})
	if !a.channelSelected() && b.Name != "Server" {
		if info, ok := n.state.Roster.Info(b.Name); ok && info.OnlineKnown {
			state := "Offline"
			if info.Online {
				state = "Online"
			}
			title += " · " + state
		}
	}
	if b.Topic != "" && (a.channelSelected() || n.isRelayStatus(b.Name)) {
		if a.classic() && a.splitSelection.n == nil && !n.grouped() {
			title = n.bufferLabel(b.Name) + "  " + appearance.Plain(b.Topic)
		} else {
			title += ": " + appearance.Plain(b.Topic)
		}
	}
	if core.IsInjectedBackend(n.profile.Backend) && a.channelSelected() {
		if details := injected.ChannelDetails(n.metadata[b.Name].Local); details != "" {
			title += " · " + details
		}
	}
	a.chatTitle = " " + tview.Escape(clean(title)) + " "
	a.updateScrollIndicator()
	if a.chatSelection == nil {
		if a.chat.GetText(false) != transcript {
			a.chat.SetText(transcript)
		}
		if v.Hold {
			a.chat.ScrollTo(v.Row, v.Column)
		} else {
			a.chat.ScrollToEnd()
			if _, waiting := n.loadingUnread[n.remote[b.Name]]; !waiting && !n.windows.Queue(n.remote[b.Name], relay.SelectedWindow) {
				a.markRead(n, b)
			}
		}
	}
	a.rendered = a.selected
	a.renderSplit()
	members := n.state.Roster.Members(b.Name)
	a.chrome.memberCount = len(members)
	a.chrome.names = a.chrome.names[:0]
	var text strings.Builder
	counts := map[int]int{}
	for i, p := range []string{"~", "&", "@", "%", "+", ""} {
		for _, m := range members {
			if core.HighestPrefix(m.Prefix) == p {
				counts[i]++
			}
		}
	}
	for i, p := range []string{"~", "&", "@", "%", "+", ""} {
		heading := false
		for _, m := range members {
			if core.HighestPrefix(m.Prefix) != p {
				continue
			}
			if !heading && !a.classic() {
				rank := a.rankColor([]int{1, 4, 2, 6, 3, -1}[i])
				text.WriteString("[" + rank.String() + "]" + tview.Escape([]string{"OWNERS", "ADMINS", "OPERATORS", "HALF-OPS", "VOICED", "USERS"}[i]+" ("+strconv.Itoa(counts[i])+")") + "[-]\n")
				heading = true
				if n.profile.Backend == "irkki" {
					a.chrome.names = append(a.chrome.names, "")
				}
			}
			rank := a.rankColor([]int{1, 4, 2, 6, 3, -1}[i])
			nickColor := tc(a.palette.Foreground)
			if a.visual.ColorNicks {
				nickColor = a.nickColor(m.Nick)
				if m.NickColor != "" {
					nickColor = tc(appearance.Color(m.NickColor, a.palette.Foreground, a.palette))
				}
			}
			// The classic list is flat, with the rank symbol attached to the nick.
			gap := " "
			if a.classic() {
				gap = ""
			}
			if a.classic() || n.profile.Backend == "irkki" {
				a.chrome.names = append(a.chrome.names, m.Nick)
			}
			symbol := p
			if core.IsWeeChatBackend(n.profile.Backend) {
				symbol = m.Prefix
				if m.PrefixColor != "" {
					rank = tc(appearance.Color(m.PrefixColor, a.palette.Foreground, a.palette))
				}
			}
			text.WriteString("[" + rank.String() + "]" + tview.Escape(cmp.Or(symbol, " ")) + gap + "[" + nickColor.String() + "]" + tview.Escape(clean(m.Nick)) + "[-]\n")
		}
	}
	a.nicks.SetTitle(" Users ")
	a.nicks.SetWrap(!a.classic() && n.profile.Backend != "irkki")
	a.nicks.SetText(text.String())
}
func (a *app) modal(title string, form *tview.Form) {
	a.clearChatSelection()
	form.SetBackgroundColor(a.backgroundColor())
	form.SetFieldBackgroundColor(tc(a.palette.Selection)).SetFieldTextColor(tc(a.palette.Foreground)).SetLabelColor(tc(a.palette.Accent)).SetButtonBackgroundColor(tc(a.palette.Selection)).SetButtonTextColor(tc(a.palette.Foreground))
	form.SetBorder(true).SetTitle(" " + title + " ").SetBorderColor(tc(a.palette.Accent)).SetTitleColor(tc(a.palette.Foreground))
	box := tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(form, 64, 0, true).AddItem(nil, 0, 1, false)
	height := 6
	for i := 0; i < form.GetFormItemCount(); i++ {
		height += max(1, form.GetFormItem(i).GetFieldHeight()) + 1
	}
	height = min(30, height)
	center := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 1, false).AddItem(box, height, 0, true).AddItem(nil, 0, 1, false)
	center.SetDrawFunc(func(screen tcell.Screen, x, y, width, availableHeight int) (int, int, int, int) {
		center.ResizeItem(box, min(height, max(1, availableHeight)), 0)
		box.ResizeItem(form, min(64, max(1, width)), 0)
		return x, y, width, availableHeight
	})
	a.themePrimitive(center)
	a.pages.AddPage("dialog", center, true, true)
	a.ui.SetFocus(form)
}
func (a *app) dismiss() {
	a.pages.RemovePage("dialog")
	a.ui.SetFocus(a.input)
	if f := a.afterDismiss; f != nil {
		a.afterDismiss = nil
		f()
	}
}

// settingsHub opens the settings screen. The older menu is /settings classic.
func (a *app) settingsHub() { _ = a.settingsScreen("") }

// send takes a line the user entered. Plain chat goes through the scripts'
// input handlers first; everything else is dispatched at once.
func (a *app) send(text string) {
	// A line sent now would go down a connection that is closing.
	if a.quitting && text != "" {
		a.input.SetText(text)
		a.message("Restarting · this line was not sent")
		return
	}
	if isConsole(a.selected) {
		a.homeUses++
	}
	if a.mergedInput(text) || a.hostInput(text) {
		return
	}
	if cmd, args, ok := a.localCommand(text); ok {
		if cmd == "/upgrade" {
			a.consoleWrite(false, []string{commandEcho(cmd, args)})
			a.upgradeCommand(args)
			return
		}
		if cmd == "/server" {
			// Server names and addresses aren't for this computer's guests.
			a.consoleWrite(false, []string{commandEcho(cmd, args)})
			a.serverCommand(args)
			return
		}
		a.consoleAdd(commandEcho(cmd, args))
		switch cmd {
		case "/web":
			a.webCommand(args)
		case "/relay":
			a.relayCommand(args)
		case "/remote":
			a.remoteCommand(args)
		}
		return
	}
	if a.scriptInput(text) {
		return
	}
	a.dispatch(text)
}

// dispatch runs a line as typed: command, literal or chat message.
func (a *app) dispatch(text string) {
	if cmd, _, ok := a.localCommand(text); ok {
		a.message("Enter " + cmd + " commands directly in the terminal")
		return
	}
	if isConsole(a.selected) && strings.TrimSpace(text) != "" && consoleRefuses(text) {
		a.message(consoleChat)
		a.input.SetText(text)
		return
	}
	if path, ok := pastedImagePath(text); ok {
		a.uploadDialog(path)
		return
	}
	if strings.ContainsAny(text, "\r\n") {
		a.message("Multiline paste blocked; review and send one line at a time")
		a.input.SetText(text)
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	localOnly := false
	if n := a.selected.n; n != nil && core.IsWeeChatBackend(n.profile.Backend) {
		route, err := command.RouteWeeChat(text, true)
		if err != nil {
			a.message(err.Error())
			return
		}
		if route.Options {
			a.optionTable(n, route.Text)
			return
		}
		if route.Remote {
			if n.relay == nil {
				a.message("Not connected")
				return
			}
			a.sendRelayInput(n, a.selected.name, route.Text, true)
			return
		}
		text, localOnly = route.Text, route.Local
		if inv := command.Parse(text); inv.Name == "/clear" {
			if inv.Rest != "" || isVirtual(a.selected) {
				a.message("Use /clear in a conversation or /wc buffer clear for WeeChat")
				return
			}
			buf := n.state.Buffer(a.selected.name)
			buf.Entries, buf.Lines = nil, nil
			buf.SetCounts(0, 0)
			a.render()
			return
		}
	}
	// A guest's /otr belongs to the host, even with otr.lua loaded here.
	if n := a.selected.n; n != nil && n.profile.Backend == "irkki" && n.relay != nil {
		if name, _, _ := strings.Cut(text, " "); strings.EqualFold(name, "/otr") {
			a.sendRelayInput(n, a.selected.name, text, false)
			return
		}
	}
	if !localOnly && a.scriptRunCommand(text) {
		return
	}
	if inv := command.Parse(text); inv.Name != "" {
		if spec, ok := command.Lookup(inv.Name); ok && spec.Where&command.TUI != 0 {
			if err := spec.Check(inv); err != nil {
				a.message(err.Error())
				return
			}
			text = inv.Normalized()
		}
	}
	if text == "/quit" {
		a.shutdown()
		return
	}

	if a.vaultCommand(text) {
		return
	}
	if a.versionCommand(text) {
		return
	}
	if a.topicCommand(text) {
		return
	}
	if a.typingCommand(text) || a.capCommand(text) || a.notifyCommand(text) || a.ignoreCommand(text) || a.bufferFlagCommand(text) {
		return
	}
	// With a name, /disconnect means that saved server. WeeChat has its own,
	// which a plain line in its buffers still reaches.
	if f := strings.Fields(text); len(f) > 1 && strings.EqualFold(f[0], "/disconnect") &&
		(localOnly || a.selected.n == nil || !core.IsWeeChatBackend(a.selected.n.profile.Backend)) {
		a.quickDisconnect(strings.Join(f[1:], " "))
		return
	}
	if a.classicCommand(text) || a.settingsCommand(text) || a.searchCommand(text, localOnly) || a.mentionsCommand(text) || a.debugCommand(text) || a.scriptCommand(text) {
		return
	}
	if isScripts(a.selected) && !strings.HasPrefix(text, "/") {
		a.message("Scripts has no chat · use the keys listed below the list, or type a /command")
		return
	}
	if isWindow(a.selected) {
		if name, _, _ := strings.Cut(text, " "); !strings.HasPrefix(text, "/") || map[string]bool{"/me": true, "/part": true, "/topic": true, "/move": true, "/history": true, "/paste": true, "/upload": true, "/share": true}[name] {
			a.windowChat()
			return
		}
	}
	if isMentions(a.selected) {
		if name, _, _ := strings.Cut(text, " "); !strings.HasPrefix(text, "/") || map[string]bool{"/me": true, "/part": true, "/close": true, "/topic": true, "/move": true, "/history": true, "/paste": true, "/upload": true, "/share": true}[name] {
			a.message("Mentions is read-only · pick a channel or query to talk")
			return
		}
	}
	if text == "/masks" {
		a.openMasks()
		return
	}
	if a.presenceCommand(text) {
		return
	}
	if a.toolCommand(text) {
		return
	}
	if a.splitCommand(text) {
		return
	}
	if a.sharingCommand(text) {
		return
	}
	if a.workflowCommand(text) {
		return
	}
	fields := strings.Fields(text)
	// WeeChat has its own /help; "/help irkki ..." is how to reach ours there.
	forwardHelp := false
	if !localOnly && len(fields) > 0 && strings.EqualFold(fields[0], "/help") && a.selected.n != nil {
		var local string
		forwardHelp, local = core.WeeChatHelp(a.selected.n.profile.Backend, text)
		if !forwardHelp {
			fields = strings.Fields(local)
		}
	}
	if len(fields) > 0 && fields[0] == "/help" && !forwardHelp {
		if len(fields) > 1 {
			a.openHelp(fields[1])
		} else {
			a.openHelp("")
		}
		return
	}
	if len(fields) == 3 && fields[0] == "/width" {
		a.setWidth(fields[1], fields[2])
		return
	}
	n := a.selected.n
	if n == nil {
		a.message("Ctrl+N to connect")
		return
	}
	target := a.selected.name
	if strings.HasPrefix(text, "//") {
		if n.irc != nil && target != "Server" {
			a.sendIRCChat(n, target, text[1:], false, false)
			return
		}
		send, err := a.literalSender(a.selected)
		if err != nil {
			a.message(err.Error())
		} else {
			go func() {
				if err := send(text[1:]); err != nil {
					a.post(func() { a.message(err.Error()) })
				}
			}()
		}
		return
	}
	if text == "/networks" {
		if core.IsWeeChatBackend(n.profile.Backend) {
			a.weeChatNetworks(n)
			return
		}
		root := n
		if n.profile.ParentID != "" {
			for _, candidate := range a.networks {
				if candidate.profile.ID == n.profile.ParentID {
					root = candidate
					break
				}
			}
		}
		if core.IsInjectedBackend(root.profile.Backend) && root.relay != nil {
			a.injectedNetworksDialog(root)
			return
		}
		if root.profile.Bouncer == "soju" && root.irc != nil {
			a.sojuNetworksDialog(root)
			return
		}
		if root.profile.Bouncer == "znc" && root.profile.NetworkID == "" {
			a.zncNetworksDialog(root)
			return
		}
		if root.profile.Bouncer != "soju" || root.irc == nil {
			a.message("Select a connected soju or ZNC control connection or Injected account")
			return
		}
		client := root.irc
		generation := root.generation
		go func() {
			err := client.BouncerNetworks()
			a.post(func() {
				if generation != root.generation {
					return
				}
				if err != nil {
					a.message(err.Error())
				} else {
					a.message("Requested soju networks")
				}
			})
		}()
		return
	}

	if text == "/disconnect" {
		a.disconnectNetwork(n)
		return
	}
	if localOnly {
		a.message("This Irkki command is unavailable here")
		return
	}
	if n.relay != nil {
		a.sendRelayInput(n, target, text, false)
		return
	}
	if n.irc == nil {
		a.message("Not connected")
		return
	}
	if fields[0] == "/join" && (len(fields) == 2 || len(fields) == 3) {
		for _, ch := range strings.Split(fields[1], ",") {
			a.reopenClosedBuffer(n, ch)
		}
	}
	client := n.irc
	generation := n.generation
	chat := !strings.HasPrefix(text, "/")
	if chat && target != "Server" {
		a.sendIRCChat(n, target, text, false, false)
		return
	}
	go func() {
		var err error
		switch fields[0] {
		case "/join":
			if len(fields) < 2 || len(fields) > 3 {
				err = errors.New("use /join #channel [key]")
			} else if len(fields) == 3 {
				err = client.JoinKey(fields[1], fields[2])
				if err == nil {
					a.post(func() { a.rememberJoinKeys(n, fields[1], fields[2]) })
				}
			} else {
				err = client.Join(fields[1])
			}
		case "/nick":
			if len(fields) != 2 {
				err = errors.New("/nick nickname")
			} else {
				err = client.Nick(fields[1])
			}
		case "/topic":
			body := strings.TrimSpace(strings.TrimPrefix(text, "/topic"))
			if body == "" {
				err = client.Topic(target)
			} else {
				if body == "-" {
					body = ""
				}
				err = client.SetTopic(target, body)
			}
		case "/part":
			channel, reason := target, strings.Join(fields[1:], " ")
			if len(fields) > 1 && strings.ContainsAny(fields[1][:1], "#&!+") {
				channel, reason = fields[1], strings.Join(fields[2:], " ")
			}
			err = client.Part(channel, reason)
		default:
			name, rest := strings.ToLower(fields[0]), strings.TrimSpace(text[len(fields[0]):])
			if name == "/away" {
				err = client.Away(rest)
			} else if irc.IsServerCommand(name) {
				err = client.ServerCommand(target, name, rest)
			} else if strings.HasPrefix(text, "/") {
				if spec, known := command.Lookup(fields[0]); known {
					err = fmt.Errorf("%s is not available on Direct IRC in the terminal; use /help", spec.Name)
				} else {
					err = fmt.Errorf("unknown command %s; use /help, or load the script that provides it with /script load name", fields[0])
				}
			} else if target == "Server" {
				err = errors.New("select a channel or query")
			} else {
				_, err = client.SendChat(target, text, false)
			}
		}
		a.post(func() {
			if generation != n.generation {
				return
			}
			if err != nil {
				if chat && target != "Server" {
					a.failPending(n, target, text, false)
				}
				a.message(err.Error())
			} else {
				if !strings.HasPrefix(text, "/") {
					a.sentTo(selection{n, target}, generation)
				} else {
					a.render()
				}
			}
		})
	}()
}

// Backend metadata is authoritative for opaque relay/Injected buffer names.
func (a *app) channelSelected() bool {
	return a.selected.isChannel()
}

func (s selection) isChannel() bool {
	if s.n == nil {
		return false
	}
	switch s.n.metadata[s.name].Local["type"] {
	case "channel":
		return true
	case "private", "server":
		return false
	}
	return s.name != "" && strings.ContainsAny(s.name[:1], "#&!+")
}

func (a *app) disconnectNetwork(n *network) {
	n.diagnostics.End(n.irc, nil)
	a.saveSettingsNow()
	a.removeChildren(n)
	n.recovery = core.Recovery{}
	n.status = "disconnected"
	a.emit("disconnect", map[string]any{"network": n.profile.Name})
	n.secret = ""
	if n.cancel != nil {
		n.cancel()
	}
	if n.irc != nil {
		n.irc.Close()
		n.irc = nil
	}
	if n.relay != nil {
		a.restoreFSet(n)
		n.relay.Close()
		n.relay = nil
	}
	n.generation++
	a.suspendConnectionBuffers(n)
	a.message("Disconnected")
	a.render()
}

// confirmRelayInput asks before a relay host splits a guest's long message.
func (a *app) confirmRelayInput(n *network, gen int, destination selection, id relay.ID, text string) {
	// The text goes back to the buffer it was typed in, which may no longer be
	// the selected one.
	restore := func() {
		switch {
		case !a.selectionExists(destination):
		case a.selected == destination:
			a.input.SetText(text)
		default:
			a.view(destination).Draft = text
		}
	}
	remote, ok := n.relay.(*relayapi.Client)
	if !ok || n.generation != gen {
		restore()
		a.message("The connection changed; long message not sent")
		return
	}
	if a.pages.HasPage("dialog") {
		restore()
		a.message("Long message not sent · send it again to confirm")
		return
	}
	name, fields := n.bufferLabel(destination.name), strings.Fields(text)
	peer := len(fields) > 2 && (strings.EqualFold(fields[0], "/msg") || strings.EqualFold(fields[0], "/query"))
	if peer {
		name = fields[1]
	}
	form := tview.NewForm().AddTextView("", "Send this long message to "+clean(name)+" in several parts?", 54, 2, false, false)
	form.AddButton("Cancel", func() {
		a.dismiss()
		restore()
	}).AddButton("Send", func() {
		a.dismiss()
		if n.generation != gen || n.relay != remote || !a.selectionExists(destination) {
			restore()
			a.message("The destination changed; message not sent")
			return
		}
		go func() {
			_, err := remote.InputConfirmed(id, text)
			a.post(func() {
				switch {
				case err != nil:
					a.message(err.Error())
				case peer && n.generation == gen && a.selected == destination && !secretChat(name):
					a.showRelayQuery(n, serverOf(n.metadata[n.ids[id]]), name)
				default:
					a.sentTo(destination, gen)
				}
			})
		}()
	})
	a.modal("Long message", form)
}

func (a *app) sendRelayInput(n *network, target, text string, explicit bool) {
	if err := core.BackendCommandError(n.profile.Backend, text); err != nil {
		a.message(err.Error())
		return
	}
	if n.profile.Backend != "irkki" {
		if err := relay.OTRCommandError(n.relay, text); err != nil {
			a.message(err.Error())
			return
		}
	}
	fields := strings.Fields(text)
	id, ok := n.remote[target]
	status := n.isRelayStatus(target)
	if status {
		var err error
		if id, err = n.statusRoute(target, text); err != nil {
			// With no channel to carry it, the host can still be asked.
			if a.joinThroughHost(n, target, fields, err.Error()) {
				return
			}
			a.message(err.Error())
			return
		}
	} else if !ok || id <= 0 {
		a.message("Choose a relay buffer first")
		return
	}
	if n.profile.Backend == "irkki" && len(fields) == 2 && strings.EqualFold(fields[0], "/whois") {
		a.remoteWhois(selection{n, target}, id, fields[1])
		return
	}
	if core.IsInjectedBackend(n.profile.Backend) && len(fields) >= 2 && strings.EqualFold(fields[0], "/query") {
		a.showRelayQuery(n, serverOf(n.metadata[target]), fields[1])
	}
	if n.profile.Backend != "irkki" && len(fields) > 1 && (strings.EqualFold(fields[0], "/join") || core.IsWeeChatBackend(n.profile.Backend) && (strings.EqualFold(fields[0], "/query") || strings.EqualFold(fields[0], "/msg"))) {
		if !explicit && core.IsWeeChatBackend(n.profile.Backend) && len(fields) == 2 && (strings.EqualFold(fields[0], "/join") || strings.EqualFold(fields[0], "/query")) {
			for name, b := range n.metadata {
				if b.Local["server"] == n.metadata[target].Local["server"] && n.state.Roster.Same(b.Local["channel"], fields[1]) && n.closed.Has(n.state.Roster, name) && n.remote[name] > 0 {
					a.reopenClosedBuffer(n, name)
					a.selectBuffer(selection{n, name})
					return
				}
			}
		}
		a.reopenRelayChannels(n, target, fields[1])
	}
	// A status buffer has no network details of its own, so use those of the
	// buffer that carries the command.
	carrier := target
	if status {
		carrier = n.ids[id]
	}
	client, gen := n.relay, n.generation
	destination := selection{n, target}
	chat := !strings.HasPrefix(text, "/") || strings.EqualFold(fields[0], "/me")
	if n.profile.Backend != "irkki" && !explicit && text == "/topic -" {
		text = "/topic -delete"
	}
	go func() {
		var replies []string
		var err error
		if remote, ok := client.(*relayapi.Client); ok {
			replies, err = remote.InputReplies(id, text)
		} else {
			err = client.Input(id, text)
		}
		a.post(func() {
			if errors.Is(err, webbridge.ErrConfirm) {
				a.confirmRelayInput(n, gen, destination, id, text)
				return
			}
			if len(replies) > 0 && gen == n.generation {
				for i, line := range replies {
					replies[i] = clean(line)
					where := "Server"
					if status {
						where = target
					}
					// A remote's Server buffer has no row beside this computer's
					// networks, and a chat's lines are replaced by the next host
					// update. Such a reply goes to the Irkki window.
					if a.flat(n) && (!status || !n.state.Roster.Has(where) && n.metadata[where].Name == "") {
						a.consoleWrite(false, []string{"[" + n.profile.Name + "] [reply] " + replies[i]})
						continue
					}
					appendReply(n.state.Buffer(where), "[reply] "+replies[i])
				}
				a.message(strings.Join(replies, " · "))
				a.render()
			}
			if gen != n.generation {
				return
			}
			if err != nil {
				a.message(err.Error())
			} else if n.profile.Backend == "irkki" && len(fields) >= 2 && strings.EqualFold(fields[0], "/join") && (status || n.remote[target] == id) {
				a.reopenRelayChannels(n, carrier, fields[1])
			} else if n.profile.Backend == "irkki" && len(fields) >= 2 && (strings.EqualFold(fields[0], "/query") || strings.EqualFold(fields[0], "/msg") && !strings.HasSuffix(strings.ToLower(fields[1]), "serv")) && a.selected == destination && (status || n.remote[target] == id) {
				a.showRelayQuery(n, serverOf(n.metadata[carrier]), fields[1])
			} else if chat {
				if n.isServiceChat(target) {
					appendReply(n.state.Buffer(target), "Sent to "+n.bufferLabel(target)+" · the text isn't shown")
				}
				a.sentTo(destination, gen)
			}
		})
	}()
}
