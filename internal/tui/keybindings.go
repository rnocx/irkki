package tui

import (
	"encoding/json"
	"github.com/rnocx/irkki/internal/keybind"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func terminalStroke(e *tcell.EventKey) keybind.Stroke {
	s := keybind.Stroke{
		Ctrl:  e.Modifiers()&tcell.ModCtrl != 0,
		Alt:   e.Modifiers()&tcell.ModAlt != 0,
		Shift: e.Modifiers()&tcell.ModShift != 0,
		Super: e.Modifiers()&tcell.ModMeta != 0,
	}
	if e.Key() == tcell.KeyCtrlSpace {
		s.Ctrl = true
		s.Key = "SPACE"
		return s
	}
	if e.Key() >= tcell.KeyCtrlA && e.Key() <= tcell.KeyCtrlZ {
		s.Ctrl = true
		s.Key = string(rune('A' + e.Key() - tcell.KeyCtrlA))
		return s
	}
	if e.Key() == tcell.KeyRune {
		s.Key = strings.ToUpper(string(e.Rune()))
		if e.Rune() == ' ' {
			s.Key = "SPACE"
		}
		return s
	}
	for i := 0; i < 12; i++ {
		if e.Key() == tcell.KeyF1+tcell.Key(i) {
			s.Key = "F" + string(rune('1'+i))
			if i >= 9 {
				s.Key = []string{"F10", "F11", "F12"}[i-9]
			}
			return s
		}
	}
	s.Key = map[tcell.Key]string{tcell.KeyUp: "UP", tcell.KeyDown: "DOWN", tcell.KeyLeft: "LEFT", tcell.KeyRight: "RIGHT", tcell.KeyHome: "HOME", tcell.KeyEnd: "END", tcell.KeyPgUp: "PAGEUP", tcell.KeyPgDn: "PAGEDOWN"}[e.Key()]
	return s
}
func keybindingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "irkki", "terminal-keybindings.json"), err
}
func (a *app) loadKeybindings() {
	path, err := keybindingsPath()
	if err != nil {
		a.message(err.Error())
		return
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		a.message(err.Error())
		return
	}
	keys, err := keybind.Decode(data, true)
	if err != nil {
		a.message("Invalid keybindings; defaults restored: " + err.Error())
		return
	}
	a.keys = keys
}
func (a *app) keybindingDialog() {
	form := tview.NewForm().SetItemPadding(0)
	fields := map[string]*tview.InputField{}
	for _, name := range a.keys.Names() {
		field := tview.NewInputField().SetLabel(name + " ").SetText(strings.Join(a.keys[name], ", "))
		fields[name] = field
		form.AddFormItem(field)
	}
	hint := "Use Ctrl+P, Alt+N, F2; separate alternatives with commas. Blank disables an action. Editing keys remain native."
	if runtime.GOOS == "darwin" {
		hint = "Use Ctrl+P, Option+N, Cmd+P, F2; separate alternatives with commas. Blank disables an action. Editing keys remain native."
	}
	form.AddTextView("Status ", hint, 45, 3, false, false)
	status := form.GetFormItem(form.GetFormItemCount() - 1).(*tview.TextView)
	form.AddButton("Save", func() {
		keys := keybind.Bindings{}
		for name, field := range fields {
			keys[name] = keybind.Split(field.GetText())
		}
		if err := keys.Validate(true); err != nil {
			status.SetText(err.Error())
			return
		}
		if a.persist {
			path, err := keybindingsPath()
			if err == nil {
				err = os.MkdirAll(filepath.Dir(path), 0700)
			}
			if err == nil {
				data, _ := json.MarshalIndent(keys, "", "  ")
				err = os.WriteFile(path, data, 0600)
			}
			if err != nil {
				status.SetText(err.Error())
				return
			}
		}
		a.keys = keys
		a.dismiss()
		a.message("Keyboard shortcuts saved")
	}).AddButton("Defaults", func() {
		for name, keys := range keybind.Defaults(true) {
			fields[name].SetText(strings.Join(keys, ", "))
		}
	}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("Keyboard shortcuts", form)
}
