//go:build cgo && !ci

package gioui

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/scripthost"
)

// The Scripts window: installed and published scripts, an editor, and the log
// of callbacks. It ports the Fyne "studio" minus its key-binding tab.

var scriptTabs = []string{"Local", "Browse", "Editor", "Events", "Settings", "WeeChat"}

type scriptsUI struct {
	open   bool
	tab    int
	status string
	list   widget.List
	events widget.List
	sel    int // selected event
	editor widget.Editor
	event  int // sample event index
	detail widget.List
	close  widget.Clickable

	showStatus    widget.Bool
	settingsList  widget.List
	remoteList    widget.List
	remote        []relay.Script
	remoteRequest uint64
	remoteStatus  string
	remoteOwner   *network
	remoteGen     int
	remoteClient  relay.Session
}

func (a *App) openScripts(tab string) {
	ui := &a.scripts.ui
	if a.scripts.mgr == nil {
		a.localNotice("Scripting is unavailable: no config folder.")
		return
	}
	if !ui.open {
		ui.sel = -1
		ui.list.Axis, ui.events.Axis, ui.detail.Axis, ui.settingsList.Axis = layout.Vertical, layout.Vertical, layout.Vertical, layout.Vertical
		ui.editor.SingleLine = false
		ui.editor.Submit = false
	}
	ui.open = true
	ui.remoteRequest++
	if tab == "WeeChat" {
		a.loadWeeChatScripts()
	}
	for i, name := range scriptTabs {
		if name == tab {
			ui.tab = i
		}
	}
	a.scripts.rows = scripthost.Rows(a.scripts.mgr)
	if ui.tab == 2 {
		a.focusTag = &ui.editor
	}
	if ui.tab == 3 {
		ui.sel = len(a.scripts.events) - 1
	}
}

func (a *App) closeScripts() {
	a.scripts.ui.open = false
	a.wantFocus = true
}

// currentRow is the selected script of the Local or Browse list.
func (a *App) currentRow() (scripthost.Row, bool) {
	for _, r := range a.scripts.rows {
		if r.Name == a.scripts.cursor {
			return r, true
		}
	}
	return scripthost.Row{}, false
}

func (a *App) visibleRows() []scripthost.Row {
	var out []scripthost.Row
	for _, r := range a.scripts.rows {
		if (a.scripts.ui.tab == 1) == (r.Remote || r.Latest != "") {
			out = append(out, r)
		}
	}
	return out
}

func scriptDetail(r scripthost.Row) string {
	var parts []string
	if r.Description != "" {
		parts = append(parts, scripthost.Clean(r.Description))
	}
	if len(r.Permissions) > 0 {
		parts = append(parts, "needs: "+scripthost.Clean(strings.Join(r.Permissions, ", ")))
	}
	if r.Err != "" {
		parts = append(parts, "! "+scripthost.Clean(r.Err))
	}
	return strings.Join(parts, " · ")
}

// scriptButton is a pill that can be disabled.
func (a *App) scriptButton(gtx layout.Context, id, label string, enabled, primary bool) (clicked bool, dims layout.Dimensions) {
	btn := a.click("scr:" + id)
	if !enabled {
		dims = background(gtx.Disabled(), mix(a.col.Hover, a.col.Bg, .5), 16, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 6, Bottom: 6}.Layout(gtx, a.bold(13, a.col.Muted, label).Layout)
		})
		return false, dims
	}
	clicked = btn.Clicked(gtx)
	dims = layout.Inset{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.clickable(gtx, btn, 16, func(gtx layout.Context) layout.Dimensions {
			bg, fg := a.col.Hover, a.col.Fg
			if primary {
				bg, fg = a.col.Accent, a.col.Bg
			} else if btn.Hovered() {
				bg = mix(bg, a.col.Fg, .08)
			}
			return background(gtx, bg, 16, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 6, Bottom: 6}.Layout(gtx, a.bold(13, fg, label).Layout)
			})
		})
	})
	return
}

type scrBtn struct {
	id, label string
	enabled   bool
	primary   bool
	run       func()
}

func (a *App) buttonBar(gtx layout.Context, bs []scrBtn) layout.Dimensions {
	children := make([]layout.Widget, len(bs))
	for i, b := range bs {
		children[i] = inset(0, 0, 6, 4, func(gtx layout.Context) layout.Dimensions {
			clicked, dims := a.scriptButton(gtx, b.id, b.label, b.enabled, b.primary)
			if clicked {
				b.run()
			}
			return dims
		})
	}
	// Wraps, so no button is squeezed at large text sizes.
	return flow(gtx, children)
}

func (a *App) layoutScripts(gtx layout.Context) {
	sc := &a.scripts
	ui := &sc.ui
	if a.modal(gtx, 940, 24, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.scriptsHeader),
			layout.Rigid(spacer(0, 10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				h := min(gtx.Dp(470), gtx.Constraints.Max.Y-gtx.Dp(130))
				gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
				switch ui.tab {
				case 2:
					return a.scriptsEditor(gtx)
				case 3:
					return a.scriptsEvents(gtx)
				case 4:
					return a.scriptsSettings(gtx)
				case 5:
					return a.weeChatScripts(gtx)
				}
				return a.scriptsList(gtx)
			}),
			layout.Rigid(spacer(0, 8)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				status := ui.status
				if status == "" && sc.busy {
					status = "Working…"
				}
				return oneLine(a.sans(12, a.col.Muted, status)).Layout(gtx)
			}),
		)
	}) {
		a.closeScripts()
	}
}

func (a *App) scriptsHeader(gtx layout.Context) layout.Dimensions {
	ui := &a.scripts.ui
	children := []layout.FlexChild{layout.Rigid(a.bold(17, a.col.Fg, "Scripts").Layout), layout.Rigid(spacer(18, 0))}
	for i, name := range scriptTabs {
		if name == "WeeChat" && (a.sel.net == nil || !core.IsWeeChatBackend(a.sel.net.Profile.Backend)) {
			continue
		}
		i, name := i, name
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			clicked, dims := a.chip(gtx, "scrtab:"+name, name, ui.tab == i)
			if clicked && ui.tab != i {
				switch name {
				case "Browse":
					if a.scripts.mgr.OnlineStale() {
						a.scriptCommand("/script available")
						return dims
					}
				case "Editor":
					if ui.tab < 2 {
						if r, ok := a.currentRow(); ok && !r.Remote && a.scripts.source.Name != r.Name {
							a.editScript(r.Name)
							return dims
						}
					}
				}
				a.openScripts(name)
			}
			return dims
		}))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	}), layout.Rigid(a.button(&ui.close, "Close", false)))
	if ui.close.Clicked(gtx) {
		a.closeScripts()
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func (a *App) scriptsList(gtx layout.Context) layout.Dimensions {
	sc := &a.scripts
	rows := a.visibleRows()
	r, have := a.currentRow()
	idle := !sc.busy
	hint := "Select an installed script to manage it."
	if len(rows) == 0 {
		hint = "No scripts here. Put a .lua file in " + sc.mgr.Root + ", then press Refresh."
		if sc.ui.tab == 1 {
			hint = "No online list yet. Press Refresh to fetch the official scripts."
		}
	} else if sc.ui.tab == 1 {
		hint = "Review source and dependencies before installing."
		if e := sc.mgr.OnlineError(); e != "" {
			hint += " Online list unavailable: " + scripthost.Clean(e)
		}
	}
	run := func(verb string) func() {
		return func() {
			if r, ok := a.currentRow(); ok {
				a.scriptCommand("/script " + verb + " " + r.Name)
			}
		}
	}
	toggle := scrBtn{id: "toggle", label: "Load", enabled: have && idle, primary: true, run: run("load")}
	if have && r.Remote {
		toggle.label, toggle.run = "Install", func() { a.reviewInstall(r.Name, false) }
	} else if have && r.Loaded {
		toggle.label, toggle.run = "Unload", run("unload")
	}
	auto := scrBtn{id: "auto", label: "Autoload", enabled: have && idle && !r.Remote, run: run("autoload")}
	if have && r.Enabled {
		auto.label, auto.run = "Stop autoloading", run("unautoload")
	}
	bar := []scrBtn{toggle,
		{id: "edit", label: "Edit", enabled: have && idle && !r.Remote, run: func() { a.editScript(r.Name) }},
		{id: "view", label: "View code", enabled: have && idle, run: run("view")},
		{id: "update", label: "Update", enabled: have && idle && r.Latest != "", run: func() { a.reviewInstall(r.Name, true) }},
		{id: "reload", label: "Reload", enabled: have && idle && !r.Remote, run: run("reload")},
		auto,
		{id: "revoke", label: "Revoke approval", enabled: have && idle && !r.Remote, run: run("revoke")},
		{id: "upgrade", label: "Update all", enabled: idle, run: func() { a.scriptCommand("/script upgrade") }},
		{id: "refresh", label: "Refresh", enabled: idle, run: func() {
			if sc.ui.tab == 1 {
				a.scriptCommand("/script available")
			}
			sc.rows = scripthost.Rows(sc.mgr)
		}},
	}
	return a.ordered().
		rigid(a.sans(12, a.col.Muted, hint).Layout).
		rigid(spacer(0, 6)).
		flexed(1, func(gtx layout.Context) layout.Dimensions {
			return a.framed(gtx, func(gtx layout.Context) layout.Dimensions {
				list := &sc.ui.list
				return a.list(gtx, list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
					return a.scriptRow(gtx, rows[i])
				})
			})
		}).
		rigid(spacer(0, 10)).
		rigid(func(gtx layout.Context) layout.Dimensions { return a.buttonBar(gtx, bar) }).
		layout(gtx, layout.Flex{Axis: layout.Vertical})
}

// framed draws a bordered, slightly raised box around a scrolling area.
func (a *App) framed(gtx layout.Context, w layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints.Min = size
	return background(gtx, mix(a.col.Bg, a.col.Fg, .05), 8, func(gtx layout.Context) layout.Dimensions {
		d := layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, w)
		d.Size = size
		return d
	})
}

func (a *App) scriptRow(gtx layout.Context, r scripthost.Row) layout.Dimensions {
	btn := a.click("scrrow:" + r.Name)
	if btn.Clicked(gtx) {
		a.scripts.cursor = r.Name
	}
	sel := a.scripts.cursor == r.Name
	title := scripthost.Clean(r.Name)
	if r.Version != "" {
		title += "  " + scripthost.Clean(r.Version)
	}
	state := r.Source + " · " + scripthost.State(r)
	if r.Enabled {
		state += " · autoload"
	}
	if r.Latest != "" {
		state += " · update " + scripthost.Clean(r.Latest)
	}
	return a.clickable(gtx, btn, 6, func(gtx layout.Context) layout.Dimensions {
		bg := a.col.Bg
		bg.A = 0
		if sel {
			bg = a.col.Lit
		} else if btn.Hovered() {
			bg = a.col.Hover
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return background(gtx, bg, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(oneLine(a.bold(13, a.col.Fg, title)).Layout),
							layout.Rigid(spacer(14, 0)),
							layout.Rigid(oneLine(a.sans(12, a.col.Accent, state)).Layout),
						)
					}),
					layout.Rigid(oneLine(a.sans(12, a.col.Muted, scriptDetail(r))).Layout),
				)
			})
		})
	})
}

func (a *App) scriptsEditor(gtx layout.Context) layout.Dimensions {
	sc := &a.scripts
	ui := &sc.ui
	have := sc.source.Name != ""
	idle := !sc.busy
	modified := have && ui.editor.Text() != sc.source.Text
	title := "Choose an installed script under Local and press Edit."
	if have {
		state := "Saved"
		if modified {
			state = "Modified"
		}
		title = state + " · " + sc.source.Name + " · " + sc.source.Path
	}
	bar := []scrBtn{
		{id: "apply", label: "Apply & reload", enabled: have && idle, primary: true, run: a.applyDraft},
		{id: "try", label: "Run sample: " + sampleEvents[ui.event], enabled: have && idle, run: a.tryEvent},
		{id: "next", label: "Next event", enabled: have, run: func() { ui.event = (ui.event + 1) % len(sampleEvents) }},
		{id: "revert", label: "Revert", enabled: have && modified, run: func() { ui.editor.SetText(sc.source.Text) }},
		{id: "previous", label: "Previous", enabled: have && sc.prev != nil && sc.prev.Name == sc.source.Name, run: func() { ui.editor.SetText(sc.prev.Text) }},
	}
	return a.ordered().
		rigid(oneLine(a.sans(12, a.col.Muted, scripthost.Clean(title))).Layout).
		rigid(spacer(0, 6)).
		flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return a.field(&ui.editor, "Lua source")(gtx)
		}).
		rigid(spacer(0, 10)).
		rigid(func(gtx layout.Context) layout.Dimensions { return a.buttonBar(gtx, bar) }).
		layout(gtx, layout.Flex{Axis: layout.Vertical})
}

func (a *App) scriptsEvents(gtx layout.Context) layout.Dimensions {
	sc := &a.scripts
	ui := &sc.ui
	events := sc.events
	detail := "No callbacks recorded yet."
	if len(events) > 0 {
		detail = "Select a callback to inspect it."
	}
	if ui.sel >= 0 && ui.sel < len(events) {
		detail = events[ui.sel].detail
	}
	bar := []scrBtn{
		{id: "src", label: "Open source", enabled: ui.sel >= 0 && ui.sel < len(events) && events[ui.sel].name != "" && !sc.busy, run: func() { a.editScript(events[ui.sel].name) }},
		{id: "clear", label: "Clear log", enabled: len(events) > 0, run: func() { sc.events, ui.sel = nil, -1 }},
	}
	return a.ordered().
		flexed(1, func(gtx layout.Context) layout.Dimensions {
			return a.framed(gtx, func(gtx layout.Context) layout.Dimensions {
				ui.events.ScrollToEnd = ui.sel >= len(events)-1
				return a.list(gtx, &ui.events, len(events), func(gtx layout.Context, i int) layout.Dimensions {
					btn := a.click("screv:" + itoa(i))
					if btn.Clicked(gtx) {
						ui.sel = i
					}
					return a.clickable(gtx, btn, 4, func(gtx layout.Context) layout.Dimensions {
						bg := a.col.Bg
						bg.A = 0
						if ui.sel == i {
							bg = a.col.Lit
						}
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return background(gtx, bg, 4, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 8, Right: 8, Top: 2, Bottom: 2}.Layout(gtx, oneLine(a.mono(12, a.col.Fg, events[i].title)).Layout)
						})
					})
				})
			})
		}).
		rigid(spacer(0, 8)).
		rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(90)
			gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
			return a.framed(gtx, func(gtx layout.Context) layout.Dimensions {
				return material.List(a.th, &ui.detail).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return a.mono(12, a.col.Fg, detail).Layout(gtx)
				})
			})
		}).
		rigid(spacer(0, 8)).
		rigid(func(gtx layout.Context) layout.Dimensions { return a.buttonBar(gtx, bar) }).
		layout(gtx, layout.Flex{Axis: layout.Vertical})
}

var _ = time.Second

func (a *App) loadWeeChatScripts() {
	ui, n := &a.scripts.ui, a.sel.net
	ui.remote = nil
	ui.remoteList.Axis = layout.Vertical
	ui.remoteStatus = "Select a connected WeeChat network."
	if n == nil || !core.IsWeeChatBackend(n.Profile.Backend) || !n.Ready || n.Relay == nil {
		return
	}
	client, gen, request := n.Relay, n.Gen, ui.remoteRequest
	ui.remoteStatus = "Loading scripts…"
	go func() {
		rows, err := relay.LoadedScripts(client)
		a.update(func() {
			if !ui.open || ui.remoteRequest != request {
				return
			}
			if a.sel.net != n || n.Gen != gen || client != n.Relay {
				ui.remoteStatus = "Connection changed. Refresh to reload."
				return
			}
			if err != nil {
				ui.remoteStatus = err.Error()
				return
			}
			ui.remoteOwner, ui.remoteGen, ui.remoteClient = n, gen, client
			ui.remote = rows
			ui.remoteStatus = itoa(len(rows)) + " loaded on " + n.Profile.Name
		})
	}()
}

func (a *App) weeChatScripts(gtx layout.Context) layout.Dimensions {
	ui := &a.scripts.ui
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, oneLine(a.sans(13, a.col.Muted, ui.remoteStatus)).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					clicked, dims := a.chip(gtx, "wc:refresh", "Refresh", false)
					if clicked {
						a.openScripts("WeeChat")
					}
					return dims
				}))
		}),
		layout.Rigid(spacer(0, 8)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return a.list(gtx, &ui.remoteList, len(ui.remote), func(gtx layout.Context, i int) layout.Dimensions {
				script := ui.remote[i]
				return layout.UniformInset(6).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, oneLine(a.bold(14, a.col.Fg, script.Name+"  "+script.Version)).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									clicked, dims := a.chip(gtx, "wc:script:"+script.Name, "Manage", false)
									if clicked {
										a.manageRemoteScript(script)
									}
									return dims
								}))
						}),
						layout.Rigid(oneLine(a.sans(13, a.col.Fg, script.Description)).Layout),
						layout.Rigid(oneLine(a.sans(12, a.col.Muted, strings.Trim(script.Author+" · "+script.License, " ·"))).Layout))
				})
			})
		}))
}

func (a *App) manageRemoteScript(script relay.Script) {
	ui := &a.scripts.ui
	n, gen, s := ui.remoteOwner, ui.remoteGen, ui.remoteClient
	if n == nil || a.sel.net != n || n.Gen != gen || n.Relay != s {
		ui.remoteStatus = "Connection changed. Refresh the list."
		return
	}
	root := a.weeChatRoot(n)
	id := root.WeeChatBufferID("Server")
	if id <= 0 {
		ui.remoteStatus = "Wait for the WeeChat core buffer."
		return
	}
	d := &dialogState{title: script.Name, paras: []string{n.Profile.Name + " · " + script.Version, "Reload and unload affect everyone using this WeeChat instance. Options opens the shared FSet buffer."}}
	d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}}
	for _, op := range []string{"Options", "Reload", "Unload"} {
		d.actions = append(d.actions, &dlgAction{label: op, run: func() {
			if a.sel.net != n || n.Gen != gen || n.Relay != s || root.WeeChatBufferID("Server") != id {
				d.err = "Connection changed. Refresh the list."
				return
			}
			a.closeDialog()
			ui.remoteStatus = "Checking " + script.Name + "…"
			request := ui.remoteRequest
			go func() {
				err := script.Execute(s, id, op)
				a.update(func() {
					if request != ui.remoteRequest || n.Gen != gen || n.Relay != s {
						return
					}
					if err != nil {
						ui.remoteStatus = err.Error()
						return
					}
					ui.remoteStatus = op + " sent for " + script.Name + " · Refresh to check the list"
					if op == "Options" {
						a.closeScripts()
						a.localNotice("Open the WeeChat FSet buffer for " + script.Name)
					}
				})
			}()
		}})
	}
	a.openDialog(d)
}
