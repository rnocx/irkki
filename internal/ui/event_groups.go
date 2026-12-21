package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/rnocx/irkki/internal/core"
)

const (
	eventsGrouped    = "Grouped"
	eventsIndividual = "Individual"
	eventsHidden     = "Hidden"
)

var eventModes = []string{eventsGrouped, eventsIndividual, eventsHidden}

func (v *view) eventMode() string {
	if v.hideEvents {
		return eventsHidden
	}
	if v.individualEvents {
		return eventsIndividual
	}
	return eventsGrouped
}

// Hiding events temporarily with /events off preserves the preferred visible mode.
func (v *view) setEventMode(mode string) {
	hidden := mode == eventsHidden
	individual := mode == eventsIndividual || hidden && v.individualEvents
	prefs := v.app.Preferences()
	prefs.SetBool("hideEvents", hidden)
	prefs.SetBool("individualEvents", individual)
	apply := func(other *view) {
		other.hideEvents, other.individualEvents = hidden, individual
		if other.eventSelect.Selected != mode {
			other.eventSelect.SetSelected(mode)
		}
		follow := other.atBottom()
		other.renderLines()
		if follow {
			other.scroll.ScrollToBottom()
		}
	}
	if v.workspace == nil {
		apply(v)
		return
	}
	for _, n := range v.workspace.networks {
		apply(n.view)
	}
	if p := v.workspace.review; p != nil {
		p.refresh()
	}
}

func (v *view) initEventControls() {
	v.eventSelect = widget.NewSelect(eventModes, nil)
	v.eventSelect.SetSelected(v.eventMode())
	v.eventSelect.OnChanged = func(mode string) {
		if mode != v.eventMode() {
			v.setEventMode(mode)
		}
	}
	v.eventControls = container.NewHBox(widget.NewLabel("IRC events"), v.eventSelect)
	v.eventControls.Hide()
	v.allEvents = flatButton("Expand all", func() {
		v.changeGroups(0, !v.groupsOpen)
	})
	v.allEvents.Hide()
}

func (v *view) updateGroupButton(groups, expanded int) {
	v.hasGroups = groups > 0
	v.groupsOpen = groups > 0 && groups == expanded
	if !v.hasGroups || !v.channelHeader() {
		v.allEvents.Hide()
		return
	}
	label := "Expand all"
	if v.groupsOpen {
		label = "Collapse all"
	}
	if v.allEvents.Text != label {
		v.allEvents.SetText(label)
	}
	v.allEvents.Show()
	v.heading.Refresh()
}

// A group never crosses a transcript marker or conceals a highlight.
func (v *view) eventEnd(lines []chatLine, start int, recovered uint64) int {
	first := lines[start]
	end := start + 1
	if !first.Kind.Hideable() || first.Highlight {
		return end
	}
	for end < len(lines) {
		line := lines[end]
		if !line.Kind.Hideable() || line.Highlight || core.DayChanged(first.At, line.At) ||
			line.ID != 0 && (line.ID == v.divider || line.ID == recovered) {
			break
		}
		end++
	}
	return end
}

// id zero applies to the whole conversation. Other IDs can point anywhere
// in the group, including an individual search hit or bookmark.
func (v *view) changeGroups(id uint64, open bool) {
	if !v.hasGroups {
		return
	}
	lines := v.history[v.target]
	recovered := v.recoveredID(v.target)
	changed := false
	for i := 0; i < len(lines); {
		end := v.eventEnd(lines, i, recovered)
		if end-i >= 2 {
			for _, line := range lines[i:end] {
				if id == 0 || line.ID == id {
					if lines[i].groupOpen != open {
						lines[i].groupOpen = open
						changed = true
					}
					break
				}
			}
		}
		i = end
	}
	if changed {
		v.renderLines()
		v.heading.Refresh()
	}
}

func eventSummary(lines []chatLine) string {
	var counts [3]int
	for _, line := range lines {
		switch line.Kind {
		case core.EventJoin:
			counts[0]++
		case core.EventPart:
			counts[1]++
		case core.EventQuit:
			counts[2]++
		}
	}
	var parts []string
	for i, name := range []string{"join", "part", "quit"} {
		if counts[i] == 0 {
			continue
		}
		if counts[i] != 1 {
			name += "s"
		}
		parts = append(parts, fmt.Sprintf("%d %s", counts[i], name))
	}
	return strings.Join(parts, " · ")
}

func (v *view) groupRow(lines []chatLine, start int) fyne.CanvasObject {
	first := lines[0]
	b := flatButton(eventSummary(lines), func() { v.changeGroups(first.ID, !first.groupOpen) })
	b.Alignment = widget.ButtonAlignLeading
	if first.groupOpen {
		b.SetIcon(theme.MenuDropDownIcon())
	} else {
		b.SetIcon(theme.MenuExpandIcon())
		if start+len(lines) == len(v.history[v.target]) {
			v.foldedTail = b
			v.tailStart = start
		}
	}
	if !v.timestamps {
		return b
	}
	return container.NewBorder(nil, nil, textLabel(first.At.Format("15:04"), 13, muted, false), nil, b)
}
