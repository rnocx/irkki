package ui

import (
	"encoding/json"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/keybind"
	"runtime"
	"strings"
)

func (v *view) configuredKeys() keybind.Bindings {
	keys, err := keybind.Decode([]byte(v.app.Preferences().String("keybindings")), false)
	if err != nil {
		return keybind.Defaults(false)
	}
	return keys
}
func desktopShortcut(s keybind.Stroke) *desktop.CustomShortcut {
	mod := fyne.KeyModifier(0)
	if s.Ctrl {
		mod |= fyne.KeyModifierControl
	}
	if s.Super {
		mod |= fyne.KeyModifierSuper
	}
	if s.Alt {
		mod |= fyne.KeyModifierAlt
	}
	if s.Shift {
		mod |= fyne.KeyModifierShift
	}
	key := fyne.KeyName(s.Key)
	if special, ok := map[string]fyne.KeyName{"SPACE": fyne.KeySpace, "UP": fyne.KeyUp, "DOWN": fyne.KeyDown, "LEFT": fyne.KeyLeft, "RIGHT": fyne.KeyRight, "HOME": fyne.KeyHome, "END": fyne.KeyEnd, "PAGEUP": fyne.KeyPageUp, "PAGEDOWN": fyne.KeyPageDown}[s.Key]; ok {
		key = special
	}
	return &desktop.CustomShortcut{KeyName: key, Modifier: mod}
}
func (v *view) bindingActions() map[string]func() {
	actions := map[string]func(){"switcher": v.quickSwitcher, "search": v.toggleSearch, "unread": v.nextUnread, "buffers": v.toggleBuffers, "nicks": v.toggleNicks, "previous": func() { v.cycleBuffer(-1) }, "next": func() { v.cycleBuffer(1) }, "mentions": v.showMentions, "connections": func() { v.showConnections(false) }, "settings": v.showSettings, "close": func() { v.closeBuffer(v.target) }}
	for i := 0; i < 9; i++ {
		i := i
		actions[fmt.Sprintf("buffer_%d", i+1)] = func() {
			if v.workspace != nil && v.workspace.unified {
				rows := v.workspace.entries()
				if i < len(rows) {
					rows[i].view.jumpBuffer(rows[i].buffer)
				}
				return
			}
			if i < len(v.visibleBuffers()) {
				v.jumpBuffer(v.visibleBuffers()[i])
			}
		}
	}
	return actions
}
func (v *view) keybindingPanel() (fyne.CanvasObject, func() error) {
	keys := v.configuredKeys()
	fields := map[string]*widget.Entry{}
	form := widget.NewForm()
	for _, name := range keys.Names() {
		field := widget.NewEntry()
		field.SetText(strings.Join(keys[name], ", "))
		fields[name] = field
		form.Append(name, field)
	}
	reset := flatButton("[restore defaults]", func() {
		for name, keys := range keybind.Defaults(false) {
			fields[name].SetText(strings.Join(keys, ", "))
		}
	})
	hint := "Use Ctrl+P, Super+P, Alt+N or F2.\nSeparate alternatives with commas; blank disables an action.\nTab, Enter, copy/paste and text-editing keys remain native."
	if runtime.GOOS == "darwin" {
		hint = "Use Cmd+P, Ctrl+P, Option+N or F2.\nSeparate alternatives with commas; blank disables an action.\nTab, Enter, copy/paste and text-editing keys remain native."
	}
	content := container.NewBorder(widget.NewLabel(hint), reset, nil, nil, container.NewVScroll(form))
	apply := func() error {
		keys := keybind.Bindings{}
		for name, field := range fields {
			keys[name] = keybind.Split(field.Text)
		}
		if err := keys.Validate(false); err != nil {
			return err
		}
		data, _ := json.Marshal(keys)
		v.app.Preferences().SetString("keybindings", string(data))
		v.installShortcuts()
		return nil
	}
	return content, apply
}
func (v *view) showKeybindings() {
	panel, save := v.keybindingPanel()
	var popup dialog.Dialog
	popup = dialog.NewCustom("Keyboard shortcuts", "Cancel", container.NewBorder(nil, flatButton("[save]", func() {
		if err := save(); err != nil {
			dialog.ShowError(err, v.w)
			return
		}
		popup.Hide()
	}), nil, nil, panel), v.w)
	popup.Resize(fyne.NewSize(680, 440))
	popup.Show()
}
