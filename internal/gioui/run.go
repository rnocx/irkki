//go:build cgo && !ci

// Package gioui is the desktop client, drawn with Gio (gioui.org). It shares
// the IRC engine, state and configuration with the terminal client and holds
// only presentation code.
package gioui

import (
	"fmt"
	"image/color"
	"os"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

// Options configures Run.
type Options struct {
	// Demo fills the window with fake networks instead of connecting. It is
	// meant for screenshots and is enabled with IRKKI_GIO_DEMO=1.
	Demo bool
}

// Run opens the window and blocks until it is closed.
func Run() error {
	opts := Options{Demo: os.Getenv("IRKKI_GIO_DEMO") != ""}
	a, err := New(opts)
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		err := a.loop()
		core.CloseHistory()
		done <- err
		os.Exit(0)
	}()
	app.Main()
	return <-done
}

// New builds the client. It does not open a window.
func New(opts Options) (*App, error) {
	a, err := newApp()
	if err != nil {
		return nil, err
	}
	a.demo = opts.Demo
	if opts.Demo {
		a.loadDemo()
		return a, nil
	}
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		return nil, fmt.Errorf("cannot read configuration: %w", err)
	}
	a.addSavedProfiles(cfg.Profiles)
	if len(a.nets) == 0 {
		a.openConnect("")
	} else {
		a.selectBuffer(a.nets[0], "Server")
	}
	return a, nil
}

// newApp builds the client state without reading configuration.
func newApp() (*App, error) {
	pal := appearance.DefaultPalette
	a := &App{
		col:         newColors(pal),
		showBuffers: true, showNicks: true, showEvents: true,
		clicks: map[string]*widget.Clickable{},
	}
	th, err := newTheme(a.col)
	if err != nil {
		return nil, err
	}
	a.th = th
	a.input.SingleLine, a.input.Submit = true, true
	a.wantFocus = true
	return a, nil
}

func (a *App) loop() error {
	w := new(app.Window)
	w.Option(app.Title("Irkki"), app.Size(unit.Dp(1280), unit.Dp(800)), app.MinSize(unit.Dp(640), unit.Dp(400)))
	a.win = w
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			a.shutdown()
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			a.mu.Lock()
			a.frame(gtx)
			a.mu.Unlock()
			e.Frame(gtx.Ops)
		}
	}
}

func (a *App) shutdown() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, n := range a.nets {
		a.disconnect(n)
	}
}

// frame is one pass over input, then drawing. Caller holds a.mu.
func (a *App) frame(gtx layout.Context) layout.Dimensions {
	a.handleKeys(gtx)
	a.handleInput(gtx)
	switch {
	case a.focusTag != nil:
		gtx.Execute(key.FocusCmd{Tag: a.focusTag})
		a.focusTag, a.wantFocus = nil, false
	case a.wantFocus && !a.overlayOpen():
		gtx.Execute(key.FocusCmd{Tag: &a.input})
		a.wantFocus = false
	}
	if a.plus.Clicked(gtx) {
		a.openConnect("")
	}
	return a.layoutRoot(gtx)
}

func (a *App) overlayOpen() bool { return a.switcher.open || a.connect.open || a.notice != nil }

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
		if _, ok := ev.(widget.SubmitEvent); ok {
			a.submitInput()
		}
	}
}

var _ = color.NRGBA{}
