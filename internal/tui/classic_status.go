package tui

import (
	"fmt"
	"strings"

	"github.com/rivo/tview"
)

const classicFields = "clock,destination,activity"

func (a *app) field(name string) bool {
	fields := a.visual.StatusFields
	if fields == "" {
		fields = classicFields
	}
	return strings.Contains(","+fields+",", ","+name+",")
}

func (a *app) statusText(where string) string {
	var parts []string
	add := func(key, value string) {
		if value != "" && (key == "destination" || a.field(key)) {
			parts = append(parts, tview.Escape(clean(value)))
		}
	}
	if !a.narrow(55) {
		add("clock", a.clock().Format("15:04"))
	}
	n := a.selected.n
	if n != nil && !isVirtual(a.selected) {
		add("nick", n.ownNick(a.selected.name))
	}
	add("destination", "["+where+"]")
	if a.channelSelected() {
		add("modes", n.state.Roster.ChannelFlags(a.selected.name))
		add("members", fmt.Sprintf("%d nicks", a.chrome.memberCount))
	}
	if n != nil && n.irc != nil {
		if d := n.irc.Latency(); d > 0 {
			add("latency", fmt.Sprintf("%dms", d.Milliseconds()))
		}
	}
	return strings.Join(parts, "  ")
}

func (a *app) statusDialog() {
	form := tview.NewForm()
	names := []string{"clock", "nick", "destination", "modes", "members", "latency", "activity"}
	presets := []string{classicFields, "destination,activity", strings.Join(names, ",")}
	boxes := make([]*tview.Checkbox, len(names))
	for i, name := range names {
		boxes[i] = tview.NewCheckbox().SetLabel(strings.ToUpper(name[:1]) + name[1:] + " ").SetChecked(name == "destination" || a.field(name))
		boxes[i].SetDisabled(name == "destination")
	}
	current := 3
	for i, p := range presets {
		if a.visual.StatusFields == p || i == 0 && a.visual.StatusFields == "" {
			current = i
		}
	}
	selector := tview.NewDropDown().SetLabel("Preset ").SetOptions([]string{"Classic", "Minimal", "Detailed", "Custom"}, nil).SetCurrentOption(current)
	form.AddFormItem(selector)
	for _, box := range boxes {
		form.AddFormItem(box)
	}
	applying := false
	selector.SetSelectedFunc(func(_ string, index int) {
		if index >= len(presets) || index < 0 {
			return
		}
		applying = true
		for i, name := range names {
			boxes[i].SetChecked(strings.Contains(presets[index], name))
		}
		applying = false
	})
	for _, box := range boxes {
		box.SetChangedFunc(func(bool) {
			if !applying {
				selector.SetCurrentOption(3)
			}
		})
	}
	form.AddButton("Save", func() {
		var fields []string
		for i, name := range names {
			if boxes[i].IsChecked() {
				fields = append(fields, name)
			}
		}
		a.visual.StatusFields = strings.Join(fields, ",")
		a.saveVisual()
		a.dismiss()
		a.render()
	}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("Classic status bar", form)
}
