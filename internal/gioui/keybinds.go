//go:build cgo && !ci

package gioui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"gioui.org/io/key"

	"github.com/rnocx/irkki/internal/keybind"
)

// Key bindings are the ones in internal/keybind, with the user's changes from
// desktop-keybindings.json in the config folder. The window answers to the
// bindings of every action below; /keybinds edits them.

func keybindingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "irkki", "desktop-keybindings.json"), nil
}

// loadKeybindings reads the saved bindings, falling back to the defaults (and
// saying so) when the file is not valid.
func (a *App) loadKeybindings() {
	a.keys = keybind.Defaults(false)
	path, err := keybindingsPath()
	if err != nil {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	keys, err := keybind.Decode(data, false)
	if err != nil {
		a.setFlash("Invalid key bindings; defaults restored: " + err.Error())
		return
	}
	a.keys = keys
}

func (a *App) saveKeybindings(keys keybind.Bindings) error {
	data, err := jsonIndent(keys)
	if err != nil {
		return err
	}
	if !a.mgr.Persist {
		return nil
	}
	path, err := keybindingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// keyAction is what a named binding does.
func (a *App) keyActions() map[string]func(*App) {
	actions := map[string]func(*App){
		"switcher":    func(a *App) { a.openSwitcher() },
		"search":      func(a *App) { a.openSearch(false, "") },
		"unread":      func(a *App) { a.nextUnread(false) },
		"buffers":     func(a *App) { a.showBuffers = !a.showBuffers },
		"nicks":       func(a *App) { a.showNicks = !a.showNicks },
		"previous":    func(a *App) { a.step(-1) },
		"next":        func(a *App) { a.step(1) },
		"mentions":    func(a *App) { a.selectBuffer(nil, "") },
		"last":        func(a *App) { a.jumpLast() },
		"connections": func(a *App) { a.openConnect("") },
		"settings":    func(a *App) { a.openSettings("") },
		"close":       func(a *App) { a.closeBuffer() },
		"switch_target": func(a *App) {
			before := a.typing.n
			a.switchTarget()
			a.typing.switched = a.typing.n != before
		},
	}
	for i := 1; i <= 9; i++ {
		i := i
		actions[fmt.Sprintf("buffer_%d", i)] = func(a *App) {
			if refs := a.allBuffers(); i-1 < len(refs) {
				a.selectBuffer(refs[i-1].net, refs[i-1].name)
			}
		}
	}
	return actions
}

// strokeKey turns a parsed binding into the key and modifiers Gio reports.
func strokeKey(s keybind.Stroke) (key.Name, key.Modifiers) {
	var mods key.Modifiers
	if s.Ctrl {
		mods |= key.ModCtrl
	}
	if s.Alt {
		mods |= key.ModAlt
	}
	if s.Shift {
		mods |= key.ModShift
	}
	if s.Super {
		if runtime.GOOS == "darwin" {
			mods |= key.ModCommand
		} else {
			mods |= key.ModSuper
		}
	}
	names := map[string]key.Name{
		"UP": key.NameUpArrow, "DOWN": key.NameDownArrow, "LEFT": key.NameLeftArrow, "RIGHT": key.NameRightArrow,
		"HOME": key.NameHome, "END": key.NameEnd, "PAGEUP": key.NamePageUp, "PAGEDOWN": key.NamePageDown,
		"SPACE": key.NameSpace, "TAB": key.NameTab, "ENTER": key.NameReturn, "ESCAPE": key.NameEscape,
	}
	if n, ok := names[s.Key]; ok {
		return n, mods
	}
	return key.Name(s.Key), mods
}

// boundShortcuts lists the configured bindings as shortcuts.
func (a *App) boundShortcuts() []shortcut {
	actions := a.keyActions()
	var out []shortcut
	for _, name := range a.keys.Names() {
		run, ok := actions[name]
		if !ok {
			continue
		}
		for _, text := range a.keys[name] {
			st, err := keybind.Parse(text)
			if err != nil {
				continue
			}
			k, mods := strokeKey(st)
			out = append(out, shortcut{k, mods, run})
		}
	}
	return out
}

// keyLabels name the actions in the editor.
var keyLabels = map[string]string{
	"switcher": "Switch buffer", "search": "Find in buffer", "unread": "Next unread", "buffers": "Show or hide buffers",
	"nicks": "Show or hide nicklist", "previous": "Previous buffer", "next": "Next buffer", "last": "Back to the last buffer", "mentions": "Mentions view",
	"connections": "Connections", "settings": "Settings", "close": "Close buffer",
	"switch_target": "Irkki window: type to the next host",
}

func keyLabel(name string) string {
	if l, ok := keyLabels[name]; ok {
		return l
	}
	if n, ok := strings.CutPrefix(name, "buffer_"); ok {
		return "Go to buffer " + n
	}
	return name
}

// openKeybindings shows the shortcut editor.
func (a *App) openKeybindings() {
	names := orderedKeyNames(keybind.Defaults(false).Names())
	rows := make([]*dlgRow, len(names))
	for i, name := range names {
		rows[i] = textRow(keyLabel(name), "", false, strings.Join(a.keys[name], ", "))
	}
	hint := "Use Ctrl+P, Super+P, Alt+N or F2."
	if runtime.GOOS == "darwin" {
		hint = "Use Cmd+P, Ctrl+P, Option+N or F2."
	}
	d := &dialogState{title: "Keyboard shortcuts", width: 680, scrollRows: true, rows: rows}
	d.paras = []string{hint + " Separate alternatives with commas; leave a field blank to turn an action off. Tab, Enter and the copy, paste and editing keys stay as they are."}
	d.actions = []*dlgAction{
		{label: "Cancel", run: a.closeDialog},
		{label: "Restore defaults", run: func() {
			for i, name := range names {
				rows[i].ed.SetText(strings.Join(keybind.Defaults(false)[name], ", "))
			}
			d.err = ""
		}},
		{label: "Save", primary: true, run: func() {
			keys := keybind.Bindings{}
			for i, name := range names {
				keys[name] = keybind.Split(rows[i].ed.Text())
			}
			if err := keys.Validate(false); err != nil {
				d.err = err.Error()
				return
			}
			if err := a.saveKeybindings(keys); err != nil {
				d.err = err.Error()
				return
			}
			a.keys = keys
			a.closeDialog()
			a.setFlash("Keyboard shortcuts saved")
		}},
	}
	a.openDialog(d)
}

func jsonIndent(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }

// orderedKeyNames puts the actions in a sensible order: the named ones first,
// then the numbered buffer shortcuts.
func orderedKeyNames(all []string) []string {
	first := []string{"switcher", "search", "unread", "previous", "next", "last", "mentions", "buffers", "nicks", "connections", "settings", "close", "switch_target"}
	var out []string
	for _, n := range first {
		if slices.Contains(all, n) {
			out = append(out, n)
		}
	}
	for _, n := range all {
		if !slices.Contains(first, n) {
			out = append(out, n)
		}
	}
	return out
}
