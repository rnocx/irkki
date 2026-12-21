//go:build cgo && !ci

package gioui

import (
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

// bundledFonts are the monospace faces shipped in internal/gioui/fonts.
var bundledFonts = []string{"JetBrains Mono", "Iosevka Term", "Fira Code", "Cascadia Code"}

var settingTabs = []string{"Appearance", "Layout", "Notifications", "Sharing", "History"}

var notifyModes = []string{"off", "desktop", "terminal", "bell"}

// settingsState is the F2 overlay. Every change applies at once and is saved
// to config.toml, where the terminal client reads it too.
type settingsState struct {
	open      bool
	tab       int
	tabBtn    [5]widget.Clickable
	share     sharingForm
	themeBtn  widget.Clickable
	fontBtn   widget.Clickable
	themeList widget.List
	close     widget.Clickable
	sizeDown  widget.Clickable
	sizeUp    widget.Clickable
	keysBtn   widget.Clickable
	wordsBtn  widget.Clickable
	bools     map[string]*widget.Bool
	themes    []string
	catalog   map[string]appearance.Palette
	// Current values.
	theme   string
	font    string
	size    int
	notify  string
	history bool
	note    string
}

// openSettings shows the overlay on a section (a prefix of its name, or "").
func (a *App) openSettings(section string) {
	s := &a.settings
	s.open = true
	s.note = ""
	s.bools = map[string]*widget.Bool{}
	s.themeList.Axis = layout.Vertical
	s.catalog = appearance.Catalog(a.customThemes)
	s.themes = appearance.Names(s.catalog)
	for i, name := range settingTabs {
		if section != "" && strings.HasPrefix(strings.ToLower(name), strings.ToLower(section)) {
			s.tab = i
		}
	}
	if cfg, err := core.LoadConfig(); err == nil || core.MissingProfiles(err) {
		s.notify = cfg.Theme.Notify
		s.history = cfg.HistoryEnabled()
		s.share.load(cfg.SharingOrEmpty())
	} else {
		s.share.load(core.SharingSettings{})
	}
	if s.notify == "" {
		s.notify = "off"
	}
}

func (a *App) closeSettings() {
	a.settings.open = false
	a.wantFocus = true
}

// applyConfig puts saved appearance and layout choices into effect.
func (a *App) applyConfig(cfg core.Config) {
	t := cfg.Theme
	a.customThemes = nil
	for _, c := range t.CustomThemes {
		a.customThemes = append(a.customThemes, appearance.CustomTheme{Name: c.Name, Text: c.Text})
	}
	if t.Name == "" {
		return
	}
	a.themeName = t.Name
	if p, ok := appearance.Catalog(a.customThemes)[t.Name]; ok {
		a.setPalette(p)
	}
	a.showBuffers, a.showNicks, a.showEvents = !t.HideBuffers, !t.HideNicks, !t.HideEvents
	a.colorNicks = t.ColorNicks
	a.notifyMode = normalizeNotify(t.Notify)
	a.loadCatchUp(t)
	a.linkPreviews = cfg.Desktop == nil || !cfg.Desktop.HidePreviews
	a.plainChat = cfg.Desktop != nil && cfg.Desktop.PlainChat
	if d := cfg.Desktop; d != nil {
		if d.SidebarWidth > 0 {
			a.sideW = clampPanel(float32(d.SidebarWidth))
		}
		if d.NicklistWidth > 0 {
			a.nickW = clampPanel(float32(d.NicklistWidth))
		}
	}
	a.individualEvents = cfg.Desktop != nil && cfg.Desktop.IndividualEvents
	a.mgr.Prefs.QuietEvents = cfg.Desktop != nil && cfg.Desktop.QuietEvents
	if d := cfg.Desktop; d != nil {
		if d.FontFile != "" {
			if err := a.loadFontFile(d.FontFile, d.Font); err != nil {
				a.startupNotes = append(a.startupNotes, "The custom font could not be loaded: "+err.Error())
			}
		}
		if d.Font != "" {
			a.setFont(d.Font, d.FontSize)
		} else if d.FontSize > 0 {
			a.setFont(string(monoTypeface), d.FontSize)
		}
	}
}

func (a *App) setPalette(p appearance.Palette) {
	a.col = newColors(p)
	a.th.Palette = material.Palette{Bg: a.col.Bg, Fg: a.col.Fg, ContrastBg: a.col.Accent, ContrastFg: a.col.Bg}
	a.themeName = p.Name
}

func (a *App) setFont(name string, size int) {
	for _, f := range bundledFonts {
		if f == name {
			monoTypeface = font.Typeface(name)
		}
	}
	if a.customFont != "" && name == a.customFont {
		monoTypeface = font.Typeface(name)
	}
	if size >= 10 && size <= 24 {
		chatSize = float32(size)
	}
	for _, n := range a.networks() {
		for _, v := range n.views {
			v.visFor = visKey{}
		}
	}
}

func (a *App) fontSize() int { return int(chatSize + .5) }

// toggle draws a checkbox bound to get/set, applying and saving on change.
func (a *App) toggle(gtx layout.Context, key, label string, get func() bool, set func(bool)) layout.Dimensions {
	s := &a.settings
	b := s.bools[key]
	if b == nil {
		b = new(widget.Bool)
		s.bools[key] = b
	}
	if b.Update(gtx) {
		set(b.Value)
	} else {
		b.Value = get()
	}
	return layout.Inset{Bottom: 8}.Layout(gtx, a.check(b, label))
}

func (a *App) layoutSettings(gtx layout.Context) {
	s := &a.settings
	for i := range s.tabBtn {
		if s.tabBtn[i].Clicked(gtx) {
			s.tab = i
		}
	}
	if s.close.Clicked(gtx) {
		a.closeSettings()
		return
	}
	if s.themeBtn.Clicked(gtx) {
		a.pickFile("a theme", a.importThemeFile)
	}
	if s.fontBtn.Clicked(gtx) {
		a.pickFile("a font", a.useFontFile)
	}
	if s.sizeDown.Clicked(gtx) {
		a.changeFont(string(monoTypeface), a.fontSize()-1)
	}
	if s.sizeUp.Clicked(gtx) {
		a.changeFont(string(monoTypeface), a.fontSize()+1)
	}
	if a.modal(gtx, 680, 50, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.bold(17, a.col.Fg, "Settings").Layout),
			layout.Rigid(spacer(0, 10)),
			layout.Rigid(a.settingsTabs),
			layout.Rigid(spacer(0, 12)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch s.tab {
				case 0:
					return a.settingsAppearance(gtx)
				case 1:
					return a.settingsLayout(gtx)
				case 2:
					return a.settingsNotifications(gtx)
				case 3:
					return a.settingsSharing(gtx)
				}
				return a.settingsHistory(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.note == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 4}.Layout(gtx, a.sans(12, a.col.Muted, s.note).Layout)
			}),
			layout.Rigid(spacer(0, 12)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return rightAlign(gtx, a.button(&s.close, "Close", true))
			}),
		)
	}) {
		a.closeSettings()
	}
}

func (a *App) settingsTabs(gtx layout.Context) layout.Dimensions {
	s := &a.settings
	children := make([]layout.FlexChild, len(settingTabs))
	for i, name := range settingTabs {
		i, name := i, name
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.tabBtn[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					bg, fg := a.col.Panel, a.col.Fg
					if s.tab == i {
						bg, fg = a.col.Selection, a.col.Accent
					}
					return background(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 14, Right: 14, Top: 5, Bottom: 5}.Layout(gtx, a.sans(13, fg, name).Layout)
					})
				})
			})
		})
	}
	return layout.Flex{}.Layout(gtx, children...)
}

// chip is a selectable pill, used for fonts and notification modes.
func (a *App) chip(gtx layout.Context, key, label string, active bool) (clicked bool, dims layout.Dimensions) {
	btn := a.click(key)
	clicked = btn.Clicked(gtx)
	dims = layout.Inset{Right: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			bg, fg := a.col.Panel, a.col.Fg
			if active {
				bg, fg = a.col.Selection, a.col.Accent
			}
			return background(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx, a.sans(13, fg, label).Layout)
			})
		})
	})
	return
}

func (a *App) settingsAppearance(gtx layout.Context) layout.Dimensions {
	s := &a.settings
	cur := a.themeName
	if cur == "" {
		cur = "Irkki"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.bold(13, a.col.Muted, "Theme").Layout),
		layout.Rigid(spacer(0, 6)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(190)
			return material.List(a.th, &s.themeList).Layout(gtx, len(s.themes), func(gtx layout.Context, i int) layout.Dimensions {
				name := s.themes[i]
				p := s.catalog[name]
				btn := a.click("theme:" + name)
				if btn.Clicked(gtx) {
					a.changeTheme(name)
				}
				return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					row := func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8, Right: 8, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return swatch(gtx, p) }),
								layout.Rigid(spacer(10, 0)),
								layout.Flexed(1, a.sans(14, a.col.Fg, name).Layout),
							)
						})
					}
					switch {
					case name == cur:
						return background(gtx, a.col.Selection, 8, row)
					case btn.Hovered():
						return background(gtx, a.col.Hover, 8, row)
					}
					return row(gtx)
				})
			})
		}),
		layout.Rigid(spacer(0, 6)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.button(&s.themeBtn, "Import theme file…", false)),
				layout.Rigid(spacer(10, 0)),
				layout.Flexed(1, a.sans(12, a.col.Muted, "A Ghostty theme file, 64 KiB at most.").Layout),
			)
		}),
		layout.Rigid(spacer(0, 14)),
		layout.Rigid(a.bold(13, a.col.Muted, "Font").Layout),
		layout.Rigid(spacer(0, 6)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			names := append([]string(nil), bundledFonts...)
			if a.customFont != "" {
				names = append(names, a.customFont)
			}
			items := make([]layout.Widget, len(names))
			for i, name := range names {
				name := name
				items[i] = func(gtx layout.Context) layout.Dimensions {
					clicked, dims := a.chip(gtx, "font:"+name, name, string(monoTypeface) == name)
					if clicked {
						a.changeFont(name, a.fontSize())
					}
					return dims
				}
			}
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, a.button(&s.fontBtn, "Choose font file…", false))
			})
			return flow(gtx, items)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.sans(13, a.col.Muted, "Size").Layout),
				layout.Rigid(spacer(12, 0)),
				layout.Rigid(a.button(&s.sizeDown, "−", false)),
				layout.Rigid(spacer(10, 0)),
				layout.Rigid(a.sans(14, a.col.Fg, itoa(a.fontSize())).Layout),
				layout.Rigid(spacer(10, 0)),
				layout.Rigid(a.button(&s.sizeUp, "+", false)),
			)
		}),
	)
}

func (a *App) settingsLayout(gtx layout.Context) layout.Dimensions {
	save := func(f func(*core.ThemeSettings)) { a.saveTheme(f) }
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "buffers", "Show the network and buffer sidebar", func() bool { return a.showBuffers }, func(on bool) {
				a.showBuffers = on
				save(func(t *core.ThemeSettings) { t.HideBuffers = !on })
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "nicks", "Show the nicklist in channels", func() bool { return a.showNicks }, func(on bool) {
				a.showNicks = on
				save(func(t *core.ThemeSettings) { t.HideNicks = !on })
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "events", "Show join, part and quit lines", func() bool { return a.showEvents }, func(on bool) {
				a.showEvents = on
				save(func(t *core.ThemeSettings) { t.HideEvents = !on })
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "groupevents", "Fold runs of join, part and quit lines into one row", func() bool { return !a.individualEvents }, func(on bool) {
				a.individualEvents = !on
				a.saveDesktop(func(d *core.DesktopSettings) { d.IndividualEvents = !on })
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "quiet", "Quiet events: join, part, quit and nick lines only for people who spoke in the last 5 minutes", func() bool { return a.mgr.Prefs.QuietEvents }, a.setQuietEvents)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "colornicks", "Colour nicknames", func() bool { return a.colorNicks }, func(on bool) {
				a.colorNicks = on
				save(func(t *core.ThemeSettings) { t.ColorNicks = on })
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "ircformat", "Show IRC colours and text styles (off draws them as plain text)", func() bool { return !a.plainChat }, func(on bool) {
				a.plainChat = !on
				a.saveDesktop(func(d *core.DesktopSettings) { d.PlainChat = !on })
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "previews", "Offer a preview button on links (nothing loads until you press it)", func() bool { return a.linkPreviews }, a.setLinkPreviews)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "typing-show", "Show who is typing", func() bool { return a.mgr.Prefs.ShowTyping }, func(on bool) {
				a.mgr.Prefs.ShowTyping = on
				a.saveTyping()
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "typing-send", "Tell others when I am typing", func() bool { return a.mgr.Prefs.SendTyping }, func(on bool) {
				a.mgr.Prefs.SendTyping = on
				a.saveTyping()
			})
		}),
		layout.Rigid(spacer(0, 6)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.settings.keysBtn.Clicked(gtx) {
				a.closeSettings()
				a.openKeybindings()
			}
			if a.settings.wordsBtn.Clicked(gtx) {
				a.closeSettings()
				a.openHighlightWords()
			}
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(a.button(&a.settings.keysBtn, "Keyboard shortcuts…", false)),
				layout.Rigid(spacer(8, 0)),
				layout.Rigid(a.button(&a.settings.wordsBtn, "Highlight words and ignores…", false)),
			)
		}),
	)
}

func (a *App) settingsNotifications(gtx layout.Context) layout.Dimensions {
	s := &a.settings
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.bold(13, a.col.Muted, "Alert on mentions and private messages").Layout),
		layout.Rigid(spacer(0, 6)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, len(notifyModes))
			for i, mode := range notifyModes {
				mode := mode
				children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					clicked, dims := a.chip(gtx, "notify:"+mode, mode, s.notify == mode)
					if clicked {
						a.setNotifyMode(mode)
					}
					return dims
				})
			}
			return layout.Flex{}.Layout(gtx, children...)
		}),
		layout.Rigid(a.sans(12, a.col.Muted, "The choice is saved for every Irkki client. Alerts never fire for the buffer you are looking at in a focused window; unread and mention badges always work.").Layout),
	)
}

func (a *App) settingsHistory(gtx layout.Context) layout.Dimensions {
	s := &a.settings
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "history", "Keep a local, searchable log of chat on this computer", func() bool { return s.history }, func(on bool) {
				s.history = on
				if a.mgr.Persist {
					if err := core.SetHistoryEnabled(on); err != nil {
						s.note = err.Error()
						return
					}
				}
				s.note = "The log is opened once per run, so this takes effect the next time Irkki starts."
			})
		}),
		layout.Rigid(a.sans(12, a.col.Muted, "Search it with /search words, optionally from:nick in:#channel net:name.").Layout),
	)
}

func (a *App) changeTheme(name string) {
	p, ok := appearance.Catalog(a.customThemes)[name]
	if !ok {
		return
	}
	a.setPalette(p)
	a.saveTheme(func(t *core.ThemeSettings) { t.Name = name })
}

func (a *App) changeFont(name string, size int) {
	a.setFont(name, size)
	face, px := string(monoTypeface), a.fontSize()
	file := ""
	if face == a.customFont {
		file = a.fontFile
	}
	a.saveDesktop(func(d *core.DesktopSettings) { d.Font, d.FontSize, d.FontFile = face, px, file })
}
