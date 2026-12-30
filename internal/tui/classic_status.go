package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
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

// statusFields returns the visible fields in order. Channel modes go in
// parentheses after the buffer name, as in irssi.
func (a *app) statusFields(where string) []string {
	var parts []string
	add := func(key, value string) {
		if value != "" && (key == "destination" || a.field(key)) {
			parts = append(parts, clean(value))
		}
	}
	add("clock", a.statusClock())
	n := a.selected.n
	if n != nil && !isVirtual(a.selected) {
		add("nick", n.ownNick(a.selected.name))
	}
	if a.channelSelected() && a.field("modes") {
		if modes := n.state.Roster.ChannelFlags(a.selected.name); modes != "" {
			where += "(" + modes + ")"
		}
	}
	add("destination", where)
	if isHelp(a.selected) {
		parts = append(parts, a.helpHints()...)
	}
	if a.channelSelected() {
		add("members", fmt.Sprintf("%d nicks", a.chrome.memberCount))
	}
	if n != nil && n.irc != nil {
		if d := n.irc.Latency(); d > 0 {
			add("latency", fmt.Sprintf("%dms", d.Milliseconds()))
		}
	}
	return parts
}

// statusClock is the time on the status bar, or nothing when it is hidden.
func (a *app) statusClock() string {
	if a.narrow(55) || !a.field("clock") {
		return ""
	}
	return a.clock().Format("15:04")
}

const backToLive = "↓ Back to live"

// drawStatusItem prints tagged text inside accent-colored brackets, using at
// most width columns, and returns how many it used.
func (a *app) drawStatusItem(screen tcell.Screen, x, y, width int, text string, color tcell.Color) int {
	textW := min(cellWidth(text), width-2)
	if textW <= 0 {
		return 0
	}
	accent := a.accentColor()
	tview.Print(screen, "[", x, y, 1, tview.AlignLeft, accent)
	tview.Print(screen, text, x+1, y, textW, tview.AlignLeft, color)
	tview.Print(screen, "]", x+1+textW, y, 1, tview.AlignLeft, accent)
	return textW + 2
}

// newStatusBar is the Classic status bar. Fields and activity run from the left
// as in irssi, with any typing notice or message after them. Counters and
// scrollback controls sit on the right.
func (a *app) newStatusBar() *tview.Box {
	b := tview.NewBox()
	b.SetDrawFunc(func(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
		a.fillBar(screen, x, y, w)
		a.chrome.hits = nil
		avail := max(0, w-2)
		text := tc(a.palette.Foreground)

		// placed moves the hits a text builder measured from its own start to
		// where that text is drawn, and trims them to the visible part.
		placed := func(start, width int) {
			for i := range a.chrome.hits {
				hit := &a.chrome.hits[i]
				hit.start += start
				hit.end = min(start+width, hit.end+start)
			}
		}

		var activity string
		if i := a.transcript().position(a.chrome.cursor); i >= 0 {
			if controls := a.scrollActions(i); avail >= 16 {
				width := min(cellWidth(controls)+2, avail-5)
				start := x + 1 + avail - width
				a.drawStatusItem(screen, start, y, width, controls, a.accentColor())
				placed(start+1, width-2)
				avail -= width + 1
			} else {
				a.chrome.hits = nil
			}
		} else if a.transcript() != nil && a.chatSelection == nil && a.view(a.selected).Hold {
			if avail >= 16 {
				width := min(cellWidth(backToLive)+2, avail-5)
				start := x + 1 + avail - width
				a.drawStatusItem(screen, start, y, width, backToLive, a.accentColor())
				a.addHit(start+1, backToLive, a.live)
				avail -= width + 1
			}
		} else if a.field("activity") && avail >= 16 {
			activity = a.activityText()
		}

		// Activity keeps its place on the left, so set its columns aside before
		// the right-hand items take what is left.
		fields, infoW := a.infoFields(), -1
		for _, field := range fields {
			infoW += cellWidth(tview.Escape(field)) + 3
		}
		activityW, shift := 0, 0
		if activity != "" {
			activityW = min(cellWidth(activity)+2, max(avail/2, avail-infoW-1))
			avail -= activityW + 1
			shift = activityW + 1
		}
		activityHits := a.chrome.hits
		a.chrome.hits = nil

		// A notice outranks the online count and script items, which only take
		// space it does not need.
		extra := a.statusFollow()
		wanted := infoW
		if extra != "" {
			wanted += 1 + cellWidth(extra)
		}
		if a.chrome.cursor == "" {
			avail = a.drawStatusCounters(screen, x+shift, y, avail, wanted)
		}
		counterHits := a.chrome.hits
		a.chrome.hits = activityHits

		// On a crowded bar the fields shrink just enough to show the start of a
		// notice, and never below half of the space that is left.
		if extra != "" {
			const start = 16
			infoW = min(infoW, max(avail/2, avail-1-min(cellWidth(extra), start)))
		}
		infoW = min(infoW, avail)
		pos := x + 1
		for i, field := range fields {
			used := a.drawStatusItem(screen, pos, y, x+1+infoW-pos, tview.Escape(field), text)
			if used == 0 {
				break
			}
			if i == 0 && a.statusClock() != "" {
				counterHits = append(counterHits, barHit{pos, pos + used, a.statusDialog})
			}
			pos += used + 1
		}
		if activityW > 0 {
			a.drawStatusItem(screen, pos, y, activityW, activity, text)
			placed(pos+1, activityW-2)
			pos += activityW + 1
		}
		a.chrome.hits = append(a.chrome.hits, counterHits...)

		if extra != "" {
			if room := x + 1 + avail + shift - pos; room > 0 {
				tview.Print(screen, extra, pos, y, room, tview.AlignLeft, text)
			}
		}
		return x, y, w, h
	})
	return b
}

// drawStatusCounters fills the right side of the status bar from the edge
// inward and returns the width that remains. Optional items are skipped when
// they would cut into the left columns reserved for the fields and any notice.
func (a *app) drawStatusCounters(screen tcell.Screen, x, y, avail, left int) int {
	draw := func(label string, color tcell.Color, run func()) {
		width := cellWidth(label) + 2
		start := x + 1 + avail - width
		a.drawStatusItem(screen, start, y, width, label, color)
		a.addHit(start+1, label, run)
		avail -= width + 1
	}
	if avail >= 20 {
		if a.visual.CatchUp || len(a.chrome.saved) > 0 {
			draw("★ "+strconv.Itoa(len(a.chrome.saved)), a.rankColor(3), func() { a.showPanel(panelSaved, "") })
		}
		if a.visual.CatchUp {
			count := 0
			for _, s := range a.jumpList() {
				if a.catchUpIncludes(s) && a.badgeShown(s.n, s.n.state.Buffer(s.name)) {
					count++
				}
			}
			label := "Catch up " + strconv.Itoa(count)
			if avail < left+cellWidth(label)+3 {
				label = "New " + strconv.Itoa(count)
			}
			draw(label, a.rankColor(3), func() { a.showPanel(panelUnread, "") })
		}
	}
	if len(a.networks) > 0 {
		online := 0
		for _, n := range a.networks {
			if n.status == "connected" {
				online++
			}
		}
		label := fmt.Sprintf("%d/%d online", online, len(a.networks))
		if avail >= left+cellWidth(label)+3 {
			draw(label, a.accentColor(), a.networkStatus)
		}
	}
	if a.scripts != nil {
		avail = a.drawScriptStatus(screen, x, y, avail, left)
	}
	return avail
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
