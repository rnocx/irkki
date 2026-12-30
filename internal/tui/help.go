package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/help"
	"github.com/rnocx/irkki/internal/script"
)

// helpName is the virtual "Help" buffer that /help opens. What you type in it
// filters the command list, and Enter takes the selected command back to chat.
const helpName = "Help"
const globalHelpID = "__irkki_help__"

type helpBuffer struct {
	net  *network
	open bool // listed among the buffers
	view help.View
	back selection // the last conversation open before Help
	top  int       // first list row on screen
	page int       // list rows on screen
	size [2]int    // the chat area the list was last drawn for
	rows []int     // the item on each screen row, -1 for none
}

func isHelp(s selection) bool {
	return s.n != nil && s.name == helpName && s.n.profile.ID == globalHelpID
}

func (a *app) helpSelection() selection { return selection{a.help.net, helpName} }

// openHelp shows the Help buffer, with the named command selected if one is given.
func (a *app) openHelp(name string) {
	a.loadHelp()
	if !a.help.view.Open(name) {
		a.message("No such command: " + name + " · /help lists them")
		return
	}
	a.help.open, a.help.top = true, 0
	a.view(a.helpSelection()).Draft = ""
	if isHelp(a.selected) {
		a.setComposer("")
	}
	a.selectBuffer(a.helpSelection())
}

// setComposer replaces the composer text without announcing typing.
func (a *app) setComposer(text string) {
	a.typingQuiet = true
	a.input.SetText(text)
	a.typingQuiet = false
}

func (a *app) loadHelp() {
	var scripts []script.CommandInfo
	if a.scripts != nil {
		scripts = a.scripts.Commands()
	}
	a.help.view.SetItems(help.Items(true, scripts, a.keys))
}

func (a *app) closeHelp() {
	a.help.open = false
	a.setComposer("")
	a.leaveHelp()
}

// leaveHelp goes back to the buffer that was open before Help.
func (a *app) leaveHelp() {
	if isMentions(a.previous) {
		a.selectBuffer(a.previous)
		return
	}
	a.openChat()
}

// openChat goes to the last conversation, or the first network without one.
func (a *app) openChat() {
	back := a.help.back
	if back.n == nil || !a.selectionExists(back) || back.n.closed.Has(back.n.state.Roster, back.name) {
		back = selection{}
		if len(a.networks) > 0 {
			back = selection{a.networks[0], "Server"}
		}
	}
	if back.n != nil {
		a.selectBuffer(back)
		return
	}
	a.view(a.selected).Draft = a.input.GetText()
	a.selected = selection{}
	a.setComposer("")
	a.chat.SetTitle(" Irkki ")
	a.chat.SetText("")
	a.render()
	a.ui.SetFocus(a.input)
}

// useHelp puts the selected command in the composer of the last conversation.
// Nothing is sent until Enter is pressed there.
func (a *app) useHelp() {
	item, ok := a.help.view.Selected()
	if !ok {
		return
	}
	text := a.help.view.Input()
	if text == "" {
		a.message("Press " + item.Name + " in any buffer: " + item.Summary)
		return
	}
	a.openChat()
	if draft := a.input.GetText(); draft != "" && draft != text {
		a.recordInput(draft)
		a.message("Your draft is in the input history · press ↑ to get it back")
	}
	a.input.SetText(text)
}

// sidePaneShown reports whether the right-hand pane is on screen: the nicklist
// in a channel, the section list in Help.
func (a *app) sidePaneShown() bool {
	if isHelp(a.selected) {
		return !a.narrow(60)
	}
	return a.nicksVisible() && a.channelSelected()
}

func (a *app) helpResized() bool {
	_, _, w, h := a.chat.GetInnerRect()
	return a.help.size != [2]int{w, h}
}

func (a *app) helpHints() []string {
	esc := "Esc back"
	if a.input.GetText() != "" {
		esc = "Esc clear"
	}
	return []string{"↑↓ move", "Tab section", "Enter use", esc}
}

// cutCells shortens plain text to a number of terminal columns.
func cutCells(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if cellWidth(tview.Escape(text)) <= width {
		return text
	}
	r := []rune(text)
	for len(r) > 0 && cellWidth(tview.Escape(string(r)+"…")) > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func padCells(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-cellWidth(tview.Escape(text))))
}

func (a *app) renderHelp() {
	h := &a.help
	a.loadHelp()
	h.view.SetQuery(a.input.GetText())
	_, _, width, height := a.chat.GetInnerRect()
	h.size = [2]int{width, height}
	if width <= 0 || height <= 0 {
		width, height = 80, 24
	}
	detail := min(6, height/3)
	if height < 9 {
		detail = 0
	}
	h.page = max(1, height-detail)

	accent, dim, name := a.accentColor().String(), a.dimColor().String(), a.rankColor(3).String()
	selectedBg := tc(a.palette.Selection).String()
	items := h.view.Matches()
	column := max(10, min(24, width/3))
	var lines []string
	var owners []int
	at, section := 0, ""
	for i, item := range items {
		if h.view.Section() == help.All && item.Section != section {
			section = item.Section
			lines = append(lines, "["+accent+"::b]"+tview.Escape(cutCells(section, width))+"[-:-:-]")
			owners = append(owners, -1)
		}
		mark, bg := "  ", "-"
		if i == h.view.Cursor() {
			mark, bg, at = "› ", selectedBg, len(lines)
		}
		left := padCells(cutCells(item.Syntax(), column), column)
		cmd, rest := left, ""
		if len(item.Name) < len(left) && strings.HasPrefix(left, item.Name) {
			cmd, rest = item.Name, left[len(item.Name):]
		}
		text := padCells(cutCells(item.Summary, width-column-4), width-column-4)
		lines = append(lines, fmt.Sprintf("[-:%s]%s[%s]%s[%s]%s[-]  %s[-:-:-]", bg, mark, name, tview.Escape(cmd), dim, tview.Escape(rest), tview.Escape(text)))
		owners = append(owners, i)
	}
	if len(items) == 0 {
		lines, owners = []string{"[" + dim + "]" + tview.Escape(cutCells("Nothing matches. Press Esc to clear the filter.", width)) + "[-]"}, []int{-1}
	}

	// Keep the selection on screen, along with the heading right above it.
	first := at
	if at > 0 && owners[at-1] < 0 {
		first--
	}
	h.top = max(min(h.top, first), at-h.page+1)
	h.top = max(0, min(h.top, len(lines)-h.page))
	end := min(len(lines), h.top+h.page)
	lines, h.rows = lines[h.top:end], owners[h.top:end]
	if detail > 0 {
		for len(lines) < h.page {
			lines = append(lines, "")
		}
		lines = append(lines, "["+dim+"]"+strings.Repeat("─", width)+"[-]")
		lines = append(lines, a.helpDetail(width, detail-1)...)
	}

	title := helpName + "  commands and shortcuts"
	if q := strings.TrimSpace(h.view.Query()); q != "" {
		title = fmt.Sprintf("%s  %d matching %s", helpName, len(items), q)
	}
	if h.view.Section() != help.All {
		title += " · " + h.view.Section()
	}
	a.chat.SetTitle(" " + tview.Escape(clean(title)) + " ")
	if a.chatSelection == nil {
		a.chat.SetText(strings.Join(lines, "\n"))
		a.chat.ScrollTo(0, 0)
	}
	a.renderHelpSections()
	a.rendered = a.selected
}

// helpDetail describes the selected item in at most height lines.
func (a *app) helpDetail(width, height int) []string {
	var lines []string
	if item, ok := a.help.view.Selected(); ok {
		add := func(color, text string) {
			for _, line := range tview.WordWrap(tview.Escape(text), width) {
				if line != "" { // tview adds an empty line after text that ends in a bracket
					lines = append(lines, "["+color+"]"+line+"[-]")
				}
			}
		}
		add(a.rankColor(3).String(), item.Syntax())
		lines = lines[:min(len(lines), max(1, height-2))] // leave room for the description
		add("-", item.Sentence())
		if notes := item.Notes(); notes != "" {
			add(a.dimColor().String(), notes)
		}
	}
	if !a.classic() {
		// The Classic status bar has the keys. Here they get the last line.
		lines = append(lines[:min(len(lines), height-1)], "["+a.dimColor().String()+"]"+strings.Join(a.helpHints(), " · ")+"[-]")
	}
	return lines[:min(len(lines), height)]
}

// renderHelpSections lists the sections where the nicklist usually is.
func (a *app) renderHelpSections() {
	width := a.widths[1] - 2
	if a.classic() {
		width = a.panelWidth(1)
	}
	var lines []string
	for _, section := range a.help.view.Sections() {
		count := a.help.view.Count(section)
		number := fmt.Sprint(count)
		label := padCells(cutCells(section, width-len(number)-1), width-len(number))
		fg, bg := "-", "-"
		if count == 0 {
			fg = a.dimColor().String()
		}
		if section == a.help.view.Section() {
			bg = tc(a.palette.Selection).String()
		}
		lines = append(lines, fmt.Sprintf("[%s:%s]%s[%s]%s[-:-:-]", fg, bg, tview.Escape(label), a.dimColor(), number))
	}
	a.nicks.SetTitle(" Sections ")
	a.nicks.SetText(strings.Join(lines, "\n"))
	a.nicks.ScrollTo(0, 0)
}

// helpKey handles a key in the Help buffer. Anything it does not know goes to
// the composer, which filters the list.
func (a *app) helpKey(e *tcell.EventKey) bool {
	if !isHelp(a.selected) || e.Modifiers()&^tcell.ModShift != 0 {
		return false
	}
	v := &a.help.view
	switch e.Key() {
	case tcell.KeyUp:
		v.Move(-1)
	case tcell.KeyDown:
		v.Move(1)
	case tcell.KeyPgUp:
		v.Move(-max(1, a.help.page-1))
	case tcell.KeyPgDn:
		v.Move(max(1, a.help.page-1))
	case tcell.KeyTab:
		v.StepSection(1)
	case tcell.KeyBacktab:
		v.StepSection(-1)
	case tcell.KeyEnter:
		a.useHelp()
		return true
	case tcell.KeyEscape:
		if a.chatSelection != nil {
			return false
		}
		a.escAt = time.Now() // Esc then a digit still counts as Alt and the digit
		if a.input.GetText() == "" {
			a.leaveHelp()
			return true
		}
		a.input.SetText("")
		return true
	case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete:
		if a.ui.GetFocus() != a.input {
			a.clearChatSelection()
			a.ui.SetFocus(a.input)
		}
		return false
	default:
		return false
	}
	a.clearChatSelection()
	a.ui.SetFocus(a.input)
	a.render()
	return true
}

// helpMouse handles the wheel over the list and clicks on a section.
func (a *app) helpMouse(action tview.MouseAction, x, y int) bool {
	if !isHelp(a.selected) {
		return false
	}
	switch action {
	case tview.MouseScrollUp, tview.MouseScrollDown:
		if !a.chat.InRect(x, y) {
			return false
		}
		if action == tview.MouseScrollUp {
			a.help.view.Move(-1)
		} else {
			a.help.view.Move(1)
		}
	case tview.MouseLeftDown:
		if !a.sidePaneShown() || !a.nicks.InRect(x, y) {
			return false
		}
		_, top, _, _ := a.nicks.GetInnerRect()
		if s := a.help.view.Sections(); y >= top && y-top < len(s) {
			a.help.view.SetSection(s[y-top])
		}
		a.ui.SetFocus(a.input)
	default:
		return false
	}
	a.clearChatSelection()
	a.render()
	return true
}

// helpClick selects the item on a screen row. A click on the selected item
// uses it.
func (a *app) helpClick(y int) bool {
	a.ui.SetFocus(a.input)
	if y < 0 || y >= len(a.help.rows) || a.help.rows[y] < 0 {
		return false
	}
	if a.help.rows[y] == a.help.view.Cursor() {
		a.useHelp()
		return true
	}
	a.help.view.Select(a.help.rows[y])
	a.render()
	return true
}
