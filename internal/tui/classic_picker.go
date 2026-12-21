package tui

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

func (a *app) classicCommand(text string) bool {
	name, args, _ := strings.Cut(text, " ")
	if name != "/find" && name != "/status" && name != "/catchup" && name != "/saved" {
		return false
	}
	if !a.classic() {
		a.message("This command needs the Classic layout")
		return true
	}
	if name == "/catchup" {
		if strings.EqualFold(args, "filter") {
			a.catchUpFilterDialog()
			return true
		}
		if args != "" {
			a.message("Usage: /catchup [filter]")
			return true
		}
		if !a.visual.CatchUp {
			a.message("Enable Catch up in /settings layout")
			return true
		}
		a.showPanel(panelUnread, "")
	} else if name == "/saved" {
		a.showPanel(panelSaved, "")
	} else if name == "/find" {
		a.findPicker(strings.TrimSpace(args))
	} else {
		a.statusDialog()
	}
	return true
}

type pickerItem struct {
	label  string
	choose func()
}

func (a *app) picker(title, initial string, filter func(string) []pickerItem) {
	a.clearChatSelection()
	field := tview.NewInputField()
	list := tview.NewList().ShowSecondaryText(false).SetHighlightFullLine(true)
	var items []pickerItem
	refresh := func(q string) {
		items = filter(strings.TrimSpace(q))
		list.Clear()
		field.SetLabel(fmt.Sprintf("%s (%d) › ", title, len(items)))
		for _, item := range items {
			list.AddItem(tview.Escape(clean(item.label)), "", 0, nil)
		}
		if len(items) == 0 {
			list.AddItem("No matches", "", 0, nil)
		}
		list.SetCurrentItem(0)
	}
	choose := func(i int) {
		if i < 0 || i >= len(items) {
			return
		}
		a.dismiss()
		items[i].choose()
	}
	list.SetDoneFunc(func() { a.dismiss() })
	list.SetSelectedFunc(func(i int, _, _ string, _ rune) { choose(i) })
	field.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		i := list.GetCurrentItem()
		switch e.Key() {
		case tcell.KeyEscape:
			a.dismiss()
			if a.chrome.cursor != "" {
				a.ui.SetFocus(a.chat)
			}
		case tcell.KeyEnter:
			choose(i)
		case tcell.KeyUp:
			list.SetCurrentItem(max(0, i-1))
		case tcell.KeyDown:
			if i+1 < len(items) {
				list.SetCurrentItem(i + 1)
			}
		default:
			return e
		}
		return nil
	})
	field.SetText(initial).SetChangedFunc(refresh)
	refresh(initial)
	box := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(list, 0, 1, false).AddItem(field, 1, 0, true)
	box.SetBorder(true)
	bottom := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 1, false).AddItem(box, 10, 0, true)
	bottom.SetDrawFunc(func(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
		a.paintBufferNumbers(screen)
		bottom.ResizeItem(box, min(10, h), 0)
		return x, y, w, h
	})
	a.themePrimitive(bottom)
	a.pages.AddPage("dialog", bottom, true, true)
	a.ui.SetFocus(field)
}

func (a *app) bufferPicker() {
	targets := a.jumpList()
	labels := make([]string, len(targets))
	order := make([]int, len(targets))
	priority := make([]int, len(targets))
	for _, item := range a.activity() {
		priority[item.number-1] = 2
		if item.highlight {
			priority[item.number-1] = 3
		}
	}
	for i, s := range targets {
		labels[i] = a.jumpLabel(s)
		order[i] = i
		if priority[i] == 0 && a.view(s).visited > 0 && s != a.selected {
			priority[i] = 1
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		l, r := order[i], order[j]
		if priority[l] != priority[r] {
			return priority[l] > priority[r]
		}
		return priority[l] == 1 && a.view(targets[l]).visited > a.view(targets[r]).visited
	})
	a.picker("Go", "", func(q string) []pickerItem {
		hits := order
		if num, err := strconv.Atoi(q); err == nil {
			hits = nil
			if num > 0 && num <= len(targets) {
				hits = []int{num - 1}
			}
		} else if q != "" {
			hits = core.RankFuzzy(q, labels)
		}
		var items []pickerItem
		for _, i := range hits {
			s := targets[i]
			suffix := []string{"", "recent", "unread", "highlight!"}[priority[i]]
			if s == a.selected {
				suffix = "current"
			}
			label := fmt.Sprintf("%3d  %s  %s", i+1, labels[i], suffix)
			items = append(items, pickerItem{label, func() {
				if slices.Contains(a.jumpList(), s) {
					a.jumpTo(s)
				} else {
					a.message("Buffer closed")
				}
			}})
		}
		return items
	})
}

func (a *app) findPicker(initial string) { a.findLines(initial, "") }
func (a *app) findAuthor(nick string)    { a.findLines("", nick) }
func (a *app) findLines(initial, author string) {
	c := a.transcript()
	if c == nil {
		a.message("Open a chat buffer to find messages")
		return
	}
	labels := make([]string, len(c.entries))
	for i, e := range c.entries {
		if author != "" && !c.selected.n.state.Roster.Same(author, splitEntry(e).Nick) {
			continue
		}
		if c.hideEvents && e.Kind.Hideable() {
			continue
		}
		labels[i] = e.At.Local().Format(a.clockFormat()) + "  " + appearance.Plain(e.Text)
	}
	title := "Find " + c.selected.name
	if author != "" {
		title += " from " + author
	}
	a.picker(tview.Escape(clean(title)), initial, func(q string) []pickerItem {
		var items []pickerItem
		query := strings.ToLower(q)
		for i := len(labels) - 1; i >= 0; i-- {
			if labels[i] == "" || !strings.Contains(strings.ToLower(labels[i]), query) {
				continue
			}
			key := entryKey(c.entries[i])
			items = append(items, pickerItem{labels[i], func() { a.jumpResult(c.selected, key) }})
		}
		return items
	})
}

func (a *app) jumpResult(sel selection, key string) {
	c := a.transcript()
	if c == nil || sel != a.selected {
		return
	}
	for i, r := range c.rows {
		for _, e := range c.entries[r.index:r.end] {
			if entryKey(e) != key {
				continue
			}
			if r.end > r.index+1 {
				v := a.view(sel)
				if v.expanded == nil {
					v.expanded = map[string]bool{}
				}
				v.expanded[r.burst] = true
				a.chatCache = nil
				a.render()
				i = a.transcript().position(key)
			}
			if i >= 0 {
				a.selectRow(i)
			}
			return
		}
	}
	a.message("Message no longer in scrollback")
}
