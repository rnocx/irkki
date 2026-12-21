package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/keybind"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
)

// Drafts and recent events survive navigation away from the Scripts pane.
type scriptTools struct {
	source   script.Source
	draft    string
	previous *script.Source
	events   []scriptRecord
	keys     map[string]string
	hidden   bool
}
type scriptRecord struct{ name, title, detail string }

type studioPane struct {
	tab                                            string
	tabs                                           map[string]*widget.Button
	edit                                           *widget.Button
	center, library, editPane, eventPane, settings *fyne.Container
	editor                                         *widget.Entry
	filename, detail                               *widget.Label
	previous                                       *widget.Button
	events                                         *widget.List
	selected                                       int
}

func (s *workspace) scriptToolCommand(fields []string) bool {
	if len(fields) < 2 {
		return false
	}
	switch strings.ToLower(fields[1]) {
	case "edit":
		if len(fields) != 3 {
			return false
		}
		s.showScripts()
		s.editScript(fields[2])
	case "events", "settings":
		if len(fields) != 2 {
			return false
		}
		s.showScripts()
		if strings.EqualFold(fields[1], "events") {
			s.scripting.dialog.showTab("Events")
		} else {
			s.scripting.dialog.showTab("Settings")
		}
	default:
		return false
	}
	return true
}

func (d *scriptsDialog) buildStudio() {
	d.tab = "Local"
	d.tabs = map[string]*widget.Button{}
	nav := container.NewHBox()
	for _, tab := range []string{"Local", "Browse", "Editor", "Events", "Settings"} {
		b := flatButton(tab, func() {
			if tab == "Browse" && d.s.scripting.mgr.OnlineStale() {
				d.s.scriptCommand("/script available")
				return
			}
			if tab == "Editor" && d.tab == "Local" {
				if r, ok := d.current(); ok {
					d.s.editScript(r.Name)
					return
				}
			}
			d.showTab(tab)
		})
		nav.Add(b)
		d.tabs[tab] = b
	}
	d.tabs["Local"].Importance = widget.HighImportance
	d.library = container.NewBorder(d.hint, container.NewHScroll(d.buttonBar), nil, nil, container.NewStack(d.list, d.code))
	d.buildEditor()
	d.buildEvents()
	d.settings = container.NewVBox()
	d.center = container.NewStack(d.library)
	d.status.Truncation = fyne.TextTruncateEllipsis
	d.status.Wrapping = fyne.TextWrapOff
	closePane := flatButton("Close", d.s.closePane)
	d.body = container.NewBorder(container.NewBorder(nil, nil, nil, closePane, container.NewHScroll(nav)), d.status, nil, nil, d.center)
}

func (d *scriptsDialog) showTab(tab string) {
	d.tab = tab
	for name, b := range d.tabs {
		b.Importance = widget.LowImportance
		if tab == name {
			b.Importance = widget.HighImportance
		}
		b.Refresh()
	}
	d.status.SetText("")
	var content fyne.CanvasObject
	switch tab {
	case "Editor":
		content = d.editPane
		d.syncEditor()
	case "Events":
		content = d.eventPane
		d.selected = -1
		d.detail.SetText("")
		d.events.UnselectAll()
		d.events.Refresh()
		if len(d.s.scripting.events) > 0 {
			d.events.Select(len(d.s.scripting.events) - 1)
			d.events.ScrollToBottom()
		} else {
			d.detail.SetText("No callbacks recorded yet.")
		}
	case "Settings":
		d.buildSettings()
		content = container.NewVScroll(d.settings)
	default:
		d.hideCode()
		d.refresh()
		content = d.library
	}
	d.center.Objects = []fyne.CanvasObject{content}
	d.center.Refresh()
	if tab == "Editor" && !d.editor.Disabled() {
		d.s.w.Canvas().Focus(d.editor)
	}
}

// All Lua execution, validation and network access uses the script worker.
func (s *workspace) scriptJob(work func() func()) {
	sc := &s.scripting
	if sc.busy {
		s.scriptMessage("Scripts are busy. Try again shortly.", true)
		return
	}
	sc.rows = s.scriptRows()
	sc.busy = true
	select {
	case sc.in <- func() {
		done := work()
		fyne.Do(func() {
			sc.busy = false
			if s.closed {
				return
			}
			done()
			s.refreshScriptContext()
			s.refreshScriptsDialog()
		})
	}:
		s.refreshScriptsDialog()
		s.scriptMessage("Working…", false)
	default:
		sc.busy = false
		s.scriptMessage("Script queue full", true)
	}
}

func (s *workspace) editScript(name string) {
	sc := &s.scripting
	if sc.draft != sc.source.Text {
		if d := sc.dialog; d != nil {
			d.showTab("Editor")
			if name != sc.source.Name {
				d.status.SetText("Apply or revert " + sc.source.Name + " first.")
			}
		}
		return
	}
	s.scriptJob(func() func() {
		src, err := sc.mgr.LocalSource(name)
		return func() {
			if err != nil {
				s.scriptMessage(err.Error(), true)
				return
			}
			if src.Truncated {
				s.scriptMessage("The file is too large to edit.", true)
				return
			}
			sc.source, sc.draft = src, src.Text
			if d := sc.dialog; d != nil {
				d.showTab("Editor")
			}
		}
	})
}

func (d *scriptsDialog) buildEditor() {
	sc := &d.s.scripting
	d.filename = widget.NewLabel("")
	d.filename.Truncation = fyne.TextTruncateEllipsis
	d.editor = widget.NewMultiLineEntry()
	d.editor.TextStyle.Monospace = true
	d.editor.Wrapping = fyne.TextWrapOff
	d.editor.OnChanged = func(text string) {
		sc.draft = text
		d.editorTitle()
	}
	revert := widget.NewButton("Revert", func() { d.editor.SetText(sc.source.Text) })
	d.previous = widget.NewButton("Previous", func() {
		if sc.previous != nil && sc.previous.Name == sc.source.Name {
			d.editor.SetText(sc.previous.Text)
		}
	})
	apply := widget.NewButton("Apply & reload", d.s.applyDraft)
	apply.Importance = widget.HighImportance
	trial := widget.NewButton("Try event", d.tryEvent)
	controls := container.NewHBox(apply, trial, revert, d.previous)
	d.editPane = container.NewBorder(d.filename, container.NewHScroll(controls), nil, nil, d.editor)
}
func (d *scriptsDialog) editorTitle() {
	sc := &d.s.scripting
	if sc.source.Name == "" {
		d.filename.SetText("Choose an installed script under Local and select Edit.")
		return
	}
	state := "Saved"
	if sc.source.Text != sc.draft {
		state = "Modified"
	}
	d.filename.SetText(state + " · " + sc.source.Name + " · " + sc.source.Path)
}
func (d *scriptsDialog) syncEditor() {
	sc := &d.s.scripting
	if sc.source.Name == "" {
		d.editor.Disable()
	} else {
		d.editor.Enable()
	}
	if d.editor.Text != sc.draft {
		d.editor.SetText(sc.draft)
	}
	d.editorTitle()
	if sc.previous != nil && sc.previous.Name == sc.source.Name {
		d.previous.Enable()
	} else {
		d.previous.Disable()
	}
}
func (s *workspace) applyDraft() {
	sc := &s.scripting
	old, text := sc.source, sc.draft
	if old.Name == "" {
		return
	}
	s.scriptJob(func() func() {
		err := sc.mgr.ApplyEdit(old, text)
		return func() {
			var approval *script.ApprovalError
			if errors.As(err, &approval) {
				s.scriptApproval(approval.Header, func() {
					if sc.source == old && sc.draft == text {
						s.applyDraft()
					} else {
						s.scriptMessage("Draft changed. Apply again to review.", true)
					}
				})
				return
			}
			s.recordScript(old.Name, "apply", "", err)
			if err != nil {
				s.scriptMessage(err.Error(), true)
				return
			}
			sc.previous = &old
			sc.source.Text = text
			if d := sc.dialog; d != nil {
				d.syncEditor()
			}
			s.scriptMessage(old.Name+" reloaded", false)
		}
	})
}
func (d *scriptsDialog) tryEvent() {
	sc := &d.s.scripting
	if sc.source.Name == "" {
		return
	}
	events := widget.NewSelect([]string{"reconnected", "reconnecting", "history_restored", "netsplit", "away_changed", "layout_changed", "shutdown", "message", "input", "join", "part", "quit", "buffer", "connect", "disconnect"}, nil)
	events.SetSelectedIndex(0)
	popup := dialog.NewCustomConfirm("Try draft", "Run sample", "Cancel", container.NewVBox(widget.NewLabel("Temporary storage · no permissions or live sends"), events), func(ok bool) {
		if !ok {
			return
		}
		event, name, text := events.Selected, sc.source.Name, sc.draft
		d.s.scriptJob(func() func() {
			result, err := script.TryEvent(text, event)
			return func() {
				d.s.recordScript(name, "trial "+event, result, err)
				if err != nil {
					result = err.Error()
				}
				d.s.scriptMessage("Trial · "+event+" · "+result, err != nil)
			}
		})
	}, d.s.w)
	popup.Show()
}

func (s *workspace) reviewInstall(name string, update bool) {
	sc := &s.scripting
	s.scriptJob(func() func() {
		plan, err := sc.mgr.InstallPlan(name)
		return func() {
			if err != nil {
				s.scriptMessage(err.Error(), true)
				return
			}
			var lines []string
			for _, e := range plan {
				lines = append(lines, scripthost.Clean(e.Name+" "+e.Version+"  "+strings.Join(e.Permissions, ", ")))
			}
			text := "Install in this order. New scripts stay off.\n\n" + strings.Join(lines, "\n")
			if update {
				text += "\n\nReplace " + name + " and reload it if running."
			}
			label := widget.NewLabel(text)
			label.Wrapping = fyne.TextWrapWord
			var popup dialog.Dialog
			cancel := widget.NewButton("Cancel", func() { popup.Hide(); s.scriptMessage("Installation canceled", false) })
			confirm := widget.NewButton("Confirm", func() {
				popup.Hide()
				s.scriptJob(func() func() {
					note, err := sc.mgr.InstallReviewed(sc.done, plan, update)
					return func() {
						if err == nil && sc.dialog != nil {
							sc.cursor = name
							sc.dialog.showTab("Local")
						}
						verb := "install"
						if update {
							verb = "update"
						}
						s.finishScriptCommand(verb, name, "/script reload "+name, note, err)
					}
				})
			})
			popup = dialog.NewCustomWithoutButtons("Review installation", container.NewBorder(nil, container.NewHBox(cancel, confirm), nil, nil, container.NewVScroll(label)), s.w)
			popup.Resize(fyne.NewSize(440, 280))
			popup.Show()
			s.w.Canvas().Focus(cancel)
		}
	})
}

func (s *workspace) traceScript(name, event string, err error) {
	fyne.Do(func() {
		if !s.closed {
			s.recordScript(name, event, "", err)
		}
	})
}
func (s *workspace) recordScript(name, event, result string, err error) {
	sc := &s.scripting
	if err != nil {
		event = "! " + event
		result = err.Error()
	}
	if result == "" {
		result = "Completed"
	}
	detail := []rune(scripthost.Clean(result))
	record := scriptRecord{name, fmt.Sprintf("%s   %s   %s", time.Now().Format("15:04:05"), name, event), string(detail[:min(len(detail), 4096)])}
	full := len(sc.events) == 200
	if full {
		sc.events = sc.events[1:]
	}
	sc.events = append(sc.events, record)
	if d := sc.dialog; d != nil && d.tab == "Events" {
		follow := d.selected < 0 || d.selected >= len(sc.events)-2
		d.events.Refresh()
		if follow {
			d.events.UnselectAll()
			d.events.Select(len(sc.events) - 1)
			d.events.ScrollToBottom()
		} else if full {
			d.events.Select(max(0, d.selected-1))
		}
	}
}
func (d *scriptsDialog) buildEvents() {
	sc := &d.s.scripting
	d.detail = widget.NewLabel("")
	d.detail.Wrapping = fyne.TextWrapWord
	d.events = widget.NewList(func() int { return len(sc.events) }, func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.Truncation = fyne.TextTruncateEllipsis
		return l
	}, func(i int, o fyne.CanvasObject) {
		if i < len(sc.events) {
			o.(*widget.Label).SetText(sc.events[i].title)
		}
	})
	d.events.OnSelected = func(i int) {
		if i >= 0 && i < len(sc.events) {
			d.selected = i
			d.detail.SetText(sc.events[i].detail)
		}
	}
	clear := widget.NewButton("Clear log", func() { sc.events = nil; d.showTab("Events") })
	edit := widget.NewButton("Open source", func() {
		if d.selected >= 0 && d.selected < len(sc.events) {
			if name := sc.events[d.selected].name; name != "" {
				d.s.editScript(name)
			}
		}
	})
	details := container.NewVScroll(d.detail)
	details.SetMinSize(fyne.NewSize(0, 82))
	d.eventPane = container.NewBorder(nil, container.NewVBox(details, container.NewHBox(edit, clear)), nil, nil, d.events)
}

func (d *scriptsDialog) buildSettings() {
	sc := &d.s.scripting
	d.settings.RemoveAll()
	check := widget.NewCheck("Show Lua status items", nil)
	check.SetChecked(!sc.hidden)
	check.OnChanged = func(on bool) { sc.hidden = !on; d.saveSettings() }
	d.settings.Add(check)
	add := func(id, label string) {
		pick := widget.NewSelect([]string{"Off", "F7", "F8", "F9"}, nil)
		pick.SetSelected("Off")
		if key := sc.keys[id]; key != "" && key != "off" {
			pick.SetSelected(key)
		}
		pick.OnChanged = func(key string) {
			if sc.keys == nil {
				sc.keys = map[string]string{}
			}
			if key == "Off" {
				key = "off"
			} else {
				for other, val := range sc.keys {
					if key == val {
						delete(sc.keys, other)
					}
				}
			}
			sc.keys[id] = key
			d.saveSettings()
			d.buildSettings()
		}
		d.settings.Add(container.NewBorder(nil, nil, nil, pick, widget.NewLabel(label)))
	}
	add("events", "Open Events")
	for _, c := range sc.mgr.Commands() {
		add(c.Script+" "+c.Name, c.Script+"   "+c.Name)
	}
}
func (d *scriptsDialog) saveSettings() {
	sc := &d.s.scripting
	if err := core.UpdateConfig(func(c *core.Config) error { c.ScriptKeys = sc.keys; c.HideScriptStatus = sc.hidden; return nil }); err != nil {
		d.status.SetText(err.Error())
	}
	d.s.refreshScriptStatus()
	if v := d.s.scriptView(); v != nil {
		v.installShortcuts()
	}
}
func (v *view) installScriptKeys() {
	s := v.workspace
	if s == nil || s.scripting.mgr == nil {
		return
	}
	for id, key := range s.scripting.keys {
		if key != "F7" && key != "F8" && key != "F9" {
			continue
		}
		shortcut := desktopShortcut(keybind.Stroke{Key: key})
		if v.shortcutHandlers[shortcut.ShortcutName()] != nil {
			continue
		}
		fn := func() {
			if id == "events" {
				s.scriptCommand("/script events")
			} else if owner, cmd, ok := strings.Cut(id, " "); ok {
				s.runOwned(owner, cmd)
			}
		}
		v.boundShortcuts = append(v.boundShortcuts, shortcut)
		v.shortcutHandlers[shortcut.ShortcutName()] = fn
		v.w.Canvas().AddShortcut(shortcut, func(fyne.Shortcut) { fn() })
	}
}

func (s *workspace) runOwned(owner, command string) {
	sc := &s.scripting
	if info, ok := sc.mgr.Command(command); !ok || info.Script != owner {
		return
	}
	ctx := script.CommandContext{}
	if v := s.scriptView(); v != nil && s.pane == "" {
		ctx.Network = v.profile.Name
		ctx.Buffer = v.target
	}
	select {
	case sc.in <- func() {
		if err := sc.mgr.RunOwnedCommand(owner, command, "", ctx); err != nil {
			fyne.Do(func() { s.scriptMessage(err.Error(), true) })
		}
	}:
	default:
		s.scriptMessage("Script queue full", true)
	}
}
func (s *workspace) refreshScriptStatus() {
	sc := &s.scripting
	if sc.mgr == nil || s.closed {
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
	for _, n := range s.networks {
		b := n.view.scriptButton
		if len(text) == 0 {
			b.Hide()
		} else {
			b.SetText(string(text))
			b.Show()
		}
	}
}
func (h scriptHost) StatusChanged() { fyne.Do(h.s.refreshScriptStatus) }
func (h scriptHost) WindowButton(owner, title, label, cmd string) {
	fyne.Do(func() {
		if w := h.s.windowByKey(windowKey(owner, title)); w != nil {
			w.action, w.command = scripthost.Clean(label), cmd
			if w.host != nil {
				w.host.paintPaneHeader(windowPrefix + w.key)
			}
		}
	})
}
