//go:build cgo && !ci

package gioui

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
)

// Script windows are read-only panes a script writes to. They sit in the
// sidebar under Saved, belong to no network and have no way to send. A window
// is named by its script and title, so a script can reach only its own.

const (
	windowPrefix = "window:"
	windowLimit  = 1000 // lines kept per window
)

type scriptWindow struct {
	key, script, title string
	action, command    string // an optional button in the header
	lines              []string
	list               widget.List
	btn                widget.Clickable
}

func windowKey(script, title string) string { return script + "/" + title }

func isWindowPane(name string) bool { return strings.HasPrefix(name, windowPrefix) }

// isPane reports whether a network-less selection is one of the list views
// rather than the Mentions view.
func isPane(name string) bool {
	return name == catchupView || name == savedView || name == helpView || name == consoleView || isWindowPane(name)
}

func (a *App) windowByKey(key string) *scriptWindow {
	for _, w := range a.scripts.windows {
		if w.key == key {
			return w
		}
	}
	return nil
}

func (a *App) openWindow(script, title string) *scriptWindow {
	key := windowKey(script, title)
	if w := a.windowByKey(key); w != nil {
		return w
	}
	w := &scriptWindow{key: key, script: script, title: title}
	w.list.Axis = layout.Vertical
	a.scripts.windows = append(a.scripts.windows, w)
	return w
}

// dropWindow removes a window; if it is on screen the Mentions view returns.
func (a *App) dropWindow(key string, asked bool) {
	sc := &a.scripts
	for i, w := range sc.windows {
		if w.key != key {
			continue
		}
		if a.sel.net == nil && a.sel.name == windowPrefix+key {
			a.leaveView(nil, "", asked)
		}
		sc.windows = append(sc.windows[:i], sc.windows[i+1:]...)
		return
	}
}

func (a *App) printWindow(w *scriptWindow, text string) {
	w.lines = append(w.lines, text)
	if len(w.lines) > windowLimit {
		w.lines = w.lines[len(w.lines)-windowLimit:]
	}
}

// The Windower methods run on a script's goroutine while it holds its own lock,
// so each hands its work to a goroutine that takes the window lock.

func (h scriptHost) WindowOpen(script, title string) {
	h.a.later(func() { h.a.openWindow(script, title) })
}

func (h scriptHost) WindowPrint(script, title, text string) {
	text = scripthost.Clean(text)
	h.a.later(func() { h.a.printWindow(h.a.openWindow(script, title), text) })
}

func (h scriptHost) WindowClear(script, title string) {
	h.a.later(func() { h.a.openWindow(script, title).lines = nil })
}

func (h scriptHost) WindowShow(script, title string) {
	h.a.later(func() {
		key := h.a.openWindow(script, title).key
		h.a.offerUnasked(nil, windowPrefix+key)
	})
}

func (h scriptHost) WindowClose(script, title string) {
	h.a.later(func() { h.a.dropWindow(windowKey(script, title), false) })
}

func (h scriptHost) WindowsClosed(name string) {
	h.a.later(func() {
		for _, w := range append([]*scriptWindow(nil), h.a.scripts.windows...) {
			if w.script == name {
				h.a.dropWindow(w.key, false)
			}
		}
	})
}

func (h scriptHost) WindowButton(owner, title, label, cmd string) {
	label = scripthost.Clean(label)
	h.a.later(func() {
		if w := h.a.windowByKey(windowKey(owner, title)); w != nil {
			w.action, w.command = label, cmd
		}
	})
}

// StatusChanged is called when a script sets its status text.
func (h scriptHost) StatusChanged() { h.a.later(h.a.refreshScriptStatus) }

func (a *App) refreshScriptStatus() {
	sc := &a.scripts
	if sc.mgr == nil {
		return
	}
	var labels []string
	if !sc.hidden {
		for _, active := range sc.mgr.Scripts() {
			if label := scripthost.Clean(active.Status()); label != "" {
				labels = append(labels, label)
			}
		}
	}
	text := []rune(strings.Join(labels, " · "))
	if len(text) > 44 {
		text = append(text[:43], '…')
	}
	sc.status = string(text)
}

// windowTitle is the heading and hint of a window pane.
func (a *App) windowTitle(name string) (title, sub string) {
	if w := a.windowByKey(strings.TrimPrefix(name, windowPrefix)); w != nil {
		return w.title, "Written by the " + w.script + " script · read-only · /close closes it"
	}
	return "Window", "This window was closed."
}

func (a *App) layoutWindow(gtx layout.Context) layout.Dimensions {
	w := a.windowByKey(strings.TrimPrefix(a.sel.name, windowPrefix))
	if w == nil {
		return layout.Center.Layout(gtx, a.sans(14, a.col.Muted, "This window was closed.").Layout)
	}
	if w.action != "" && w.btn.Clicked(gtx) {
		a.runOwned(w.script, w.command)
	}
	return inset(18, 6, 12, 6, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if w.action == "" {
					return layout.Dimensions{}
				}
				gtx.Constraints.Min.X = 0
				return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.W.Layout(gtx, a.button(&w.btn, w.action, true))
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if len(w.lines) == 0 {
					return layout.Center.Layout(gtx, a.sans(14, a.col.Muted, "Nothing written yet.").Layout)
				}
				// Short windows read from the top; once they overflow they follow the newest line.
				p := w.list.Position
				w.list.ScrollToEnd = p.First > 0 || p.Count > 0 && p.Count < len(w.lines)
				return material.List(a.th, &w.list).Layout(gtx, len(w.lines), func(gtx layout.Context, i int) layout.Dimensions {
					return a.mono(chatSize, a.col.Fg, w.lines[i]).Layout(gtx)
				})
			}),
		)
	})(gtx)
}

// runOwned runs a command that a script registered, only for its owner.
func (a *App) runOwned(owner, command string) {
	sc := &a.scripts
	if a.inHostWindow() {
		a.localNotice("Scripts don't run while you are typing to a host.")
		return
	}
	if sc.mgr == nil {
		return
	}
	if info, ok := sc.mgr.Command(command); !ok || info.Script != owner {
		return
	}
	ctx := script.CommandContext{}
	if n, _ := a.currentBuffer(); n != nil {
		ctx.Network, ctx.Buffer = n.Profile.Name, a.sel.name
	}
	select {
	case sc.in <- func() {
		if err := sc.mgr.RunOwnedCommand(owner, command, "", ctx); err != nil {
			a.update(func() { a.scriptMessage(err.Error(), true) })
		}
	}:
	default:
		a.scriptMessage("Script queue full", true)
	}
}

// ---- key bindings -----------------------------------------------------------

var scriptKeyChoices = []string{"Off", "F7", "F8", "F9"}

// scriptKeyShortcuts turns the saved script key bindings into shortcuts.
func (a *App) scriptKeyShortcuts() []shortcut {
	sc := &a.scripts
	if sc.mgr == nil {
		return nil
	}
	var out []shortcut
	for id, k := range sc.keys {
		if k != "F7" && k != "F8" && k != "F9" {
			continue
		}
		id := id
		out = append(out, shortcut{key.Name(k), 0, func(a *App) {
			if id == "events" {
				a.scriptCommand("/script events")
			} else if owner, cmd, ok := strings.Cut(id, " "); ok {
				a.runOwned(owner, cmd)
			}
		}})
	}
	return out
}

// setScriptKey binds an action to a key, or to none with "Off". A key belongs
// to one action, so binding it elsewhere takes it away from the old one.
func (a *App) setScriptKey(id, k string) {
	sc := &a.scripts
	if sc.keys == nil {
		sc.keys = map[string]string{}
	}
	if k == "Off" {
		k = "off"
	} else {
		for other, val := range sc.keys {
			if val == k {
				delete(sc.keys, other)
			}
		}
	}
	sc.keys[id] = k
	a.saveScriptSettings()
}

func (a *App) saveScriptSettings() {
	sc := &a.scripts
	a.refreshScriptStatus()
	if !a.mgr.Persist {
		return
	}
	keys, hidden := make(map[string]string, len(sc.keys)), sc.hidden
	for k, v := range sc.keys {
		keys[k] = v
	}
	a.saves.add(func() {
		if err := core.UpdateConfig(func(c *core.Config) error {
			c.ScriptKeys, c.HideScriptStatus = keys, hidden
			return nil
		}); err != nil {
			a.update(func() { sc.ui.status = err.Error() })
		}
	})
}

func (a *App) scriptsSettings(gtx layout.Context) layout.Dimensions {
	sc := &a.scripts
	ui := &sc.ui
	if ui.showStatus.Update(gtx) {
		sc.hidden = !ui.showStatus.Value
		a.saveScriptSettings()
	}
	ui.showStatus.Value = !sc.hidden
	type item struct{ id, label string }
	items := []item{{"events", "Open Events"}}
	for _, c := range sc.mgr.Commands() {
		items = append(items, item{c.Script + " " + c.Name, c.Script + "   " + c.Name})
	}
	return a.framed(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.list(gtx, &ui.settingsList, len(items)+1, func(gtx layout.Context, i int) layout.Dimensions {
			if i == 0 {
				return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.check(&ui.showStatus, "Show Lua status items")(gtx)
				})
			}
			it := items[i-1]
			current := "Off"
			if k := sc.keys[it.id]; k != "" && k != "off" {
				current = k
			}
			children := []layout.FlexChild{layout.Flexed(1, oneLine(a.sans(13, a.col.Fg, it.label)).Layout)}
			for _, choice := range scriptKeyChoices {
				choice := choice
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					clicked, dims := a.chip(gtx, "scrkey:"+it.id+"\x00"+choice, choice, current == choice)
					if clicked {
						a.setScriptKey(it.id, choice)
					}
					return dims
				}))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

// ---- OTR ----------------------------------------------------------------------

// OTR queues an encryption control from a script. Scripts reach it only with
// the encryption permission, only for private nickname buffers, and the host
// never exposes keys or a way to send around the engine.
func (h scriptHost) OTR(network, name, operation, fingerprint string) {
	a := h.a
	sc := &a.scripts
	session := script.OTRTarget(h.Context(), network)
	if session == nil {
		a.scriptReport("otr", "OTR runs on connected direct IRC and Injected profiles; on WeeChat use its own /otr (development branch only)")
		return
	}
	if operation == "start" {
		session.OTRRequire(name)
	}
	job := func() {
		notices, err := session.OTRControl(name, operation, fingerprint)
		if err != nil {
			notices = append(notices, err.Error())
		}
		a.update(func() {
			if n, target, ok := a.scriptTarget(network, name); ok {
				for _, line := range notices {
					n.Notice(target, "[OTR] "+scripthost.Clean(line))
				}
			}
		})
	}
	select {
	case sc.out <- job:
	default:
		a.scriptReport("otr", "too many queued operations; OTR start remains blocked until retried or explicitly turned off")
	}
}
