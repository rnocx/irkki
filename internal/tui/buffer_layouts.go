package tui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
)

// Resolve both halves before switching. Never substitute a similarly named
// channel on a different network, or implicitly rejoin a closed channel.
func (a *app) layoutTarget(profile, buffer string) selection {
	for _, s := range a.jumpList() {
		if !isVirtual(s) && s.n != nil && s.n.profile.ID == profile && s.n.state.Roster.Same(s.name, buffer) {
			return s
		}
	}
	return selection{}
}

func (a *app) storeLayouts(next []core.BufferLayout) error {
	if a.persist {
		if err := core.UpdateConfig(func(cfg *core.Config) error { cfg.BufferLayouts = next; return nil }); err != nil {
			return err
		}
	}
	a.bufferLayouts = next
	return nil
}

func (a *app) applyBufferLayout(main, other selection, horizontal, activeSecond bool, percent int) {
	// splitRatio is either the share of the first physical pane or, when
	// automatic enlargement is enabled, the share of the focused pane.
	a.splitSelection = other
	a.splitActive = !activeSecond
	if other.n != nil {
		a.splitHorizontal = horizontal
		a.splitRatio = 100 - percent
		if activeSecond && !a.visual.SplitActivePane {
			a.splitRatio = percent
		}
	}
	a.relayout()
	a.selectBuffer(main)
	a.reveal(main)
	a.emitLayout()
}

func (a *app) bufferLayoutDialog() {
	a.clearChatSelection()
	var targets []selection
	var labels []string
	for _, s := range a.jumpList() {
		if s.n != nil {
			if meta, _ := s.n.described(s.name); meta.Local["type"] == "server" {
				continue
			}
		}
		if s.n == nil || isVirtual(s) || s.name == "Server" || s.n.profile.Backend == "weechat" && isFSetBuffer(s.name) {
			continue
		}
		targets = append(targets, s)
		labels = append(labels, tview.Escape(clean(a.mentionSource(s.n, s.name))))
	}
	form := tview.NewForm()
	names := []string{"Current view"}
	for _, v := range a.bufferLayouts {
		names = append(names, tview.Escape(clean(v.Name)))
	}
	saved := tview.NewDropDown().SetLabel("Layout ").SetOptions(names, nil).SetCurrentOption(0)
	main := tview.NewDropDown().SetLabel("Active buffer ").SetOptions(labels, nil)
	other := tview.NewDropDown().SetLabel("Second pane ").SetOptions(append([]string{"No split"}, labels...), nil)
	axis := tview.NewDropDown().SetLabel("Arrange ").SetOptions([]string{"Stacked", "Side by side"}, nil)
	size := tview.NewInputField().SetLabel("Second pane % ").SetFieldWidth(4).SetAcceptanceFunc(tview.InputFieldInteger)
	name := tview.NewInputField().SetLabel("Save as ").SetFieldWidth(28)
	for _, item := range []tview.FormItem{saved, main, other, axis, size, name} {
		form.AddFormItem(item)
	}
	form.AddTextView("", "", 40, 2, false, false)
	note := form.GetFormItem(6).(*tview.TextView)
	warn := func(msg string) { note.SetText(tview.Escape(clean(msg))) }
	activeSecond := false
	load := func(_ string, i int) {
		if i < 0 {
			return
		}
		primary, secondary := a.selected, a.splitSelection
		horizontal, percent := true, 38
		activeSecond = secondary.n != nil && !a.splitActive
		name.SetText("")
		if secondary.n != nil {
			horizontal = a.splitHorizontal
			percent = 100 - a.splitRatio
			if activeSecond && !a.visual.SplitActivePane {
				percent = a.splitRatio
			}
		}
		missing := ""
		if i > 0 {
			v := a.bufferLayouts[i-1]
			primary = a.layoutTarget(v.Profile, v.Buffer)
			secondary = selection{}
			if primary.n == nil {
				missing = v.Buffer
			}
			if v.OtherBuffer != "" {
				secondary = a.layoutTarget(v.OtherProfile, v.OtherBuffer)
				if secondary.n == nil {
					missing = v.OtherBuffer
				}
			}
			horizontal, percent, activeSecond = v.Horizontal, v.OtherPercent, v.ActiveSecond
			name.SetText(v.Name)
		}
		main.SetCurrentOption(slices.Index(targets, primary))
		second := slices.Index(targets, secondary) + 1
		if secondary.n != nil && second == 0 || i > 0 && a.bufferLayouts[i-1].OtherBuffer != "" && secondary.n == nil {
			second = -1
		}
		other.SetCurrentOption(second)
		if horizontal {
			axis.SetCurrentOption(0)
		} else {
			axis.SetCurrentOption(1)
		}
		size.SetText(strconv.Itoa(percent))
		switch {
		case missing != "":
			warn("Open " + missing + " on its original network or choose another buffer.")
		case len(targets) == 0:
			warn("Open a channel or query first.")
		case second < 0:
			warn("Choose a second pane or No split.")
		default:
			warn("Apply for this session, or enter a name and Save.")
		}
	}
	saved.SetSelectedFunc(load)
	load("", 0)
	apply := func(save bool) {
		i, _ := main.GetCurrentOption()
		j, _ := other.GetCurrentOption()
		if i < 0 || j < 0 {
			warn("Choose both destinations or select No split.")
			return
		}
		primary := targets[i]
		var secondary selection
		percent := 38
		if j > 0 {
			secondary = targets[j-1]
			if primary == secondary {
				warn("Choose two different buffers.")
				return
			}
			var err error
			percent, err = strconv.Atoi(size.GetText())
			if err != nil || percent < 20 || percent > 80 {
				warn("Enter a second pane size from 20 to 80 percent.")
				return
			}
		}
		if a.layoutTarget(primary.n.profile.ID, primary.name) != primary || secondary.n != nil && a.layoutTarget(secondary.n.profile.ID, secondary.name) != secondary {
			warn("Buffer closed. Reopen the layout manager.")
			return
		}
		direction, _ := axis.GetCurrentOption()
		if save {
			title := strings.TrimSpace(name.GetText())
			if title == "" {
				warn("Enter a name in Save as.")
				return
			}
			v := core.BufferLayout{Name: title, Profile: primary.n.profile.ID, Buffer: primary.name, Horizontal: direction == 0, OtherPercent: percent, ActiveSecond: activeSecond && secondary.n != nil}
			if secondary.n != nil {
				v.OtherProfile = secondary.n.profile.ID
				v.OtherBuffer = secondary.name
			}
			next := slices.Clone(a.bufferLayouts)
			existing := slices.IndexFunc(next, func(l core.BufferLayout) bool { return strings.EqualFold(l.Name, title) })
			if existing >= 0 {
				chosen, _ := saved.GetCurrentOption()
				if chosen != existing+1 {
					warn("Select that layout to update it, or use a new name.")
					return
				}
				next[existing] = v
			} else {
				next = append(next, v)
			}
			if err := a.storeLayouts(next); err != nil {
				warn(err.Error())
				return
			}
		}
		a.dismiss()
		a.applyBufferLayout(primary, secondary, direction == 0, activeSecond, percent)
	}
	form.AddButton("Apply", func() { apply(false) }).AddButton("Save", func() { apply(true) })
	if len(a.bufferLayouts) > 0 {
		form.AddButton("Remove", func() {
			i, _ := saved.GetCurrentOption()
			if i <= 0 {
				warn("Select a saved layout to remove.")
				return
			}
			next := slices.Delete(slices.Clone(a.bufferLayouts), i-1, i)
			if err := a.storeLayouts(next); err != nil {
				warn(err.Error())
				return
			}
			a.dismiss()
			a.bufferLayoutDialog()
		})
	}
	form.AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("Buffer layouts", form)
}
