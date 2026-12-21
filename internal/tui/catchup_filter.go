package tui

import (
	"slices"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
)

const (
	catchOnly    = "only"
	catchExclude = "exclude"
)

// Use the backend buffer name, not the short label shared by channels
// on different servers behind a relay.
func (s selection) matchesCatchChannel(ch core.CatchUpChannel) bool {
	return ch.Profile == s.n.profile.ID && s.n.state.Roster.Same(ch.Buffer, s.name)
}

// Both the status count and the two activity tabs use this predicate.
// Only selected is deliberately empty until a channel has been checked.
func (a *app) catchUpIncludes(s selection) bool {
	if s.n == nil || isVirtual(s) || s.n.profile.Backend == "weechat" && isFSetBuffer(s.name) {
		return false
	}
	switch a.visual.CatchUpMode {
	case catchOnly, catchExclude:
		selected := s.isChannel() && slices.ContainsFunc(a.visual.CatchUpChannels, s.matchesCatchChannel)
		return selected == (a.visual.CatchUpMode == catchOnly)
	default:
		return true
	}
}

func (a *app) catchUpFilterDialog() {
	form := tview.NewForm()
	modes := []string{"", catchOnly, catchExclude}
	mode := tview.NewDropDown().SetLabel("Show ").SetOptions([]string{"All buffers", "Only selected", "Exclude selected"}, nil).
		SetCurrentOption(max(0, slices.Index(modes, a.visual.CatchUpMode)))
	form.AddFormItem(mode)

	type option struct {
		channel core.CatchUpChannel
		box     *tview.Checkbox
	}
	var options []option
	add := func(channel core.CatchUpChannel, label string, checked bool) {
		text := tview.Escape(clean(label))
		box := tview.NewCheckbox().SetCheckedString("✓ " + text).SetUncheckedString("· " + text).SetChecked(checked)
		options = append(options, option{channel, box})
		form.AddFormItem(box)
	}
	// Keep selections editable even if the network is offline or the user
	// has temporarily parted a channel.
	remaining := slices.Clone(a.visual.CatchUpChannels)
	for _, s := range a.jumpList() {
		if isVirtual(s) || !s.isChannel() {
			continue
		}
		checked := slices.ContainsFunc(remaining, s.matchesCatchChannel)
		if checked {
			remaining = slices.DeleteFunc(remaining, s.matchesCatchChannel)
		}
		add(core.CatchUpChannel{Profile: s.n.profile.ID, Buffer: s.name}, a.mentionSource(s.n, s.name), checked)
	}
	for _, ch := range remaining {
		add(ch, ch.Profile+" / "+ch.Buffer+" (closed)", true)
	}
	if len(options) > 8 {
		form.SetItemPadding(0)
	}
	if len(options) == 0 {
		form.AddTextView("", "Join a channel to add it here.", 0, 1, false, false)
	}
	form.AddButton("Save", func() {
		i, _ := mode.GetCurrentOption()
		a.visual.CatchUpMode = modes[i]
		var channels []core.CatchUpChannel
		for _, o := range options {
			if o.box.IsChecked() {
				channels = append(channels, o.channel)
			}
		}
		a.visual.CatchUpChannels = channels
		a.saveVisual()
		a.dismiss()
		a.render()
	}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("Catch up channels", form)
}
