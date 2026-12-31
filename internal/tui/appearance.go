package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"hash/fnv"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type visualSettings struct {
	ThemeBackground        bool // Use the palette background instead of the terminal background.
	Theme                  string
	Custom                 []appearance.CustomTheme
	ColorNicks, ColorChat  bool
	Widths                 [2]int // buffer and nick list columns; zero means default
	HideBuffers, HideNicks bool
	CatchUpMode            string
	CatchUpChannels        []core.CatchUpChannel
	CatchUp                bool
	StatusFields           string
	DisableStatusSwitcher  bool // Clicks on the Classic status bar do not open the buffer switcher.
	ExpandEvents           bool // Show each event separately in Classic.
	HideEvents             bool // hide join/part/quit lines
	HideMentions           bool // hide the virtual Mentions window
	HideScripts            bool // hide the virtual Scripts buffer from the buffer list
	HideIrkki              bool // hide the virtual Irkki window
	MergeIrkki             bool // show remote Irkki windows in this one
	ShowNumbers            bool // number the rows of the buffer list
	ShowTyping, SendTyping bool // show who is typing; tell others when we are (off by default)
	SplitHorizontal        bool // stack split panes top-to-bottom instead of side-by-side
	SplitRatio             int  // primary pane share, from 20 to 80
	SplitActivePane        bool // optionally make the active split pane larger
	ClassicLayout          bool // WeeChat/irssi-style borderless layout
	HighlightKeywords      []string
	Notify                 string // off (default), desktop, terminal or bell
	NickPrefix, NickSuffix string // text around a nick in chat (config file only)
	ShowModes              bool   // put a nick's highest status symbol before it
	IgnoreRules            []string
}

func visualPath() (string, error) {
	dir, e := os.UserConfigDir()
	return filepath.Join(dir, "irkki", "terminal-appearance.json"), e
}
func defaultVisual() visualSettings {
	return visualSettings{
		Theme: "Irkki", ThemeBackground: true, ColorNicks: true,
		ColorChat: true, ShowTyping: true, ClassicLayout: true,
	}
}

func (a *app) loadVisual() {
	a.visual = defaultVisual()
	cfg, err := core.LoadConfig()
	if err == nil {
		a.bufferLayouts = cfg.BufferLayouts
		if cfg.ScriptKeys != nil {
			a.studio.keys = cfg.ScriptKeys
		}
		a.studio.hidden = cfg.HideScriptStatus
		a.visual.IgnoreRules = append([]string(nil), cfg.IgnoreRules...)
	}
	if err == nil && cfg.Theme.Name != "" {
		t := cfg.Theme
		a.visual.Theme = t.Name
		a.visual.ThemeBackground = t.ThemeBackground
		a.visual.ColorNicks = t.ColorNicks
		a.visual.ColorChat = t.ColorChat
		a.visual.HideBuffers = t.HideBuffers
		a.visual.HideNicks = t.HideNicks
		a.visual.HideEvents = t.HideEvents
		a.visual.CatchUp = t.CatchUp
		a.visual.CatchUpMode = t.CatchUpMode
		a.visual.CatchUpChannels = t.CatchUpChannels
		a.visual.StatusFields = t.StatusFields
		a.visual.DisableStatusSwitcher = t.DisableStatusSwitcher
		a.visual.ExpandEvents = t.ExpandEvents
		a.visual.HideMentions = t.HideMentions
		a.visual.HideScripts = t.HideScripts
		a.visual.HideIrkki = t.HideIrkki
		a.visual.MergeIrkki = t.MergeIrkki
		a.visual.ShowNumbers = t.ShowNumbers
		a.visual.ShowTyping = t.ShowTyping
		a.visual.SendTyping = t.SendTyping
		a.visual.Notify = t.Notify
		a.visual.NickPrefix, a.visual.NickSuffix, a.visual.ShowModes = t.NickPrefix, t.NickSuffix, t.ShowModes
		a.visual.SplitHorizontal = t.SplitHorizontal
		a.visual.SplitRatio = t.SplitRatio
		a.visual.SplitActivePane = t.SplitActivePane
		a.visual.ClassicLayout = t.ClassicLayout
		a.visual.Widths = t.Widths
		for _, custom := range t.CustomThemes {
			a.visual.Custom = append(a.visual.Custom, appearance.CustomTheme{Name: custom.Name, Text: custom.Text})
		}
	} else if p, e := visualPath(); e == nil {
		if data, e := os.ReadFile(p); e == nil {
			json.Unmarshal(data, &a.visual)
		}
	}
	if err == nil && cfg.HighlightKeywords != nil {
		a.visual.HighlightKeywords = append([]string(nil), cfg.HighlightKeywords...)
	}
	for i := range a.widths {
		if validWidth(a.visual.Widths[i]) {
			a.widths[i] = a.visual.Widths[i]
		}
	}
	if a.visual.SplitRatio >= 20 && a.visual.SplitRatio <= 80 {
		a.splitRatio = a.visual.SplitRatio
	}
	a.splitHorizontal = a.visual.SplitHorizontal
	a.showBuffers, a.showNicks = !a.visual.HideBuffers, !a.visual.HideNicks
	a.relayout()
	a.applyVisual()
}
func tc(c color.Color) tcell.Color {
	r, g, b, _ := c.RGBA()
	return tcell.NewRGBColor(int32(r>>8), int32(g>>8), int32(b>>8))
}
func (a *app) applyVisual() {
	a.chatCache = nil
	p, ok := appearance.TerminalCatalog(a.visual.Custom)[a.visual.Theme]
	if !ok {
		p = appearance.DefaultPalette
	}
	if a.classic() && p == appearance.DefaultPalette {
		p.Background = color.NRGBA{16, 21, 29, 255}
		p.Foreground = color.NRGBA{225, 232, 239, 255}
		p.Accent = color.NRGBA{121, 227, 194, 255}
		p.Selection = color.NRGBA{37, 68, 76, 255}
		p.ANSI[1] = color.NRGBA{255, 157, 175, 255}
		p.ANSI[3] = color.NRGBA{246, 203, 130, 255}
		p.ANSI[8] = color.NRGBA{146, 166, 185, 255}
	}
	a.palette = p
	if a.visual.Theme == appearance.TerminalTheme && !appearance.TerminalDetected() && a.persist {
		a.message("This terminal didn't report its colors, so the Terminal theme is using stock ones.")
	}
	a.themePrimitive(a.pages)
	boxes := []*tview.Box{a.tree.Box, a.chat.Box, a.nicks.Box, a.status.Box, a.connectionBanner.Box, a.input.Box}
	if a.splitChat != nil {
		// Theme the whole view: it is outside the layout until a split
		// opens, so the walk over the pages above does not reach it.
		a.themePrimitive(a.splitChat)
		boxes = append(boxes, a.splitChat.Box)
	}
	for _, box := range boxes {
		box.SetBackgroundColor(a.backgroundColor()).SetBorderColor(a.accentColor()).SetTitleColor(tc(p.Foreground))
	}
	if a.classic() && a.visual.ThemeBackground && p.Name == "Irkki" {
		side := tcell.NewHexColor(0x141c26)
		a.tree.SetBackgroundColor(side)
		a.nicks.SetBackgroundColor(side)
	}
	a.chat.SetTextColor(tc(p.Foreground))
	a.nicks.SetTextColor(tc(p.Foreground))
	a.status.SetTextColor(a.accentColor())
	a.connectionBanner.SetTextColor(tc(appearance.Readable(p.ANSI[1], p)))
	field, _ := a.editorStyles(false)
	a.input.SetLabelStyle(a.normalStyle().Foreground(a.accentColor())).SetTextStyle(field)
	a.tree.SetGraphicsColor(a.accentColor())
	a.render()
}
func (a *app) saveVisual() {
	if !a.persist {
		return
	}
	e := core.UpdateConfig(func(cfg *core.Config) error {
		cfg.HighlightKeywords = append([]string(nil), a.visual.HighlightKeywords...)
		cfg.IgnoreRules = append([]string(nil), a.visual.IgnoreRules...)
		cfg.Theme = core.ThemeSettings{
			Name: a.visual.Theme, ThemeBackground: a.visual.ThemeBackground,
			ColorNicks: a.visual.ColorNicks, ColorChat: a.visual.ColorChat,
			HideBuffers: a.visual.HideBuffers, HideNicks: a.visual.HideNicks,
			CatchUp: a.visual.CatchUp, CatchUpMode: a.visual.CatchUpMode, CatchUpChannels: a.visual.CatchUpChannels,
			StatusFields: a.visual.StatusFields, DisableStatusSwitcher: a.visual.DisableStatusSwitcher, ExpandEvents: a.visual.ExpandEvents, HideEvents: a.visual.HideEvents, HideMentions: a.visual.HideMentions, HideScripts: a.visual.HideScripts, HideIrkki: a.visual.HideIrkki, MergeIrkki: a.visual.MergeIrkki,
			ShowNumbers: a.visual.ShowNumbers, ShowTyping: a.visual.ShowTyping,
			SendTyping: a.visual.SendTyping, Notify: a.visual.Notify, NickPrefix: a.visual.NickPrefix, NickSuffix: a.visual.NickSuffix, ShowModes: a.visual.ShowModes, SplitHorizontal: a.visual.SplitHorizontal,
			SplitRatio: a.visual.SplitRatio, SplitActivePane: a.visual.SplitActivePane, ClassicLayout: a.visual.ClassicLayout,
			Widths: a.visual.Widths,
		}
		for _, custom := range a.visual.Custom {
			cfg.Theme.CustomThemes = append(cfg.Theme.CustomThemes, core.CustomTheme{Name: custom.Name, Text: custom.Text})
		}
		return nil
	})
	if e != nil {
		a.message(e.Error())
	}
}
func (a *app) appearanceDialog() {
	form := tview.NewForm()
	catalog := appearance.TerminalCatalog(a.visual.Custom)
	names := appearance.Names(catalog)
	index := 0
	for i, name := range names {
		if name == a.visual.Theme {
			index = i
		}
	}
	theme := tview.NewDropDown().SetLabel("Theme ").SetOptions(names, nil).SetCurrentOption(index)
	path := tview.NewInputField().SetLabel("Import Ghostty theme path ")
	nicks := tview.NewCheckbox().SetLabel("Color nicklist nicknames ").SetChecked(a.visual.ColorNicks)
	background := tview.NewCheckbox().SetLabel("Use terminal background ").SetChecked(!a.visual.ThemeBackground)
	chat := tview.NewCheckbox().SetLabel("Color chat nicknames ").SetChecked(a.visual.ColorChat)
	events := tview.NewCheckbox().SetLabel("Show join/part/quit lines ").SetChecked(!a.visual.HideEvents)
	mentions := tview.NewCheckbox().SetLabel("Show Mentions window ").SetChecked(!a.visual.HideMentions)
	scripts := tview.NewCheckbox().SetLabel("Show Scripts buffer ").SetChecked(!a.visual.HideScripts)
	console := tview.NewCheckbox().SetLabel("Show Irkki window ").SetChecked(!a.visual.HideIrkki)
	modes := tview.NewCheckbox().SetLabel("Show status symbol before nicks (~ @ % +) ").SetChecked(a.visual.ShowModes)
	classic := tview.NewCheckbox().SetLabel("Classic WeeChat/irssi look ").SetChecked(a.visual.ClassicLayout)
	for _, item := range []tview.FormItem{theme, classic, nicks, chat, modes, events, mentions, scripts, console, background, path} {
		form.AddFormItem(item)
	}
	form.AddButton("Apply", func() {
		_, a.visual.Theme = theme.GetCurrentOption()
		a.visual.ColorNicks = nicks.IsChecked()
		a.visual.ColorChat = chat.IsChecked()
		a.visual.ShowModes = modes.IsChecked()
		a.visual.HideEvents = !events.IsChecked()
		a.setHideMentions(!mentions.IsChecked())
		a.setHideScripts(!scripts.IsChecked())
		a.setHideIrkki(!console.IsChecked())
		a.visual.ThemeBackground = !background.IsChecked()
		a.dismiss()
		a.setClassic(classic.IsChecked())
		a.saveVisual()
	}).AddButton("Import", func() {
		if err := a.importTheme(path.GetText()); err != nil {
			a.message(err.Error())
			return
		}
		a.dismiss()
	}).AddButton("Keys", func() { a.dismiss(); a.keybindingDialog() }).AddButton("Cancel", a.dismiss)
	a.modal("Appearance (font and opacity belong to your terminal)", form)
}
func (a *app) nickColor(nick string) tcell.Color {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(nick)))
	slots := []int{2, 3, 4, 5, 6, 9, 13}
	return tc(appearance.Readable(a.palette.ANSI[slots[int(h.Sum32())%len(slots)]], a.palette))
}
func (a *app) formatted(text string) string {
	return a.formattedOn(text, a.backgroundColor())
}
func (a *app) formattedOn(text string, background tcell.Color) string {
	var out strings.Builder
	for _, span := range appearance.Parse(text) {
		s := span.Style
		// tview's generic attribute reset does not clear tcell's separate
		// underline style. Explicit off flags prevent formatting leaking to later
		// spans, nicknames, and lines; lowercase flags then enable intended styles.
		flags := "BUILDSR"
		if s.Bold {
			flags += "b"
		}
		if s.Italic {
			flags += "i"
		}
		if s.Underline {
			flags += "u"
		}
		if s.Strike {
			flags += "s"
		}
		if s.Reverse {
			flags += "r"
		}
		ink := appearance.Color(s.FG, a.palette.Foreground, a.palette)
		fg := tc(ink)
		bg := background
		if s.BG != "" && s.BG != "i99" {
			bg = tc(appearance.Color(s.BG, a.palette.Background, a.palette))
		}
		fmt.Fprintf(&out, "[%s:%s:%s]%s[-:-:BUILDSR]", fg.String(), bg.String(), flags, terminalLinks(clean(span.Text), a.linkColor(ink, bg, s.Underline), fg.String()))
	}
	return out.String()
}

// linkColor is the tag color for links in text drawn as ink on bg, or empty if
// the theme has none that stands out. Text that is underlined already keeps its
// underline, so a link in it needs no other mark then.
func (a *app) linkColor(ink color.Color, bg tcell.Color, underlined bool) string {
	under := a.palette.Background
	if r, g, b := bg.RGB(); r >= 0 {
		under = color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
	}
	if c, ok := a.palette.LinkColor(under, color.NRGBAModel.Convert(ink).(color.NRGBA)); ok {
		return tc(c).String()
	}
	if underlined {
		return tc(ink).String()
	}
	return ""
}

// nickFull is how a speaker's name reads: nick_prefix and nick_suffix from the
// config file around it, and with show_modes their highest status symbol first.
// With neither prefix nor suffix set, brackets give the usual <nick>.
func (a *app) nickFull(nick string, brackets bool) string {
	mode := ""
	if a.visual.ShowModes && a.nickCtx.n != nil && a.nickCtx.n.state != nil {
		if p := a.nickCtx.n.state.Roster.Prefix(a.nickCtx.name, nick); p != "" {
			mode = core.HighestPrefix(p)
		}
	}
	prefix, suffix := a.visual.NickPrefix, a.visual.NickSuffix
	if prefix == "" && suffix == "" && brackets {
		prefix, suffix = "<", ">"
	}
	return prefix + mode + nick + suffix
}

func (a *app) chatText(text string) string { return a.chatTextLocked(text, otr.LockNone) }

// chatTextLocked is chatText with the padlock for the line, if it has one.
func (a *app) chatTextLocked(text string, lock otr.Lock) string {
	if strings.HasPrefix(text, "<") {
		if end := strings.Index(text, "> "); end > 1 {
			nick := text[1:end]
			shown := a.nickFull(nick, true)
			if a.visual.ColorChat {
				return "[" + a.nickColor(nick).String() + "::BUILDSR]" + tview.Escape(clean(shown)) + "[-:-:BUILDSR] " + a.lockGlyph(lock) + a.formatted(text[end+2:])
			}
			text = shown + " " + a.lockGlyph(lock) + text[end+2:]
		}
	}
	return a.formatted(text)
}

func (a *app) normalStyle() tcell.Style {
	return tcell.StyleDefault.Foreground(tc(a.palette.Foreground)).Background(a.backgroundColor())
}
func (a *app) selectedStyle() tcell.Style {
	return tcell.StyleDefault.Foreground(tc(a.palette.Foreground)).Background(tc(a.palette.Selection))
}

// alertStyle marks rows that hold a mention: bold, in the theme's red.
func (a *app) alertStyle(selected bool) tcell.Style {
	style := a.normalStyle()
	if selected {
		style = a.selectedStyle()
	}
	return style.Foreground(tc(appearance.Readable(a.palette.ANSI[1], a.palette))).Bold(true)
}

// flagNode colours a tree row when it (or something below it) was mentioned.
func (a *app) flagNode(node *tview.TreeNode, highlights int) *tview.TreeNode {
	if highlights > 0 {
		node.SetTextStyle(a.alertStyle(false)).SetSelectedTextStyle(a.alertStyle(true))
	}
	return node
}
func (a *app) styleNode(node *tview.TreeNode) *tview.TreeNode {
	return node.SetTextStyle(a.normalStyle()).SetSelectedTextStyle(a.selectedStyle())
}
func (a *app) rankColor(slot int) tcell.Color {
	if slot < 0 {
		return tc(appearance.Readable(a.palette.ANSI[8], a.palette))
	}
	if appearance.Contrast(a.palette.Background, color.NRGBA{255, 255, 255, 255}) > appearance.Contrast(a.palette.Background, color.NRGBA{0, 0, 0, 255}) {
		slot += 8
	}
	return tc(appearance.Readable(a.palette.ANSI[slot], a.palette))
}

func (a *app) editorStyles(form bool) (tcell.Style, tcell.Style) {
	bg, style := a.palette.Background, a.normalStyle()
	if form {
		bg, style = a.palette.Selection, a.selectedStyle()
	}
	value, hint := appearance.FieldColors(a.palette, bg)
	return style.Foreground(tc(value)), style.Foreground(tc(hint))
}

func (a *app) themePrimitive(p tview.Primitive) {
	if p == nil {
		return
	}
	normal, selected := a.normalStyle(), a.selectedStyle()
	bg, fg, accent := a.backgroundColor(), tc(a.palette.Foreground), a.accentColor()
	box := func(b *tview.Box) { b.SetBackgroundColor(bg).SetBorderColor(accent).SetTitleColor(fg) }
	input := func(i *tview.InputField, form bool) {
		field, hint := a.editorStyles(form)
		box(i.Box)
		i.SetLabelStyle(normal.Foreground(accent)).SetFieldStyle(field).SetPlaceholderStyle(hint).SetAutocompleteStyles(bg, normal, selected)
	}
	switch w := p.(type) {
	case *tview.Box:
		// Bare boxes are used as spacers and would otherwise stay tview's black.
		box(w)
	case *tview.Pages:
		box(w.Box)
		for _, name := range w.GetPageNames(false) {
			a.themePrimitive(w.GetPage(name))
		}
	case *tview.Flex:
		box(w.Box)
		for i := 0; i < w.GetItemCount(); i++ {
			a.themePrimitive(w.GetItem(i))
		}
	case *tview.Form:
		box(w.Box)
		field, hint := a.editorStyles(true)
		w.SetLabelColor(accent).SetFieldStyle(field).SetButtonStyle(selected).SetButtonActivatedStyle(normal.Foreground(tc(a.palette.Background)).Background(accent)).SetButtonDisabledStyle(normal.Foreground(tc(a.palette.ANSI[8])))
		for i := 0; i < w.GetFormItemCount(); i++ {
			item := w.GetFormItem(i)
			// tview overwrites the field style at draw time but leaves
			// placeholder backgrounds untouched.
			switch v := item.(type) {
			case *tview.InputField:
				input(v, true)
			case *tview.TextArea:
				a.themePrimitive(v)
				v.SetPlaceholderStyle(hint)
			default:
				a.themePrimitive(item)
			}
		}
	case *tview.Button:
		box(w.Box)
		w.SetStyle(normal.Foreground(accent)).SetActivatedStyle(selected).SetDisabledStyle(normal.Foreground(tc(a.palette.ANSI[8])))
	case *composer:
		box(w.Box)
		field, _ := a.editorStyles(false)
		w.SetLabelStyle(normal.Foreground(accent)).SetTextStyle(field).SetSelectedStyle(selected)
	case *tview.InputField:
		input(w, false)
	case *tview.DropDown:
		box(w.Box)
		w.SetLabelStyle(normal.Foreground(accent)).SetFieldStyle(selected).SetFocusedStyle(normal.Foreground(tc(a.palette.Background)).Background(accent)).SetListStyles(normal.Background(tc(a.palette.Background)), selected.Foreground(tc(appearance.Readable(a.palette.Foreground, a.palette)))).SetPrefixStyle(selected).SetDisabledStyle(normal.Foreground(tc(a.palette.ANSI[8])))
	case *tview.Checkbox:
		box(w.Box)
		w.SetLabelStyle(normal.Foreground(accent)).SetUncheckedStyle(selected).SetCheckedStyle(selected.Foreground(accent)).SetActivatedStyle(normal.Foreground(tc(a.palette.Background)).Background(accent))
	case *tview.TextArea:
		box(w.Box)
		field, hint := a.editorStyles(false)
		w.SetTextStyle(field).SetSelectedStyle(selected).SetLabelStyle(normal.Foreground(accent)).SetPlaceholderStyle(hint)
	case *tview.TextView:
		box(w.Box)
		w.SetTextStyle(normal)
	case *tview.List:
		// A list's default styles carry tview's own black background, which shows
		// as a dark band behind every row on any other theme.
		box(w.Box)
		w.SetMainTextStyle(normal).SetSecondaryTextStyle(normal.Foreground(accent)).SetShortcutStyle(normal.Foreground(accent)).SetSelectedStyle(selected)
	case *tview.TreeView:
		box(w.Box)
		w.SetGraphicsColor(accent)
		if root := w.GetRoot(); root != nil {
			root.Walk(func(node, parent *tview.TreeNode) bool { a.styleNode(node); return true })
		}
	}
}

func (a *app) accentColor() tcell.Color { return tc(appearance.Readable(a.palette.Accent, a.palette)) }

func (a *app) backgroundColor() tcell.Color {
	// The terminal theme leaves the background to the terminal, which keeps
	// transparency and background images working.
	if a.visual.ThemeBackground && a.visual.Theme != appearance.TerminalTheme {
		return tc(a.palette.Background)
	}
	return tcell.ColorDefault
}

// setHideMentions shows or hides the Mentions window, moving off it first if
// it is the one on screen.
func (a *app) setHideMentions(hide bool) {
	a.visual.HideMentions = hide
	if hide && isMentions(a.selected) && len(a.networks) > 0 {
		a.selected = selection{a.networks[0], "Server"}
	}
}

// setHideIrkki shows or hides the Irkki window, moving off it first if open.
func (a *app) setHideIrkki(hide bool) {
	if hide {
		a.dropTarget()
	}
	a.visual.HideIrkki = hide
	if !hide {
		return
	}
	if isConsole(a.splitSelection) {
		a.splitSelection, a.splitActive = selection{}, false
		a.relayout()
	}
	if isConsole(a.selected) && len(a.networks) > 0 {
		a.view(a.selected).Draft = a.input.GetText()
		a.selected = selection{a.networks[0], "Server"}
		a.input.SetText(a.view(a.selected).Draft)
	}
}

// setHideScripts shows or hides the Scripts buffer, leaving it first if open.
func (a *app) setHideScripts(hide bool) {
	a.visual.HideScripts = hide
	if hide && isScripts(a.selected) {
		a.leaveScripts()
	}
}

// importTheme reads a Ghostty theme file, adds it to the custom themes and
// makes it the current one.
func (a *app) importTheme(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	data, e := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	f.Close()
	if e != nil || len(data) > 64<<10 {
		return errors.New("Theme must be at most 64 KiB")
	}
	name := filepath.Base(path)
	if _, e := appearance.ParseTheme(name, string(data)); e != nil {
		return e
	}
	if len(a.visual.Custom) >= 20 {
		return errors.New("Custom theme limit reached (20)")
	}
	a.visual.Custom = append(a.visual.Custom, appearance.CustomTheme{Name: name, Text: string(data)})
	a.visual.Theme = name
	a.applyVisual()
	a.saveVisual()
	return nil
}
