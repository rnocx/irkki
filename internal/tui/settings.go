package tui

import (
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/keybind"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/command"
)

// One entry point for everything configurable: /settings (or F2) opens the
// hub; /settings <section> and the older /theme, /keybinds, /connect and /width
// shortcuts jump straight to a section.
type settingsSection struct {
	name    string
	aliases []string
	title   string
	hint    func(*app) string
	open    func(*app)
	// classic opens the older one-dialog editor, for /settings classic. It is
	// nil for sections that only exist on the settings screen.
	classic func(*app)
}

// openOnScreen returns an opener that shows the settings screen on one section.
func openOnScreen(name string) func(*app) { return func(a *app) { _ = a.settingsScreen(name) } }

func settingsSections() []settingsSection {
	return []settingsSection{
		{"appearance", []string{"theme", "colors", "colours"}, "Appearance", func(a *app) string { return "theme: " + a.visual.Theme }, openOnScreen("appearance"), (*app).appearanceDialog},
		{"chat", []string{"messages", "typing", "highlights", "nicks"}, "Chat", func(a *app) string { return "nick colors, typing, highlight words" }, openOnScreen("chat"), nil},
		{"layout", []string{"width", "sidebars", "panels"}, "Layout", func(a *app) string {
			return fmt.Sprintf("buffers %d · nicks %d columns", a.widths[0], a.widths[1])
		}, openOnScreen("layout"), (*app).layoutDialog},
		{"notifications", []string{"notify", "alerts", "mentions"}, "Notifications", func(a *app) string { return "alerts: " + a.visual.Notify }, openOnScreen("notifications"), nil},
		{"keys", []string{"keybinds", "shortcuts", "keybindings"}, "Keyboard shortcuts", func(a *app) string { return "edit key bindings" }, (*app).keybindingDialog, (*app).keybindingDialog},
		{"connections", []string{"connect", "networks", "servers"}, "Connections", func(a *app) string { return fmt.Sprintf("%d open · Ctrl+N", len(a.networks)) }, (*app).connectionDialog, (*app).connectionDialog},
		{"sharing", []string{"share", "upload", "uploads", "privatebin", "paste"}, "File sharing", (*app).sharingHint, openOnScreen("sharing"), (*app).sharingDialog},
		{"history", []string{"logs", "search"}, "History", func(a *app) string { return "saved chat for /search" }, openOnScreen("history"), nil},
	}
}

func findSettingsSection(name string) (settingsSection, bool) {
	name = strings.ToLower(name)
	for _, s := range settingsSections() {
		if s.name == name {
			return s, true
		}
		for _, alias := range s.aliases {
			if alias == name {
				return s, true
			}
		}
	}
	return settingsSection{}, false
}

// settingsCommand handles /settings [section] and the shortcut commands.
func (a *app) settingsCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	section := ""
	switch fields[0] {
	case "/save":
		if len(fields) != 1 {
			a.message("Usage: /save")
			return true
		}
		a.saveVisual()
		a.saveSettingsNow()
		a.message("Configuration saved")
		return true
	case "/events":
		arg := ""
		if len(fields) > 1 {
			arg = fields[1]
		}
		show, ok := core.ParseToggle(arg, !a.visual.HideEvents)
		if !ok || len(fields) > 2 {
			a.message("Usage: /events [on|off]")
			return true
		}
		a.visual.HideEvents = !show
		a.saveVisual()
		a.render()
		if show {
			a.message("Join/part/quit lines shown")
		} else {
			a.message("Join/part/quit lines hidden")
		}
		return true
	case "/settings":
		if len(fields) > 1 {
			section = fields[1]
			if strings.EqualFold(section, "weechat") {
				a.weeChatSettings(a.selected.n)
				return true
			}
		}
	case "/theme":
		section = "appearance"
	case "/keybinds":
		section = "keys"
	case "/connect":
		if len(fields) > 1 {
			a.quickConnect(strings.Join(fields[1:], " "))
			return true
		}
		section = "connections"
	case "/width":
		if len(fields) == 1 {
			section = "layout"
		} else {
			return false
		}
	default:
		return false
	}
	if section == "" {
		a.settingsHub()
		return true
	}
	if strings.EqualFold(section, "classic") {
		a.settingsClassicHub()
		return true
	}
	s, ok := findSettingsSection(section)
	if !ok {
		names := []string{}
		for _, s := range settingsSections() {
			names = append(names, s.name)
		}
		a.message("Unknown settings section; choose " + strings.Join(names, ", ") + " or classic")
		return true
	}
	s.open(a)
	return true
}

// listModal shows a selectable list in the standard dialog frame.
func (a *app) listModal(title string, list *tview.List, rows int) {
	a.clearChatSelection()
	list.SetBorder(true).SetTitle(" " + title + " ")
	list.SetDoneFunc(a.dismiss)
	// The window follows the list: tall enough for every item (rows is the
	// least it will use) and wide enough for the longest line and the title.
	size := func() (int, int) {
		per, wide := 1, cellWidth(title)+4
		for i := 0; i < list.GetItemCount(); i++ {
			main, secondary := list.GetItemText(i)
			if secondary != "" {
				per = 2
			}
			wide = max(wide, cellWidth(main)+8, cellWidth(secondary)+8)
		}
		return max(64, wide), max(rows, list.GetItemCount()*per) + 2
	}
	wide, height := size()
	box := tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(list, wide, 0, true).AddItem(nil, 0, 1, false)
	center := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 1, false).AddItem(box, height, 0, true).AddItem(nil, 0, 1, false)
	center.SetDrawFunc(func(screen tcell.Screen, x, y, width, availableHeight int) (int, int, int, int) {
		wide, height := size()
		center.ResizeItem(box, min(height, max(1, availableHeight-2)), 0)
		box.ResizeItem(list, min(wide, max(1, width-2)), 0)
		return x, y, width, availableHeight
	})
	a.themePrimitive(center)
	a.pages.AddPage("dialog", center, true, true)
	a.ui.SetFocus(list)
}

// settingsClassicHub is the older menu: a list that opens one dialog per section.
func (a *app) settingsClassicHub() {
	list := tview.NewList().ShowSecondaryText(true)
	n := 0
	for _, s := range settingsSections() {
		if s.classic == nil {
			continue
		}
		s := s
		list.AddItem(s.title, s.hint(a), rune('1'+n), func() { a.dismiss(); s.classic(a) })
		n++
	}
	list.AddItem("Help", "commands and shortcuts · /help", 'h', func() { a.dismiss(); a.helpDialog("") })
	list.AddItem("Close", "Esc", 0, a.dismiss)
	a.listModal("Settings", list, list.GetItemCount()*2)
}

func (a *app) layoutDialog() {
	form := tview.NewForm()
	buffers := tview.NewInputField().SetLabel("Buffer list width (10-60) ").SetText(strconv.Itoa(a.widths[0]))
	nicks := tview.NewInputField().SetLabel("Nick list width (10-60) ").SetText(strconv.Itoa(a.widths[1]))
	showBuffers := tview.NewCheckbox().SetLabel("Show buffer list (Ctrl+B) ").SetChecked(a.showBuffers)
	showNicks := tview.NewCheckbox().SetLabel("Show nick list (Ctrl+U) ").SetChecked(a.showNicks)
	numbers := tview.NewCheckbox().SetLabel(fmt.Sprintf("Number buffers (%s+1-9 jumps) ", keybind.AltLabel(runtime.GOOS))).SetChecked(a.visual.ShowNumbers)
	showTyping := tview.NewCheckbox().SetLabel("Show who is typing ").SetChecked(a.visual.ShowTyping)
	sendTyping := tview.NewCheckbox().SetLabel("Tell others when I'm typing ").SetChecked(a.visual.SendTyping)
	notifyModes := []string{"off", "desktop", "terminal", "bell"}
	notify := tview.NewDropDown().SetLabel("Alerts for mentions and private messages ").SetOptions([]string{"Off", "Desktop notification", "Terminal notification (works over SSH)", "Terminal bell"}, nil)
	notify.SetCurrentOption(slices.Index(notifyModes, normalizeNotify(a.visual.Notify)))
	activeSplit := tview.NewCheckbox().SetLabel("Make active split pane larger ").SetChecked(a.visual.SplitActivePane)
	highlights := tview.NewInputField().SetLabel("Highlight keywords (comma-separated) ").SetText(strings.Join(a.visual.HighlightKeywords, ", "))
	for _, item := range []tview.FormItem{buffers, nicks, showBuffers, showNicks, numbers, showTyping, sendTyping, notify, activeSplit, highlights} {
		form.AddFormItem(item)
	}
	form.AddButton("Apply", func() {
		b, e1 := strconv.Atoi(strings.TrimSpace(buffers.GetText()))
		n, e2 := strconv.Atoi(strings.TrimSpace(nicks.GetText()))
		if e1 != nil || e2 != nil || !validWidth(b) || !validWidth(n) {
			a.message("Choose widths between 10 and 60")
			return
		}
		a.widths = [2]int{b, n}
		a.showBuffers, a.showNicks = showBuffers.IsChecked(), showNicks.IsChecked()
		a.visual.ShowNumbers = numbers.IsChecked()
		a.visual.SplitActivePane = activeSplit.IsChecked()
		a.visual.HighlightKeywords = splitKeywords(highlights.GetText())
		a.setTyping(showTyping.IsChecked(), sendTyping.IsChecked())
		idx, _ := notify.GetCurrentOption()
		a.visual.Notify = notifyModes[max(idx, 0)]
		a.dismiss()
		a.relayout()
		a.saveLayout()
		a.render()
	}).AddButton("Back", func() { a.dismiss(); a.settingsClassicHub() }).AddButton("Cancel", a.dismiss)
	a.modal("Layout", form)
}

func validWidth(n int) bool { return n >= 10 && n <= 60 }

func splitKeywords(text string) []string {
	var out []string
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' }) {
		if word = strings.TrimSpace(word); word != "" {
			out = append(out, word)
		}
	}
	return out
}

// setWidth implements "/width buffers|nicks N".
func (a *app) setWidth(which, value string) {
	size, err := strconv.Atoi(value)
	if err != nil || !validWidth(size) {
		a.message("Choose width 10–60")
		return
	}
	switch which {
	case "buffers":
		a.widths[0] = size
	case "nicks":
		a.widths[1] = size
	default:
		a.message("Usage: /width buffers|nicks N")
		return
	}
	a.relayout()
	a.saveLayout()
}

// saveLayout stores sidebar sizes and visibility with the other terminal
// appearance settings so they survive restarts.
func (a *app) saveLayout() {
	a.visual.Widths = a.widths
	a.visual.HideBuffers, a.visual.HideNicks = !a.showBuffers, !a.showNicks
	a.visual.SplitHorizontal = a.splitHorizontal
	a.visual.SplitRatio = a.splitRatio
	a.saveVisual()
}

// helpDialog shows grouped help, or one command when name is given.
func (a *app) helpDialog(name string) {
	if name != "" {
		if text, ok := command.Detail(name); ok {
			a.message(text)
		} else if text, ok := a.scriptCommandDetail(name); ok {
			a.message(text)
		} else {
			a.message("No such command: " + name + " · /help lists them")
		}
		return
	}
	view := tview.NewTextView().SetDynamicColors(false).SetScrollable(true)
	view.SetText(command.HelpGrouped(true) + a.scriptHelp() + "\nShortcuts: " + shortcutSummary(a) + "\nEsc closes")
	view.SetBackgroundColor(a.backgroundColor())
	view.SetTextColor(tc(a.palette.Foreground))
	view.SetBorder(true).SetTitle(" Help ").SetBorderColor(tc(a.palette.Accent)).SetTitleColor(tc(a.palette.Foreground))
	view.SetDoneFunc(func(tcell.Key) { a.dismiss() })
	box := tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(view, 90, 0, true).AddItem(nil, 0, 1, false)
	center := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 1, false).AddItem(box, 0, 8, true).AddItem(nil, 0, 1, false)
	a.pages.AddPage("dialog", center, true, true)
	a.ui.SetFocus(view)
}

func shortcutSummary(a *app) string {
	parts := []string{}
	for _, action := range []string{"connections", "switcher", "unread", "previous", "next", "last", "buffers", "nicks", "settings", "quit"} {
		if keys := a.keys[action]; len(keys) > 0 {
			parts = append(parts, action+" "+keys[0])
		}
	}
	alt := keybind.AltLabel(runtime.GOOS)
	parts = append(parts, fmt.Sprintf("%s+1-9 jump to buffer 1-9, %s+0 buffer 10", alt, alt))
	return strings.Join(parts, " · ")
}
