//go:build cgo && !ci

package gioui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/help"
	"github.com/rnocx/irkki/internal/script"
)

const helpView = "help" // the selection name of the Help view

// helpPane is the view /help opens. The message box filters it, and Enter takes
// the selected command back to the conversation.
type helpPane struct {
	open     bool // listed in the sidebar
	view     help.View
	back     selection // the last conversation open before Help
	list     widget.List
	sections widget.List
	reveal   bool // scroll the selected row into view on the next frame
}

func (a *App) onHelp() bool { return a.sel.net == nil && a.sel.name == helpView }

// openHelp shows the Help view, with the named command selected if one is given.
func (a *App) openHelp(name string) {
	a.loadHelp()
	if !a.helpPane.view.Open(name) {
		a.localNotice("Unknown command " + name)
		return
	}
	if a.onHelp() {
		a.input.SetText("")
	}
	a.helpPane.open, a.helpPane.reveal = true, true
	a.selectBuffer(nil, helpView)
}

func (a *App) loadHelp() {
	var scripts []script.CommandInfo
	if a.scripts.mgr != nil {
		scripts = a.scripts.mgr.Commands()
	}
	a.helpPane.view.SetItems(help.Items(false, scripts, a.keys))
}

// syncHelp filters by what the message box holds while Help is open.
func (a *App) syncHelp() {
	if text := a.input.Text(); a.onHelp() && text != a.helpPane.view.Query() {
		a.helpPane.view.SetQuery(text)
		a.helpPane.reveal = true
	}
}

func (a *App) setInput(text string) {
	a.input.SetText(text)
	end := len([]rune(text))
	a.input.SetCaret(end, end)
}

func (a *App) closeHelp() {
	a.helpPane.open = false
	a.input.SetText("")
	a.leaveHelp()
}

// helpEscape clears the filter, or goes back when there is none.
func (a *App) helpEscape() {
	a.wantFocus = true
	if a.input.Text() != "" {
		a.input.SetText("")
		a.syncHelp()
		return
	}
	a.leaveHelp()
}

// leaveHelp goes back to what was open before Help.
func (a *App) leaveHelp() {
	p := a.prevSel
	if p.net == nil && p.name != helpView && (!isWindowPane(p.name) || a.windowByKey(strings.TrimPrefix(p.name, windowPrefix)) != nil) {
		a.selectBuffer(nil, p.name)
		return
	}
	a.openChat()
}

// openChat goes to the last conversation, a network's status, or Mentions.
func (a *App) openChat() {
	back := a.helpPane.back
	if back.net == nil && back.name == consoleView {
		a.selectBuffer(nil, consoleView)
		return
	}
	if back.net == nil || !back.net.Listed() || a.mgr.Network(back.net.ID) != back.net.Network {
		// A network that has gone leaves what follows to be checked.
		if l := a.listedNetworks(); len(l) > 0 {
			a.leaveView(l[0], "Server", back.net == nil)
		} else {
			a.leaveView(nil, "", back.net == nil)
		}
		return
	}
	for _, name := range back.net.Buffers() {
		if back.net.State.Roster.Same(name, back.name) {
			a.selectBuffer(back.net, name)
			return
		}
	}
	a.forceView(back.net, "Server")
}

// useHelp puts the selected command in the message box of the last
// conversation. Nothing is sent until Enter is pressed there.
func (a *App) useHelp() {
	// A key still held down must not go on to run what is picked.
	a.quiet()
	a.syncHelp()
	item, ok := a.helpPane.view.Selected()
	if !ok {
		return
	}
	text := a.helpPane.view.Input()
	if text == "" {
		a.setFlash("Press " + item.Name + ": " + item.Summary)
		return
	}
	a.openChat()
	// A line in the host's window may hold a password, so it isn't kept.
	draft := a.input.Text()
	if draft != "" && draft != text && a.historyView() != nil && !a.inHostWindow() && !sensitiveLine(draft) && !(a.onConsole() && draft == a.typing.hostDraft) {
		v := a.historyView()
		v.history = append(v.history, draft)
		v.histIdx = -1
		a.setFlash("Your draft is in the input history. Press Up to get it back.")
	}
	if draft != "" && draft != text && a.onConsole() && draft == a.typing.hostDraft {
		a.setFlash("The line typed for the host was replaced.")
	}
	a.setInput(text)
	// The command was picked for somewhere that has since gone.
	if back := a.helpPane.back; back.net != nil && a.sel.net != back.net {
		a.holdHere()
	}
	// Help left the window, which gave up the host it was typing to.
	if a.onConsole() && a.typing.left {
		a.typing.held, a.typing.byMove = true, false
	}
}

// helpKey handles the keys that move around Help while the message box has the
// focus, and reports whether it used one.
func (a *App) helpKey(gtx layout.Context, ke key.Event) bool {
	if !gtx.Focused(&a.input) || ke.Modifiers&^key.ModShift != 0 {
		return false
	}
	a.syncHelp()
	v := &a.helpPane.view
	page := max(1, a.helpPane.list.Position.Count-2)
	switch ke.Name {
	case key.NameUpArrow:
		v.Move(-1)
	case key.NameDownArrow:
		v.Move(1)
	case key.NamePageUp:
		v.Move(-page)
	case key.NamePageDown:
		v.Move(page)
	case key.NameTab:
		if ke.Modifiers.Contain(key.ModShift) {
			v.StepSection(-1)
		} else {
			v.StepSection(1)
		}
	default:
		return false
	}
	a.helpPane.reveal = true
	return true
}

func (a *App) helpTitle() (title, sub string) {
	if q := strings.TrimSpace(a.helpPane.view.Query()); q != "" {
		return "Help", fmt.Sprintf("%d matching %s · Enter uses the selected command · Esc clears the filter", len(a.helpPane.view.Matches()), q)
	}
	return "Help", "Type to filter · Tab switches section · Enter uses the selected command · Esc goes back"
}

func (a *App) layoutHelp(gtx layout.Context) layout.Dimensions {
	a.loadHelp()
	a.syncHelp()
	h := &a.helpPane
	items := h.view.Matches()
	if len(items) == 0 {
		return layout.Center.Layout(gtx, a.sans(14, a.col.Muted, "Nothing matches. Press Esc to clear the filter.").Layout)
	}

	// Rows are section headings (-1-n for the item they precede) and items.
	var rows []int
	at, section := 0, ""
	for i, item := range items {
		if h.view.Section() == help.All && item.Section != section {
			section = item.Section
			rows = append(rows, -1-i)
		}
		if i == h.view.Cursor() {
			at = len(rows)
		}
		rows = append(rows, i)
	}
	if h.reveal {
		h.reveal = false
		first := at
		if at > 0 && rows[at-1] < 0 {
			first--
		}
		p := h.list.Position
		switch {
		case first <= p.First:
			h.list.ScrollTo(first)
		case p.Count > 0 && at >= p.First+p.Count-1:
			h.list.ScrollTo(max(0, at-p.Count+2))
		}
	}
	h.list.Axis = layout.Vertical
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, inset(12, 6, 6, 6, func(gtx layout.Context) layout.Dimensions {
			return a.list(gtx, &h.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
				if rows[i] < 0 {
					return layout.Inset{Left: 10, Top: 8, Bottom: 3}.Layout(gtx, a.bold(13, a.col.Accent, items[-1-rows[i]].Section).Layout)
				}
				return a.helpRow(gtx, items[rows[i]], rows[i])
			})
		})),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) }),
		layout.Rigid(inset(22, 10, 18, 6, func(gtx layout.Context) layout.Dimensions {
			item, _ := h.view.Selected()
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, min(gtx.Dp(72), gtx.Constraints.Max.Y))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(a.mono(chatSize, a.col.Accent, item.Syntax()).Layout),
				layout.Rigid(spacer(0, 3)),
				layout.Rigid(a.sans(14, a.col.Fg, item.Sentence()).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if item.Notes() == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 3}.Layout(gtx, a.sans(12, a.col.Muted, item.Notes()).Layout)
				}),
			)
		})),
	)
}

// helpRow is one command. A click selects it, and a click on the selected one
// uses it.
func (a *App) helpRow(gtx layout.Context, item help.Item, i int) layout.Dimensions {
	btn := a.click("help:" + item.Section + "\x00" + item.Name)
	selected := i == a.helpPane.view.Cursor()
	if btn.Clicked(gtx) {
		a.wantFocus = true
		if selected {
			a.useHelp()
		} else {
			a.helpPane.view.Select(i)
		}
	}
	return a.clickable(gtx, btn, 6, func(gtx layout.Context) layout.Dimensions {
		bg, name, fg := a.col.Bg, a.col.Fg, a.col.Secondary
		bg.A = 0
		switch {
		case selected:
			bg, name, fg = a.col.Lit, a.col.LitFg, a.col.LitFg
		case btn.Hovered():
			bg = a.col.Hover
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return background(gtx, bg, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				width := min(monoWidth(gtx, chatSize, 28), gtx.Constraints.Max.X*2/5)
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return fixedWidth(gtx, width, oneLine(a.mono(chatSize, name, item.Syntax())).Layout)
					}),
					layout.Rigid(spacer(12, 0)),
					layout.Flexed(1, oneLine(a.sans(14, fg, item.Summary)).Layout),
				)
			})
		})
	})
}

// layoutHelpSections lists the sections where a channel has its nicklist.
func (a *App) layoutHelpSections(gtx layout.Context) layout.Dimensions {
	h := &a.helpPane
	h.sections.Axis = layout.Vertical
	names := h.view.Sections()
	size := gtx.Constraints.Max
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(inset(14, 12, 10, 8, a.sans(13, a.col.Muted, "Sections").Layout)),
		layout.Flexed(1, inset(6, 0, 4, 6, func(gtx layout.Context) layout.Dimensions {
			return a.list(gtx, &h.sections, len(names), func(gtx layout.Context, i int) layout.Dimensions {
				return a.helpSection(gtx, names[i])
			})
		})),
	)
	vline(gtx, a.col.Border)
	return layout.Dimensions{Size: size}
}

func (a *App) helpSection(gtx layout.Context, name string) layout.Dimensions {
	v := &a.helpPane.view
	btn := a.click("helpsection:" + name)
	if btn.Clicked(gtx) {
		v.SetSection(name)
		a.helpPane.reveal, a.wantFocus = true, true
	}
	return a.clickable(gtx, btn, 6, func(gtx layout.Context) layout.Dimensions {
		count := v.Count(name)
		bg, fg, num := a.col.Bg, a.col.Fg, a.col.Muted
		bg.A = 0
		switch {
		case name == v.Section():
			bg, fg, num = a.col.Lit, a.col.LitFg, a.col.LitFg
		case btn.Hovered():
			bg = a.col.Hover
		}
		if count == 0 && name != v.Section() {
			fg = a.col.Muted
		}
		return background(gtx, bg, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, oneLine(a.sans(14, fg, name)).Layout),
					layout.Rigid(a.sans(12, num, fmt.Sprint(count)).Layout),
				)
			})
		})
	})
}
