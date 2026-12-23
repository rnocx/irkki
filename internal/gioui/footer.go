//go:build cgo && !ci

package gioui

import (
	"image"
	"os"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/openurl"
)

// The buttons at the right of the sidebar footer: disconnect the network the
// footer talks about, and the cogwheel with its menu.

var (
	settingsIcon, _   = widget.NewIcon(icons.ActionSettings)
	disconnectIcon, _ = widget.NewIcon(icons.ActionExitToApp)
)

// openInEditor is replaced by tests, so they start nothing.
var openInEditor = openurl.OpenInEditor

// footerButton draws one icon button. label names it for screen readers; a
// disabled button is dimmed and takes no clicks.
func (a *App) footerButton(gtx layout.Context, btn *widget.Clickable, icon *widget.Icon, label string, enabled bool) layout.Dimensions {
	fg := a.col.Muted
	if !enabled {
		fg = mix(a.col.Muted, a.col.Panel, .55)
		gtx = gtx.Disabled()
	}
	d := a.clickable(gtx, btn, 6, func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(28), gtx.Dp(28))
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		semantic.DescriptionOp(label).Add(gtx.Ops)
		if enabled {
			pointer.CursorPointer.Add(gtx.Ops)
			if btn.Hovered() || gtx.Focused(btn) {
				fillRound(gtx, a.col.Hover, size, gtx.Dp(6))
				fg = a.col.Fg
			}
		}
		return layout.UniformInset(5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
			icon.Layout(gtx, fg)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		})
	})
	if enabled {
		a.tooltip(gtx, btn, btn.Hovered(), label)
	}
	return d
}

// openSettingsMenu is the cogwheel's menu. It opens above the footer.
func (a *App) openSettingsMenu() {
	a.openPopup("", []menuItem{
		{label: "Settings…", run: func() { a.openSettings("") }},
		{label: "Catch up channels…", run: func() { a.openCatchFilter(false) }},
		{label: "Open config file", run: a.openConfigFile},
	})
	a.menu.above = a.footerH
}

// openConfigFile opens config.toml in the system's text editor, creating it
// first when there is none. The config watcher picks up what is saved.
func (a *App) openConfigFile() {
	path, err := core.ConfigPath()
	if err == nil {
		if _, statErr := os.Stat(path); statErr != nil {
			err = core.UpdateConfig(func(*core.Config) error { return nil })
		}
	}
	if err == nil {
		err = openInEditor(path, func(err error) {
			a.update(func() { a.setFlash("Could not open " + path + ": " + err.Error()) })
		})
	}
	if err != nil {
		a.setFlash("Could not open the config file: " + err.Error())
		return
	}
	a.setFlash("Opening " + path)
}
