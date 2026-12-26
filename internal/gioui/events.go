//go:build cgo && !ci

package gioui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/session"
)

// Grouped join, part and quit lines.
//
// A run of two or more of those lines folds into one summary row ("3 joins ·
// 1 part"). Clicking it opens the run, and the individual lines follow the
// summary. A run never crosses a chat line, a highlight, a day change or the
// "New messages" marker. Hidden (Settings, or /events off) drops the lines and
// Individual (/events individual) shows each one, like the Fyne client's three
// modes.

// eventGroup is one folded run: the entries it covers, by index in the buffer.
type eventGroup struct {
	members []int
	counts  [3]int // joins, parts, quits
}

func (g *eventGroup) key(b *core.Buffer) string { return rowKey(b.Entries[g.members[0]]) }

// summary says what is inside, like "2 joins · 1 quit".
func (g *eventGroup) summary() string {
	var parts []string
	for i, name := range []string{"join", "part", "quit"} {
		switch c := g.counts[i]; {
		case c == 1:
			parts = append(parts, "1 "+name)
		case c > 1:
			parts = append(parts, fmt.Sprintf("%d %ss", c, name))
		}
	}
	return strings.Join(parts, " · ")
}

// groupRuns folds the visible entries into groups. It returns the rows to
// draw, as entry indexes, and fills v.groups with the group that starts at an
// index. A group that is closed keeps only its first entry as a row, which
// draws as the summary alone.
func (a *App) groupRuns(v *bufView, b *core.Buffer, visible []int) []int {
	v.groups = map[int]*eventGroup{}
	out := make([]int, 0, len(visible))
	i := 0
	for i < len(visible) {
		first := b.Entries[visible[i]]
		end := i + 1
		if first.Kind.Hideable() && !first.Highlight {
			for end < len(visible) {
				prev, e := b.Entries[visible[end-1]], b.Entries[visible[end]]
				if !e.Kind.Hideable() || e.Highlight || core.DayChanged(prev.At, e.At) ||
					(v.hasDivider && !e.At.Before(v.divider) && prev.At.Before(v.divider)) {
					break
				}
				end++
			}
		}
		if end-i < 2 {
			out = append(out, visible[i])
			i = end
			continue
		}
		g := &eventGroup{members: visible[i:end]}
		for _, idx := range g.members {
			switch b.Entries[idx].Kind {
			case core.EventJoin:
				g.counts[0]++
			case core.EventPart:
				g.counts[1]++
			case core.EventQuit:
				g.counts[2]++
			}
		}
		v.groups[g.members[0]] = g
		if v.openAll || v.openGroups[g.key(b)] {
			out = append(out, g.members...)
		} else {
			out = append(out, g.members[0])
		}
		i = end
	}
	return out
}

// groupOpen reports whether the group's lines are shown.
func (v *bufView) groupOpen(g *eventGroup, b *core.Buffer) bool {
	return v.openAll || v.openGroups[g.key(b)]
}

// toggleGroup opens or closes one group.
func (v *bufView) toggleGroup(g *eventGroup, b *core.Buffer) {
	if v.openGroups == nil {
		v.openGroups = map[string]bool{}
	}
	k := g.key(b)
	if v.openAll {
		// Leaving "all open": every other group stays open, this one closes.
		v.openAll = false
		for _, o := range v.groups {
			v.openGroups[o.key(b)] = true
		}
		v.openGroups[k] = false
	} else {
		v.openGroups[k] = !v.openGroups[k]
	}
	v.visFor = visKey{}
}

// setAllGroups opens or closes every group of the buffer.
func (v *bufView) setAllGroups(open bool) {
	v.openAll = open
	v.openGroups = nil
	v.visFor = visKey{}
}

// layoutGroup draws the summary row of a group, aligned with the time column
// of the lines around it.
func (a *App) layoutGroup(gtx layout.Context, v *bufView, b *core.Buffer, g *eventGroup, nickCols int) layout.Dimensions {
	btn := a.click("group:" + g.key(b))
	if btn.Clicked(gtx) {
		v.toggleGroup(g, b)
		gtx.Execute(op.InvalidateCmd{})
	}
	open := v.groupOpen(g, b)
	arrow := "▸"
	if open {
		arrow = "▾"
	}
	clock := "15:04:05"
	if a.sel.net != nil && a.sel.net.WeeChatClock() != "" {
		clock = a.sel.net.WeeChatClock()
	}
	stamp := b.Entries[g.members[0]].At.Format(clock)
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 1, Bottom: 1, Left: 2, Right: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			col := a.col.Muted
			if btn.Hovered() {
				col = a.col.Fg
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if a.hideStamps {
						return layout.Dimensions{}
					}
					return fixedWidth(gtx, monoWidth(gtx, chatSize, timeCols), a.mono(chatSize, a.col.Muted, stamp).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fixedWidth(gtx, monoWidth(gtx, chatSize, nickCols), func(gtx layout.Context) layout.Dimensions {
						return layout.NE.Layout(gtx, a.mono(chatSize, col, arrow).Layout)
					})
				}),
				layout.Rigid(spacer(14, 0)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return oneLine(a.mono(chatSize, col, g.summary())).Layout(gtx)
				}),
			)
		})
	})
}

// eventsCommand handles /events: on, off, grouped, individual, hidden, expand
// and collapse.
func (a *App) eventsCommand(rest string) {
	arg := strings.ToLower(strings.TrimSpace(rest))
	n, _ := a.currentBuffer()
	switch arg {
	case "grouped":
		a.showEvents, a.individualEvents = true, false
	case "individual":
		a.showEvents, a.individualEvents = true, true
	case "hidden":
		a.showEvents = false
	case "expand", "collapse":
		if n == nil {
			a.localNotice("Select a buffer first.")
			return
		}
		n.view(a.sel.name).setAllGroups(arg == "expand")
		return
	default:
		on, ok := core.ParseToggle(rest, a.showEvents)
		if !ok {
			a.localNotice("Usage: /events [on|off|grouped|individual|hidden|expand|collapse]")
			return
		}
		a.showEvents = on
	}
	ind := a.individualEvents
	show := a.showEvents
	a.saveTheme(func(t *core.ThemeSettings) { t.HideEvents = !show })
	a.saveDesktop(func(d *core.DesktopSettings) { d.IndividualEvents = ind })
	mode := "grouped"
	switch {
	case !a.showEvents:
		mode = "hidden"
	case a.individualEvents:
		mode = "individual"
	}
	a.localNotice("IRC events: " + mode)
}

// quietCommand toggles the recent-speakers filter.
func (a *App) quietCommand(rest string) {
	on, ok := core.ParseToggle(rest, a.mgr.Prefs.QuietEvents)
	if !ok {
		a.localNotice("Usage: /quiet [on|off]")
		return
	}
	a.setQuietEvents(on)
	if on {
		a.localNotice(fmt.Sprintf("Quiet events: join, part, quit and nick lines show only for people who spoke in the last %d minutes.", int(session.QuietWindow/time.Minute)))
	} else {
		a.localNotice("Quiet events: off")
	}
}

func (a *App) setQuietEvents(on bool) {
	a.mgr.Prefs.QuietEvents = on
	a.saveDesktop(func(d *core.DesktopSettings) { d.QuietEvents = on })
}
