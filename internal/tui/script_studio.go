package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
)

type studioAction struct {
	label string
	run   func()
}
type studioRow struct {
	name, text, detail string
	actions            []studioAction
}
type studioHit struct {
	x, y, w int
	run     func()
}
type windowButton struct{ owner, label, command string }
type scriptStudio struct {
	open, big, hidden      bool
	tab, note              string
	pane                   *tview.Flex
	editor                 *tview.TextArea
	source                 script.Source
	previous               *script.Source
	modified, chooseAction bool
	preview                *tview.TextView
	previewName            string
	hits                   []studioHit
	rows, events           []studioRow
	remoteRows             []studioRow
	remoteRequest          uint64
	index, action          int
	keys                   map[string]string
	buttons                map[string]windowButton
}

func (a *app) studioTabs() []string {
	tabs := []string{"Local", "Browse", "Editor", "Events", "Settings"}
	if n := a.selected.n; n != nil && core.IsWeeChatBackend(n.profile.Backend) {
		tabs = append(tabs, "WeeChat")
	}
	return tabs
}

func (a *app) emitLayout() {
	a.emit("layout_changed", map[string]any{"buffer": a.selected.name, "split": a.splitSelection.name, "horizontal": a.splitSelection.n != nil && a.splitHorizontal})
}

func (a *app) traceScript(name, event string, err error) {
	a.scriptPost(func() { a.recordScript(name, event, err) })
}

func (a *app) recordScript(name, event string, err error) {
	d := &a.studio
	detail := "Completed"
	if err != nil {
		detail = truncateFSet(clean(err.Error()), 2048)
		event = "! " + event
	}
	r := studioRow{name: name, text: fmt.Sprintf("%s  %-16s %s", time.Now().Format("15:04:05"), name, event), detail: detail}
	if err != nil {
		r.actions = append(r.actions, studioAction{"Details", func() {
			form := tview.NewForm().AddTextView("", detail, 58, 8, false, true)
			form.AddButton("Close", a.dismiss)
			a.modal("Script error", form)
		}})
	}
	if name != "" {
		r.actions = append(r.actions, studioAction{"Edit", func() { a.editScript(name) }})
	}
	r.actions = append(r.actions, studioAction{"Clear", func() { d.events = nil; a.refreshStudio() }})
	if len(d.events) == 200 {
		d.events = d.events[1:]
	}
	d.events = append(d.events, r)
	if d.open && d.tab == "Events" {
		follow := d.index >= len(d.rows)-1
		d.rows = d.events
		if follow {
			d.index = len(d.rows) - 1
		}
	}
}

func (a *app) studioCommand(f []string) bool {
	if len(f) < 2 {
		return false
	}
	switch strings.ToLower(f[1]) {
	case "events", "settings":
		if len(f) != 2 {
			return false
		}
		if strings.EqualFold(f[1], "events") {
			a.showStudio("Events")
		} else {
			a.showStudio("Settings")
		}
	case "edit":
		if len(f) != 3 {
			a.message("Usage: /script edit name")
			return true
		}
		a.editScript(f[2])
	default:
		return false
	}
	return true
}

func (a *app) selectStudioTab(tab string) {
	if tab == "Browse" && a.scripts.OnlineStale() && !a.scriptBusy {
		a.scriptCommand("/script available")
		return
	}
	d := &a.studio
	if tab == "Editor" && d.tab == "Browse" && d.index < len(d.rows) {
		a.scriptCommand("/script view " + d.rows[d.index].name)
		return
	}
	if tab == "Editor" && d.tab == "Local" && d.index < len(d.rows) {
		a.editScript(d.rows[d.index].name)
		return
	}
	a.showStudio(tab)
}

func (a *app) showStudio(tab string) {
	d := &a.studio
	a.clearChatSelection()
	d.open = true
	d.tab = tab
	d.remoteRequest++
	d.chooseAction = false
	d.note = ""
	d.index, d.action = 0, 0
	if tab == "WeeChat" {
		a.loadWeeChatScripts()
	}
	a.refreshStudio()
	if tab == "Events" {
		d.index = max(0, len(d.rows)-1)
	}
	a.relayout()
	a.render()
	a.ui.SetFocus(a.input)
	if tab == "Editor" {
		if d.preview != nil {
			a.ui.SetFocus(d.preview)
		} else if d.editor != nil {
			a.ui.SetFocus(d.editor)
		}
	}
}

func (a *app) hideStudio() {
	a.studio.open = false
	a.studio.big = false
	a.ui.SetFocus(a.input)
	a.relayout()
	a.render()
}

func (a *app) refreshStudio() {
	d := &a.studio
	if !d.open {
		return
	}
	d.rows = nil
	d.action = 0
	switch d.tab {
	case "WeeChat":
		d.rows = d.remoteRows
	case "Events":
		d.rows = d.events
	case "Settings":
		d.rows = append(d.rows, studioRow{text: fmt.Sprintf("Show status items   %t", !d.hidden), actions: []studioAction{{"Toggle", func() { d.hidden = !d.hidden; a.saveStudio() }}}})
		d.rows = append(d.rows, a.bindingRow("events", "Open Events"))
		for _, c := range a.scripts.Commands() {
			d.rows = append(d.rows, a.bindingRow(c.Script+" "+c.Name, c.Script+"  "+c.Name))
		}
	case "Local", "Browse":
		for _, r := range a.scriptRows() {
			if d.tab == "Local" && r.Remote || d.tab == "Browse" && !r.Remote && r.Latest == "" {
				continue
			}
			d.rows = append(d.rows, a.localRow(r))
		}
		if d.tab == "Browse" {
			d.note = a.scripts.OnlineError()
		}
	}
	d.index = max(0, min(d.index, len(d.rows)-1))
}

func (a *app) localRow(r scriptRow) studioRow {
	name := r.Name
	version, state := r.Version, scriptState(r)
	if r.Remote {
		state = "online"
	}
	if r.Latest != "" && a.studio.tab == "Browse" {
		version = r.Latest
		state = "update"
	}
	if r.Enabled {
		state += " · auto"
	}
	row := studioRow{name: name, text: fmt.Sprintf("%-16s %-15s %-7s %s", name, state, version, r.Description), detail: name + "  " + r.Description}
	if len(r.Permissions) > 0 {
		row.detail = name + " · requests " + strings.Join(r.Permissions, ", ")
	}
	if r.Err != "" {
		row.detail = r.Err
	}
	add := func(label string, fn func()) { row.actions = append(row.actions, studioAction{label, fn}) }
	cmd := func(label, verb string) { add(label, func() { a.scriptCommand("/script " + verb + " " + name) }) }
	if r.Remote {
		add("Install…", func() { a.reviewInstall(name, false) })
		cmd("View", "view")
		return row
	}
	if r.Loaded {
		cmd("Unload", "unload")
	} else {
		cmd("Load", "load")
	}
	cmd("Reload", "reload")
	if r.Err != "" {
		add("Inspect", func() {
			a.showStudio("Events")
			for i := len(a.studio.rows) - 1; i >= 0; i-- {
				if a.studio.rows[i].name == name {
					a.studio.index = i
					break
				}
			}
		})
	}
	add("Edit", func() { a.editScript(name) })
	if r.Enabled {
		cmd("Unautoload", "unautoload")
	} else {
		cmd("Autoload", "autoload")
	}
	if r.Latest != "" {
		add("Update…", func() { a.reviewInstall(name, true) })
	}
	if len(r.Permissions) > 0 {
		cmd("Revoke", "revoke")
	}
	for _, s := range a.windowSelections() {
		if strings.HasPrefix(s.name, name+"/") {
			add("Open "+strings.TrimPrefix(s.name, name+"/"), func() { a.hideStudio(); a.selectBuffer(s) })
		}
	}
	return row
}

func (a *app) studioJob(work func() func()) {
	if a.scriptBusy {
		a.message("Scripts are busy")
		return
	}
	a.scriptRowsCache = a.scriptRows()
	a.scriptBusy = true
	a.refreshScriptContext() // a script reads it as soon as it loads
	select {
	case a.scriptIn <- func() {
		done := work()
		a.scriptResult(func() { a.scriptBusy = false; a.refreshScriptContext(); done() })
	}:
	default:
		a.scriptBusy = false
		a.message("Script queue full")
	}
}

func (a *app) reviewInstall(name string, update bool) {
	plan, err := a.scripts.InstallPlan(name)
	if err != nil {
		a.studio.note = err.Error()
		return
	}
	var lines []string
	for _, e := range plan {
		lines = append(lines, strings.TrimSpace(e.Name+" "+clean(e.Version)+"  "+strings.Join(e.Permissions, ", ")))
	}
	text := "Install in order. New scripts stay off.\n" + strings.Join(lines, "\n")
	if update {
		text += "\nReplace " + name + " and reload if running."
	}
	form := tview.NewForm().AddTextView("", text, 58, min(15, len(lines)+3), false, true)
	form.AddButton("Cancel", a.dismiss).AddButton("Confirm", func() {
		a.dismiss()
		a.studioJob(func() func() {
			note, err := a.scripts.InstallReviewed(a.ctx, plan, update)
			return func() {
				if err == nil {
					a.showStudio("Local")
					for i, r := range a.studio.rows {
						if r.name == name {
							a.studio.index = i
						}
					}
				}
				a.finishScriptCommand("install", name, "/script reload "+name, note, err)
			}
		})
	}).SetFocus(1)
	a.modal("Review installation", form)
}

func (a *app) previewScript(c scripthost.Code) {
	d := &a.studio
	d.preview = tview.NewTextView().SetText(c.Raw).SetWrap(false)
	d.previewName = c.Name
	a.showStudio("Editor")
}

func (a *app) editScript(name string) {
	d := &a.studio
	if d.editor != nil && d.editor.GetText() != d.source.Text {
		d.preview = nil
		a.showStudio("Editor")
		if name != d.source.Name {
			d.note = "Apply or revert " + d.source.Name + " first"
		}
		return
	}
	if !script.ValidName(name) {
		a.message("Invalid script name")
		return
	}
	a.studioJob(func() func() {
		src, err := a.scripts.LocalSource(name)
		return func() {
			if err != nil {
				a.message(clean(err.Error()))
				return
			}
			if src.Online || src.Truncated {
				a.message("Edit requires a complete installed script")
				return
			}
			d.source = src
			d.modified = false
			d.preview = nil
			d.editor = tview.NewTextArea().SetWrap(false).SetText(src.Text, false)
			d.editor.SetChangedFunc(func() { d.modified = true; d.note = "" })
			a.showStudio("Editor")
		}
	})
}

func (a *app) applyScript() {
	d := &a.studio
	old, text := d.source, d.editor.GetText()
	a.studioJob(func() func() {
		err := a.scripts.ApplyEdit(old, text)
		return func() {
			a.refreshScriptContext()
			a.refreshStudio()
			a.recordScript(old.Name, "apply", err)
			var approval *script.ApprovalError
			if errors.As(err, &approval) {
				a.afterDismiss = func() {
					if d.open && d.tab == "Editor" {
						a.ui.SetFocus(d.editor)
					}
				}
				a.scriptApproval(approval.Header, a.applyScript)
				return
			}
			if err != nil {
				d.note = clean(err.Error())
				a.message(d.note)
				return
			}
			d.previous = &old
			d.source.Text = text
			d.modified = d.editor.GetText() != text
			d.note = old.Name + " reloaded"
			a.render()
		}
	})
}

func (a *app) bindingRow(id, label string) studioRow {
	d := &a.studio
	key := d.keys[id]
	if key == "" {
		key = "off"
	}
	return studioRow{text: fmt.Sprintf("%-30s %s", label, key), actions: []studioAction{{"Change key", func() {
		if d.keys == nil {
			d.keys = map[string]string{}
		}
		choices := []string{"off", "F7", "F8", "F9"}
		for i, v := range choices {
			if v != key {
				continue
			}
			next := choices[(i+1)%len(choices)]
			if next != "off" {
				for other, bound := range d.keys {
					if bound == next {
						delete(d.keys, other)
					}
				}
			}
			d.keys[id] = next
			a.saveStudio()
			break
		}
	}}}}
}

func (a *app) saveStudio() {
	d := &a.studio
	if !a.persist {
		a.refreshStudio()
		return
	}
	if err := core.UpdateConfig(func(c *core.Config) error { c.ScriptKeys = d.keys; c.HideScriptStatus = d.hidden; return nil }); err != nil {
		a.message(err.Error())
	}
	a.refreshStudio()
}

// A UI queue turn also redraws the bar for timer-driven status changes.
func (h scriptHost) StatusChanged() { h.a.scriptPost(func() {}) }
func (h scriptHost) WindowButton(owner, title, label, command string) {
	h.a.scriptPost(func() {
		d := &h.a.studio
		if d.buttons == nil {
			d.buttons = map[string]windowButton{}
		}
		d.buttons[windowName(owner, title)] = windowButton{owner, label, command}
	})
}

func (a *app) drawScriptStatus(screen tcell.Screen, x, y, avail, left int) int {
	draw := func(label string, run func()) {
		label = clean(label)
		w := cellWidth(tview.Escape(label))
		if w == 0 || avail < left+w+2 {
			return
		}
		start := x + 1 + avail - w
		tview.Print(screen, tview.Escape(label), start, y, w, tview.AlignLeft, a.accentColor())
		a.addHit(start, tview.Escape(label), run)
		avail -= w + 2
	}
	if isWindow(a.selected) {
		if b, ok := a.studio.buttons[a.selected.name]; ok {
			draw(b.label, func() { a.ownedCommand(b.owner, b.command) })
		}
	}
	if !a.studio.hidden {
		for _, s := range a.scripts.Scripts() {
			if label := s.Status(); label != "" {
				draw(label, func() { a.showStudio("Events") })
			}
		}
	}
	return avail
}

func (a *app) ownedCommand(owner, cmd string) {
	if c, ok := a.scripts.Command(cmd); ok && c.Script == owner {
		a.scriptRunCommand(cmd)
	}
}

func (a *app) tryScript() {
	d := &a.studio
	options := []string{"reconnected", "reconnecting", "history_restored", "netsplit", "away_changed", "layout_changed", "shutdown", "topic", "kick", "mode", "ready", "message", "input", "join", "part", "quit", "buffer", "connect", "disconnect"}
	choice := tview.NewDropDown().SetLabel("Sample event ").SetOptions(options, nil).SetCurrentOption(0)
	form := tview.NewForm().AddFormItem(choice)
	form.AddButton("Cancel", a.dismiss).AddButton("Try draft", func() {
		_, event := choice.GetCurrentOption()
		name, text := d.source.Name, d.editor.GetText()
		a.dismiss()
		a.studioJob(func() func() {
			output, err := script.TryEvent(text, event)
			return func() {
				d.note = "Trial · " + event + " · " + clean(output)
				if err != nil {
					d.note = clean(err.Error())
				}
				a.recordScript(name, "trial "+event, err)
				if err == nil {
					d.events[len(d.events)-1].detail = d.note
				}
			}
		})
	})
	a.afterDismiss = func() { a.ui.SetFocus(d.editor) }
	a.modal("Isolated trial · no live sends or permissions", form)
}

func (a *app) loadWeeChatScripts() {
	d, n := &a.studio, a.selected.n
	d.remoteRows = nil
	dock := a.classic()
	status := func(msg string) {
		if dock {
			d.note = msg
		} else {
			a.message(msg)
		}
	}
	if n == nil || !core.IsWeeChatBackend(n.profile.Backend) || n.relay == nil {
		status("Select a connected WeeChat network.")
		return
	}
	client, gen := n.relay, n.generation
	d.remoteRequest++
	request := d.remoteRequest
	status("Loading WeeChat scripts…")
	go func() {
		rows, err := relay.LoadedScripts(client)
		a.post(func() {
			if request != d.remoteRequest || dock && (!d.open || d.tab != "WeeChat") {
				return
			}
			if a.selected.n != n || n.generation != gen || n.relay != client {
				status("Connection changed. Refresh to reload.")
				return
			}
			if err != nil {
				status(err.Error())
				return
			}
			if len(rows) == 0 {
				status("No scripts loaded in WeeChat.")
				return
			}
			list := tview.NewList()
			for _, script := range rows {
				text := script.Name + " " + script.Version + "  " + script.Description
				detail := strings.Trim(n.profile.Name+" · "+script.Author+" · "+script.License, " ·")
				manage := func() {
					if !dock {
						a.dismiss()
					}
					if a.selected.n != n || n.generation != gen || n.relay != client {
						a.message("Connection changed. Refresh the script list.")
						return
					}
					a.manageRemoteScript(n, script)
				}
				if dock {
					d.remoteRows = append(d.remoteRows, studioRow{text: text, detail: detail, actions: []studioAction{{"Manage", manage}}})
				} else {
					list.AddItem(tview.Escape(text), tview.Escape(detail), 0, manage)
				}
			}
			if dock {
				d.note = ""
				a.refreshStudio()
			} else {
				a.listModal("WeeChat scripts · Enter to manage", list, len(rows)*2)
			}
		})
	}()
}

func (a *app) manageRemoteScript(n *network, script relay.Script) {
	s, id, gen := n.relay, n.remote["core.weechat"], n.generation
	if id <= 0 || s == nil {
		a.message("Wait for the WeeChat core buffer.")
		return
	}
	form := tview.NewForm().AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	for _, op := range []string{"Options", "Reload", "Unload"} {
		form.AddButton(op, func() {
			a.dismiss()
			if a.selected.n != n || n.generation != gen || n.relay != s || n.remote["core.weechat"] != id {
				a.message("Connection changed. Refresh the list.")
				return
			}
			go func() {
				err := script.Execute(s, id, op)
				a.post(func() {
					if n.generation != gen || n.relay != s {
						return
					}
					if err != nil {
						a.message(err.Error())
						return
					}
					a.message(op + " sent for " + script.Name + " · Refresh to check the list")
				})
			}()
		})
	}
	a.modal("WeeChat · "+tview.Escape(script.Name)+" · shared", form)
}
