package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/history"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// The settings screen shows every section at once: a list of sections on the
// left and the chosen section's settings on the right. Toggles and choices take
// effect as soon as you change them, and the config file is written once when
// the screen closes. Sharing and history live in their own config tables, so
// they save the moment you confirm a value.

type settingsPage struct {
	name, title string
	blurb       string // shown under the form while no field has focus
	build       func(*settingsScreen)
}

type settingsScreen struct {
	a        *app
	pages    []settingsPage
	current  int
	root     *tview.Flex
	list     *tview.List
	pane     *tview.Flex
	form     *tview.Form
	footer   *tview.TextView
	extra    *tview.TextView // static text or the theme preview, between form and footer
	extraH   int
	hints    []string // one per form item
	buttons  []string // one per button
	commits  []func() // one per form item, nil where there is nothing to commit
	note     string   // the last result, shown in place of the hint
	lastItem int
	state    func() string // the line under a page that runs something
	problem  string        // why the last change was not saved, until one is
}

func (s *settingsScreen) refresh() {
	if s.extra == nil || s.state == nil {
		return
	}
	text := s.state()
	if s.problem != "" {
		text = s.problem + "\n" + text
	}
	s.extra.SetText(text)
}

// settingsScreen opens the screen on the named section, or on the first one.
func (a *app) settingsScreen(section string) *settingsScreen {
	a.clearChatSelection()
	s := &settingsScreen{a: a, lastItem: -1}
	s.pages = s.definitions()
	start := 0
	for i, p := range s.pages {
		if p.name == section {
			start = i
		}
	}

	s.list = tview.NewList().ShowSecondaryText(false)
	for _, p := range s.pages {
		s.list.AddItem(" "+p.title, "", 0, nil)
	}
	s.list.SetCurrentItem(start)
	s.list.SetChangedFunc(func(i int, _ string, _ string, _ rune) { s.show(i) })
	s.list.SetSelectedFunc(func(int, string, string, rune) { s.enter() })
	s.list.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		switch e.Key() {
		case tcell.KeyEscape:
			s.close()
			return nil
		case tcell.KeyRight, tcell.KeyTab:
			s.enter()
			return nil
		}
		return e
	})

	keys := tview.NewTextView().SetText(" ↑↓ section\n →  change it\n Esc close")
	left := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(s.list, 0, 1, true).AddItem(keys, 3, 0, false)

	s.footer = tview.NewTextView().SetWrap(true).SetWordWrap(true)
	s.footer.SetDrawFunc(s.drawFooter)
	s.pane = tview.NewFlex().SetDirection(tview.FlexRow)

	s.root = tview.NewFlex().AddItem(left, 22, 0, true).AddItem(s.pane, 0, 1, false)
	s.root.SetBorder(true).SetTitle(" Settings ")
	s.show(start)

	// The frame follows the terminal: wide and tall enough to be comfortable,
	// but never bigger than the screen.
	box := tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(s.root, 90, 0, true).AddItem(nil, 0, 1, false)
	center := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 1, false).AddItem(box, 26, 0, true).AddItem(nil, 0, 1, false)
	center.SetDrawFunc(func(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
		center.ResizeItem(box, min(26, max(1, height)), 0)
		box.ResizeItem(s.root, min(90, max(1, width)), 0)
		return x, y, width, height
	})
	a.themePrimitive(center)
	a.pages.AddPage("dialog", center, true, true)
	a.ui.SetFocus(s.list)
	return s
}

// show fills the right-hand pane with one section.
func (s *settingsScreen) show(i int) {
	s.current = i
	inForm := s.form != nil && s.form.HasFocus()
	s.form = tview.NewForm().SetItemPadding(0)
	s.form.SetBorderPadding(0, 0, 1, 1)
	s.hints, s.buttons, s.commits = nil, nil, nil
	s.extra, s.extraH, s.note, s.lastItem = nil, 0, "", -1
	s.state, s.problem = nil, ""
	s.a.settingsChanged = func(text string) {
		s.note = text
		s.refresh()
	}
	s.pages[i].build(s)
	s.form.SetInputCapture(s.formKey)
	s.pane.Clear()
	// The form takes only the rows it needs, so the sample or note sits right
	// under it and the hint stays pinned to the bottom.
	rows := s.form.GetFormItemCount()
	if s.form.GetButtonCount() > 0 {
		rows += 2
	}
	s.pane.AddItem(s.form, rows+1, 0, false)
	if s.extra != nil {
		s.pane.AddItem(s.extra, s.extraH, 0, false)
	}
	s.pane.AddItem(tview.NewBox(), 0, 1, false).AddItem(s.footer, 3, 0, false)
	s.a.themePrimitive(s.root)
	// Clicking a section enters the form before this replaces it, which would
	// leave the keyboard with the old one.
	if inForm {
		s.a.ui.SetFocus(s.list)
		s.enter()
	}
}

func (s *settingsScreen) enter() {
	if s.form.GetFormItemCount() == 0 && s.form.GetButtonCount() == 0 {
		return
	}
	s.a.ui.SetFocus(s.form)
}

func (s *settingsScreen) leave() {
	s.commitFocused()
	s.a.ui.SetFocus(s.list)
}

// close writes what changed to the config file and closes the screen.
func (s *settingsScreen) close() {
	s.a.settingsChanged = nil
	s.a.saveLayout()
	s.a.dismiss()
}

// suspend closes the screen so an editor can open, and brings the screen back
// on the same section when the editor closes.
func (s *settingsScreen) suspend(open func()) {
	name := s.pages[s.current].name
	s.a.saveLayout()
	s.a.pages.RemovePage("dialog")
	s.a.afterDismiss = func() { _ = s.a.settingsScreen(name) }
	open()
}

func (s *settingsScreen) focusedItem() int {
	item, _ := s.form.GetFocusedItemIndex()
	return item
}

func (s *settingsScreen) commitFocused() {
	if i := s.focusedItem(); i >= 0 && i < len(s.commits) && s.commits[i] != nil {
		s.commits[i]()
	}
}

func (s *settingsScreen) dropdownOpen() bool {
	if i := s.focusedItem(); i >= 0 {
		if dd, ok := s.form.GetFormItem(i).(*tview.DropDown); ok {
			return dd.IsOpen()
		}
	}
	return false
}

func (s *settingsScreen) formKey(e *tcell.EventKey) *tcell.EventKey {
	if e.Key() == tcell.KeyEscape && !s.dropdownOpen() {
		s.leave()
		return nil
	}
	return e
}

func (s *settingsScreen) drawFooter(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
	item, button := s.form.GetFocusedItemIndex()
	if item >= 0 && item != s.lastItem {
		s.note = ""
	}
	if item >= 0 {
		s.lastItem = item
	}
	text := s.pages[s.current].blurb
	switch {
	case s.note != "":
		text = s.note
	case item >= 0 && item < len(s.hints):
		text = s.hints[item]
	case button >= 0 && button < len(s.buttons):
		text = s.buttons[button]
	}
	s.footer.SetText(text)
	return x, y, w, h
}

func (s *settingsScreen) fail(err error) {
	if err != nil {
		s.note = err.Error()
	}
}

// Row builders. Each adds one control to the form, with the hint shown under
// the form while that control has focus.

func (s *settingsScreen) toggle(label, hint string, get func() bool, set func(bool)) *tview.Checkbox {
	c := tview.NewCheckbox().SetLabel(label + " ").SetChecked(get())
	c.SetChangedFunc(set)
	s.form.AddFormItem(c)
	s.hints, s.commits = append(s.hints, hint), append(s.commits, nil)
	return c
}

func (s *settingsScreen) choice(label, hint string, options []string, current string, set func(string)) *tview.DropDown {
	d := tview.NewDropDown().SetLabel(label+" ").SetOptions(options, nil)
	d.SetCurrentOption(max(0, slices.Index(options, current)))
	d.SetSelectedFunc(func(text string, _ int) { set(text) })
	s.form.AddFormItem(d)
	s.hints, s.commits = append(s.hints, hint), append(s.commits, nil)
	return d
}

// text adds an input field. set runs when you press Enter, move to another
// field or leave the form, and an error it returns shows under the form.
func (s *settingsScreen) text(label, hint, value, placeholder string, set func(string) error) *tview.InputField {
	in := tview.NewInputField().SetLabel(label + " ").SetText(value).SetPlaceholder(placeholder)
	commit := func() { s.fail(set(in.GetText())) }
	in.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter || key == tcell.KeyTab || key == tcell.KeyBacktab {
			commit()
		}
	})
	s.form.AddFormItem(in)
	s.hints, s.commits = append(s.hints, hint), append(s.commits, commit)
	return in
}

func (s *settingsScreen) button(label, hint string, run func()) {
	s.form.AddButton(label, run)
	s.buttons = append(s.buttons, hint)
}

func (s *settingsScreen) info(text string, rows int) {
	s.extra = tview.NewTextView().SetWrap(true).SetWordWrap(true).SetText(text)
	s.extraH = rows
}

func (s *settingsScreen) definitions() []settingsPage {
	return append([]settingsPage{
		{"appearance", "Appearance", "Pick a theme and decide how Irkki looks. Font and opacity belong to your terminal.", (*settingsScreen).appearance},
		{"chat", "Chat", "How messages and people appear, and what counts as a mention.", (*settingsScreen).chat},
		{"layout", "Layout", "Which panels show and how wide they are.", (*settingsScreen).layout},
		{"notifications", "Notifications", "How Irkki tells you about mentions and private messages.", (*settingsScreen).notifications},
		{"keys", "Keyboard shortcuts", "Change the keys for connecting, switching buffers and more.", (*settingsScreen).keys},
		{"connections", "Connections", "Add, edit and connect to networks.", (*settingsScreen).connections},
		{"sharing", "File sharing", "Where uploads and encrypted pastes go by default.", (*settingsScreen).sharing},
		{"history", "History", "Irkki can keep what you read so /search can find it later.", (*settingsScreen).history},
	}, relayPages()...)
}

func (s *settingsScreen) appearance() {
	a := s.a
	names := appearance.Names(appearance.TerminalCatalog(a.visual.Custom))
	s.choice("Theme", "Colors for the whole interface. The sample below changes as you choose.", names, a.visual.Theme, func(name string) {
		a.visual.Theme = name
		a.applyVisual()
	})
	s.toggle("Use terminal background", "Let your terminal's own background show. This keeps transparency and background images working.",
		func() bool { return !a.visual.ThemeBackground },
		func(on bool) { a.visual.ThemeBackground = !on; a.applyVisual() })
	s.toggle("Classic WeeChat/irssi look", "A flatter layout with borderless panes, a topic bar and a numbered buffer list.",
		func() bool { return a.visual.ClassicLayout }, a.setClassic)
	s.text("Import Ghostty theme", "Type the path to a Ghostty theme file and press Enter to add it to the list.", "", "/path/to/theme", func(path string) error {
		path = strings.TrimSpace(path)
		if path == "" {
			return nil
		}
		if err := a.importTheme(path); err != nil {
			return err
		}
		a.ui.QueueUpdateDraw(func() { s.show(s.current); s.enter() })
		return nil
	})
	sample := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	sample.SetBorder(true).SetTitle(" Sample ")
	sample.SetDrawFunc(func(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
		sample.SetText(a.themeSample())
		return x + 1, y + 1, w - 2, h - 2
	})
	s.extra, s.extraH = sample, 6
}

// themeSample is a few chat lines in the current theme, as tview color tags.
func (a *app) themeSample() string {
	fg := tc(a.palette.Foreground).String()
	dim := tc(appearance.Readable(a.palette.ANSI[8], a.palette)).String()
	accent := a.accentColor().String()
	nick := func(n string) string {
		if !a.visual.ColorChat {
			return "[" + fg + "]" + n
		}
		return "[" + a.nickColor(n).String() + "]" + n
	}
	return fmt.Sprintf("[%s]09:03 %s[%s] late night build is green\n[%s]09:04 [%s]* admin joined #go\n[%s]09:05 %s[%s] you: did you push the fix?\n[%s]09:06 [%s]sam typing...",
		dim, nick("<sam>"), fg, dim, dim, dim, nick("<alice>"), accent, dim, dim)
}

func (s *settingsScreen) chat() {
	a := s.a
	s.toggle("Color chat nicknames", "Give each person's name in the chat their own color.",
		func() bool { return a.visual.ColorChat }, func(on bool) { a.visual.ColorChat = on; a.applyVisual() })
	s.toggle("Color nicklist nicknames", "Color the names in the nick list the same way.",
		func() bool { return a.visual.ColorNicks }, func(on bool) { a.visual.ColorNicks = on; a.applyVisual() })
	s.toggle("Status symbol before nicks", "Put ~ & @ % or + in front of a name to show its channel status.",
		func() bool { return a.visual.ShowModes }, func(on bool) { a.visual.ShowModes = on; a.applyVisual() })
	s.toggle("Expand event bursts", "In Classic, show separate lines for consecutive joins, parts and quits.",
		func() bool { return a.visual.ExpandEvents }, func(on bool) { a.visual.ExpandEvents = on; a.render() })
	s.toggle("Show join/part/quit lines", "Turn this off in busy channels to keep the chat quiet. /events does the same.",
		func() bool { return !a.visual.HideEvents }, func(on bool) { a.visual.HideEvents = !on; a.applyVisual() })
	s.toggle("Show who is typing", "Show \"alice is typing...\" above the input box when the server supports it.",
		func() bool { return a.visual.ShowTyping }, func(on bool) { a.applyTyping(on, a.visual.SendTyping) })
	s.toggle("Tell others when I'm typing", "Let other people see when you are writing a message. Off by default because it reveals your activity.",
		func() bool { return a.visual.SendTyping }, func(on bool) { a.applyTyping(a.visual.ShowTyping, on) })
	s.text("Highlight words", "Words, separated by commas, that mark a message as a mention. Your nickname always counts.",
		strings.Join(a.visual.HighlightKeywords, ", "), "release, incident", func(v string) error {
			a.visual.HighlightKeywords = splitKeywords(v)
			for _, n := range a.networks {
				if n.state != nil {
					n.state.HighlightWords = append([]string(nil), a.visual.HighlightKeywords...)
				}
			}
			return nil
		})
	s.info("Ignore rules are managed with /ignore and /unignore.", 1)
}

func (s *settingsScreen) layout() {
	a := s.a
	if a.classic() {
		s.button("Classic status bar…", "Choose visible fields or a preset.", func() { s.suspend(a.statusDialog) })
	}
	s.toggle("Show buffer list", "The list of networks and channels on the left. Ctrl+B toggles it.",
		func() bool { return a.showBuffers }, func(on bool) { a.showBuffers = on; a.relayout() })
	s.toggle("Show nick list", "The list of people in the channel on the right. Ctrl+U toggles it.",
		func() bool { return a.showNicks }, func(on bool) { a.showNicks = on; a.relayout() })
	width := func(label, hint string, slot int) {
		s.text(label, hint, strconv.Itoa(a.widths[slot]), "10-60", func(v string) error {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || !validWidth(n) {
				return errors.New("Choose a width from 10 to 60 columns")
			}
			a.widths[slot] = n
			a.relayout()
			return nil
		})
	}
	width("Buffer list width", "Columns for the buffer list, from 10 to 60. Press Enter to apply.", 0)
	width("Nick list width", "Columns for the nick list, from 10 to 60. Press Enter to apply.", 1)
	s.toggle("Number buffers", "Show a number beside each buffer so you can jump with Alt+1 to 9.",
		func() bool { return a.visual.ShowNumbers }, func(on bool) { a.visual.ShowNumbers = on; a.relayout() })
	if a.classic() {
		s.button("Catch up channels…", "Choose which channels appear in Catch up across all networks.", func() { s.suspend(a.catchUpFilterDialog) })
		s.toggle("Click status bar to switch buffers", "Open the buffer switcher when you click the status bar. Ctrl+P works either way.",
			func() bool { return !a.visual.DisableStatusSwitcher }, func(on bool) { a.visual.DisableStatusSwitcher = !on })
		s.toggle("Enable Catch up", "Show unread buffers and mentions together in /catchup. Saved lines remain available when off.",
			func() bool { return a.visual.CatchUp }, func(on bool) {
				a.visual.CatchUp = on
				if !on && (a.chrome.panel.kind == panelUnread || a.chrome.panel.kind == panelMentions) {
					a.chrome.panel = classicPanel{}
					a.relayout()
				}
				a.render()
			})
	}
	s.toggle("Show Mentions window", "A buffer that gathers every mention from all networks.",
		func() bool { return !a.visual.HideMentions }, func(on bool) { a.setHideMentions(!on); a.applyVisual() })
	s.toggle("Show Irkki window", "A local buffer for output from /relay, /web and /remote.",
		func() bool { return !a.visual.HideIrkki }, func(on bool) { a.setHideIrkki(!on); a.applyVisual() })
	s.toggle("Merge remote Irkki windows", "Show each relay host's Irkki window in yours. Ctrl+T moves the input between this computer and a host.",
		func() bool { return a.visual.MergeIrkki }, func(on bool) { a.visual.MergeIrkki = on; a.chatCache = nil; a.applyVisual() })
	s.toggle("Show Scripts buffer", "The buffer where Lua scripts are listed and managed.",
		func() bool { return !a.visual.HideScripts }, func(on bool) { a.setHideScripts(!on); a.applyVisual() })
	s.toggle("Make active split pane larger", "In a split view, give the pane you are typing in more room.",
		func() bool { return a.visual.SplitActivePane }, func(on bool) { a.visual.SplitActivePane = on; a.relayout() })
}

var notifyChoices = []struct{ mode, label string }{
	{"off", "Off"},
	{"desktop", "Desktop notification"},
	{"terminal", "Terminal notification (works over SSH)"},
	{"bell", "Terminal bell"},
}

func (s *settingsScreen) notifications() {
	a := s.a
	labels := make([]string, len(notifyChoices))
	current := ""
	for i, c := range notifyChoices {
		labels[i] = c.label
		if c.mode == normalizeNotify(a.visual.Notify) {
			current = c.label
		}
	}
	s.choice("Alerts for mentions and private messages", "Desktop notifications need a notification service. Terminal notifications travel over SSH to your own machine.", labels, current, func(label string) {
		for _, c := range notifyChoices {
			if c.label == label {
				a.visual.Notify = c.mode
			}
		}
	})
	s.info("Alerts fire for mentions and private messages in buffers you are not looking at. Mute a buffer with /mute to silence it.", 2)
}

func (s *settingsScreen) keys() {
	s.button("Edit keyboard shortcuts…", "Opens the key editor. When you close it you come back here.", func() { s.suspend(s.a.keybindingDialog) })
	s.info("Shortcuts are saved in terminal-keybindings.json. Press F2 or type /settings keys at any time.", 2)
}

func (s *settingsScreen) connections() {
	a := s.a
	s.button("Manage connections…", "Opens the connection list, where you add, edit, connect and disconnect.", func() { s.suspend(a.connectionDialog) })
	s.info(fmt.Sprintf("%d connection(s) open. Ctrl+N opens the list from anywhere.", len(a.networks)), 2)
}

func (s *settingsScreen) sharing() {
	a := s.a
	cfg, _ := core.LoadConfig()
	shown := cfg.SharingOrEmpty()
	defaults := core.ResolveSharing(core.SharingSettings{})
	services := []string{"Jirafeau", "Litterbox"}
	var service *tview.DropDown
	var jirafeau, litterbox, privatebin *tview.InputField
	save := func() error {
		_, name := service.GetCurrentOption()
		next := core.SharingSettings{UploadService: name, JirafeauServer: strings.TrimSpace(jirafeau.GetText()), LitterboxServer: strings.TrimSpace(litterbox.GetText()), PrivateBinServer: strings.TrimSpace(privatebin.GetText())}
		if err := core.ValidateSharing(next); err != nil {
			return err
		}
		if a.persist {
			if err := core.SaveSharing(next); err != nil {
				return errors.New("Could not save: " + err.Error())
			}
		}
		s.note = "Saved to config.toml"
		return nil
	}
	service = s.choice("Default upload service", "Which host /share and dropped files use unless you pick another in the upload dialog.", services, core.ResolveSharing(shown).Service, func(string) { s.fail(save()) })
	jirafeau = s.text("Jirafeau server", "Base URL of a Jirafeau install. Blank uses "+defaults.Jirafeau+".", shown.JirafeauServer, defaults.Jirafeau, func(string) error { return save() })
	litterbox = s.text("Litterbox server", "Base URL of a Litterbox install. Blank uses litterbox.catbox.moe.", shown.LitterboxServer, "litterbox.catbox.moe", func(string) error { return save() })
	privatebin = s.text("PrivateBin server", "Where encrypted pastes go. Blank uses "+defaults.PrivateBin+".", shown.PrivateBinServer, defaults.PrivateBin, func(string) error { return save() })
	s.info("These live under [sharing] in config.toml, so a hand edit and this screen agree. Every upload dialog can still pick another host for one send.", 3)
}

func (s *settingsScreen) history() {
	a := s.a
	cfg, _ := core.LoadConfig()
	s.toggle("Save chat history", "Keep messages from direct IRC networks in a local file for /search. A change applies the next time Irkki starts.",
		func() bool { return cfg.HistoryEnabled() }, func(on bool) {
			if a.persist {
				if err := core.SetHistoryEnabled(on); err != nil {
					s.note = "Could not save: " + err.Error()
					return
				}
			}
			s.note = "Saved. This takes effect the next time Irkki starts."
		})
	path, _ := history.DefaultPath()
	s.info("Saved to:\n"+path+"\nOnly you can read the file, and anyone who can read it sees your conversations. Delete it to wipe your history. /search finds what is saved.", 7)
}
