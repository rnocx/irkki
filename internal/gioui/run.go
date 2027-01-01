//go:build cgo && !ci

// Package gioui is the desktop client, drawn with Gio (gioui.org). It shares
// the IRC engine, state and configuration with the terminal client and holds
// only presentation code.
package gioui

import (
	"fmt"
	"image/color"
	"os"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/x/explorer"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/keybind"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/wallpaper"
)

// Options configures Run.
type Options struct {
	// CrashReport is what the previous run left in crash.log, and CrashPath
	// where it is kept. A non-empty report is shown on start.
	CrashReport, CrashPath string

	// Demo fills the window with fake networks instead of connecting. It is
	// meant for screenshots and is enabled with IRKKI_GIO_DEMO=1.
	Demo bool
}

// Run opens the window and blocks until it is closed.
func Run(opts Options) error {
	opts.Demo = opts.Demo || os.Getenv("IRKKI_GIO_DEMO") != ""
	// The application ID is the Wayland app_id and X11 class, which is how the
	// desktop entry (and so the launcher icon) is matched to the window.
	app.ID = "local.irkki.irc"
	a, err := New(opts)
	if err != nil {
		return err
	}
	a.useSystemFonts()
	done := make(chan error, 1)
	go func() {
		err := a.loop()
		core.CloseHistory()
		done <- err
		if err != nil {
			// No window could be opened (for example no active display on
			// macOS); say why instead of exiting silently.
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
	return <-done
}

// traceFromEnv starts the trace for IRKKI_DEBUG=1. It stays on until the
// program ends, as in the terminal.
func (a *App) traceFromEnv() {
	if !a.demo && os.Getenv("IRKKI_DEBUG") == "1" {
		_, _ = core.DebugEnable()
	}
}

// New builds the client. It does not open a window.
func New(opts Options) (*App, error) {
	a, err := newApp()
	if err != nil {
		return nil, err
	}
	a.demo = opts.Demo
	a.traceFromEnv()
	if strings.TrimSpace(opts.CrashReport) != "" {
		a.showCrash(opts.CrashReport, opts.CrashPath)
	}
	if !opts.Demo {
		a.mgr.Persist, a.mgr.LogHistory = true, true
	}
	if opts.Demo {
		a.loadDemo()
		if os.Getenv("IRKKI_GIO_DEMO_CONFIG") != "" {
			// Screenshots of saved settings: read config.toml, write nothing.
			if cfg, err := core.LoadConfig(); err == nil {
				a.applyConfig(cfg)
			}
		}
		return a, nil
	}
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		return nil, fmt.Errorf("cannot read configuration: %w", err)
	}
	a.startScripts()
	a.watchWallpaper()
	a.loadKeybindings()
	a.startConfigWatch()
	a.mgr.Prefs = prefsOf(cfg)
	a.applyConfig(cfg)
	for _, note := range a.startupNotes {
		a.showNotice("Settings", note)
	}
	a.addSavedProfiles(cfg.Profiles)
	// Profiles marked "Connect when Irkki starts" connect now. With none,
	// the Connections window is the start screen.
	a.mgr.Lock()
	if a.startupConnections()+a.startRemotes(cfg) == 0 {
		a.openConnect("")
	}
	a.mgr.Unlock()
	return a, nil
}

// newApp builds the client state without reading configuration.
func newApp() (*App, error) {
	pal := appearance.DefaultPalette
	a := &App{
		wrap:        map[*session.Network]*network{},
		onDisk:      map[string]bool{},
		saving:      map[string]int{},
		saveFailed:  map[string]bool{},
		absent:      map[string]time.Time{},
		unwritten:   map[string]core.Profile{},
		col:         newColors(pal),
		showBuffers: true, showNicks: true, showEvents: true, colorNicks: true, linkPreviews: true,
		keys:          keybind.Defaults(false),
		wallpaperPath: wallpaper.Desktop,
		clicks:        map[string]*widget.Clickable{},
		selects:       map[string]*widget.Selectable{},
		stopAt:        map[any][]listLevel{},
		hovered:       map[tipKey]*hoverState{},
	}
	faces, err := bundledFaces()
	if err != nil {
		return nil, err
	}
	th, err := newTheme(a.col, faces)
	if err != nil {
		return nil, err
	}
	a.th, a.faces = th, faces
	a.newManager()
	a.input.SingleLine, a.input.Submit = true, true
	a.wantFocus = true
	return a, nil
}

func (a *App) loop() error {
	if !a.demo {
		// Opening the credential store can probe the OS keychain for a while.
		go func() { _, _, _ = a.resolveStore(); a.update(func() {}) }()
	}
	// On macOS a window cannot be created while every display is asleep:
	// Gio would panic. Wait for one (display.go).
	if err := displayGate(); err != nil {
		return err
	}
	w := new(app.Window)
	a.title = "Irkki"
	minSized := a.fontSize()
	w.Option(app.Title("Irkki"), app.Size(unit.Dp(1280), unit.Dp(800)), app.MinSize(minWindow(minSized)))
	a.win.Store(w)
	a.mgr.Lock()
	a.expl = explorer.NewExplorer(w)
	a.mgr.Unlock()
	var ops op.Ops
	activated := false
	for {
		ev := w.Event()
		a.expl.ListenEvents(ev)
		switch e := ev.(type) {
		case app.DestroyEvent:
			a.shutdown()
			return e.Err
		case app.ConfigEvent:
			a.mgr.Lock()
			a.mgr.SetFocused(e.Config.Focused)
			a.mgr.Unlock()
		case app.FrameEvent:
			var began time.Time
			if a.bench != nil {
				began = time.Now()
			}
			if !activated {
				// The first frame means the native window exists. A bare
				// binary on macOS needs a nudge to show it (activate_darwin.go).
				activated = true
				activateApp()
			}
			gtx := app.NewContext(&ops, e)
			a.mgr.Lock()
			a.frame(gtx)
			var tok int64
			if a.bench != nil {
				tok = a.bench.next
			}
			size := a.fontSize()
			a.mgr.Unlock()
			e.Frame(gtx.Ops)
			if size != minSized {
				minSized = size
				w.Option(app.MinSize(minWindow(size)))
			}
			if a.bench != nil {
				a.bench.rec.Frame(began, tok)
			}
		}
	}
}

// frame is one pass over input, then drawing. Caller holds a.mgr.
func (a *App) frame(gtx layout.Context) layout.Dimensions {
	size := a.fontSize()
	gtx.Metric = scaleMetric(gtx.Metric, size)
	// A size changed while this frame was drawn shows in the next one.
	defer func() {
		if a.fontSize() != size {
			gtx.Execute(op.InvalidateCmd{})
		}
	}()
	defer func() { a.frameSel, a.drawn = a.sel, true }()
	a.handleKeys(gtx)
	if a.copyNext {
		a.copyNext = false
		a.copyBuffer(gtx)
	}
	a.keepSelectionListed()
	a.viewMentions()
	a.noteOutages()
	a.noteRemotes()
	a.pasteEvents(gtx)
	a.scriptTick()
	a.updateTitle()
	a.handleInput(gtx)
	a.typing.switched = false
	switch {
	case a.focusTag != nil:
		gtx.Execute(key.FocusCmd{Tag: a.focusTag})
		a.wantFocus = false
		if a.focusRetry > 0 && !gtx.Focused(a.focusTag) {
			a.focusRetry-- // keep asking until the widget has been drawn
			gtx.Execute(op.InvalidateCmd{})
		} else {
			a.focusTag, a.focusRetry = nil, 0
		}
	case a.wantFocus && !a.overlayOpen():
		gtx.Execute(key.FocusCmd{Tag: &a.input})
		a.wantFocus = false
	}
	if a.prompt == nil {
		for _, n := range a.networks() {
			if n.NeedTOTP {
				a.promptTOTP(n)
				break
			}
		}
	}
	if a.plus.Clicked(gtx) {
		a.openConnect("")
	}
	return a.layoutRoot(gtx)
}

func (a *App) overlayOpen() bool {
	return a.switcher.open || a.connect.open || a.notice != nil || a.prompt != nil || a.dlg != nil || a.menu != nil || a.browser.open || a.settings.open || a.search.open || a.netstat.open || a.scripts.ui.open
}

// handleInput consumes editor events of the message box.
func (a *App) handleInput(gtx layout.Context) {
	if a.overlayOpen() {
		return
	}
	for {
		ev, ok := a.input.Update(gtx)
		if !ok {
			return
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			a.enterPressed()
		case widget.ChangeEvent:
			a.trackDraft()
			a.noteTyped()
			a.typedAfterMove()
			if n, _ := a.currentBuffer(); n != nil && !strings.HasPrefix(a.input.Text(), "/") {
				n.TypingInput(a.sel.name, a.input.Text())
			}
		}
	}
}

var _ = color.NRGBA{}

// prefsOf reads the session preferences out of the shared configuration.
func prefsOf(cfg core.Config) session.Prefs {
	p := session.Prefs{
		HighlightWords: append([]string(nil), cfg.HighlightKeywords...),
		IgnoreRules:    append([]string(nil), cfg.IgnoreRules...),
		ShowTyping:     true,
		Scrollback:     core.DesktopScrollback(cfg.Desktop),
	}
	if cfg.Theme.Name != "" {
		p.ShowTyping, p.SendTyping = cfg.Theme.ShowTyping, cfg.Theme.SendTyping
	}
	return p
}
