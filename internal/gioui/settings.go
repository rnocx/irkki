//go:build cgo && !ci

package gioui

import (
	"fmt"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

// bundledFonts are the monospace faces shipped in internal/gioui/fonts.
var bundledFonts = []string{"JetBrains Mono", "Iosevka Term", "Fira Code", "Cascadia Code"}

var settingTabs = []string{"Appearance", "Layout", "Sidebar", "Notifications", "Sharing", "History"}

var notifyModes = []string{"off", "desktop", "terminal", "bell"}

// settingsState is the F2 overlay. Every change applies at once and is saved
// to config.toml, where the terminal client reads it too.
type settingsState struct {
	open       bool
	tab        int
	tabBtn     [6]widget.Clickable
	nickPre    widget.Editor
	scroll     widget.Editor
	nickSuf    widget.Editor
	imageBtn   widget.Clickable
	desktopBtn widget.Clickable
	body       widget.List // the open tab's page
	bodyTab    int
	panelH     int // the height the panel may take, in pixels
	share      sharingForm
	themeBtn   widget.Clickable
	fontBtn    widget.Clickable
	themeList  widget.List
	close      widget.Clickable
	sizeDown   widget.Clickable
	sizeUp     widget.Clickable
	keysBtn    widget.Clickable
	wordsBtn   widget.Clickable
	bools      map[string]*widget.Bool
	themes     []string
	catalog    map[string]appearance.Palette
	// Current values.
	theme     string
	font      string
	size      int
	notify    string
	history   bool
	scrollBad bool
	note      string
}

// openSettings shows the overlay on a section (a prefix of its name, or "").
func (a *App) openSettings(section string) {
	s := &a.settings
	s.open = true
	s.note = ""
	s.bools = map[string]*widget.Bool{}
	s.themeList.Axis = layout.Vertical
	for _, e := range []*widget.Editor{&s.nickPre, &s.nickSuf} {
		e.SingleLine, e.MaxLen = true, 4
	}
	s.nickPre.SetText(a.nickPrefix)
	s.scroll.SingleLine, s.scroll.MaxLen = true, 6
	s.scroll.SetText(strconv.Itoa(a.scrollbackNow()))
	s.nickSuf.SetText(a.nickSuffix)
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
	if t.Name != "" {
		a.themeName = t.Name
		if p, ok := appearance.Catalog(a.customThemes)[t.Name]; ok {
			a.setPalette(p)
		}
		a.showBuffers, a.showNicks, a.showEvents = !t.HideBuffers, !t.HideNicks, !t.HideEvents
		a.colorNicks = t.ColorNicks
		a.notifyMode = normalizeNotify(t.Notify)
		a.loadCatchUp(t)
		a.nickPrefix, a.nickSuffix, a.showModes = cleanNickAffix(t.NickPrefix), cleanNickAffix(t.NickSuffix), t.ShowModes
	}
	a.linkPreviews = cfg.Desktop == nil || !cfg.Desktop.HidePreviews
	a.plainChat = cfg.Desktop != nil && cfg.Desktop.PlainChat
	if d := cfg.Desktop; d != nil {
		a.sidebarTabs, a.hideStamps = d.SidebarTabs, d.HideTimestamps
		a.flatNicklist, a.plainNicklist, a.flatNetworks = d.FlatNicklist, d.PlainNicklist, d.FlatNetworkList
		a.compactInput = d.CompactInput
		a.adaptive.image = d.AdaptiveImage
		if d.AdaptivePalette {
			a.adaptive.on, a.adaptive.base = true, a.themeName
			a.refreshAdaptive(true)
		}
		a.hideRows.mentions, a.hideRows.catchup, a.hideRows.saved, a.hideRows.scripts = d.HideMentionsRow, d.HideCatchupRow, d.HideSavedRow, d.HideScriptsRow
		a.hideRows.irkki, a.mergeIrkki = d.HideIrkkiRow, d.MergeIrkki
		a.showNumbers = d.ShowNumbers
		if d.SidebarWidth > 0 {
			a.sideW = clampPanel(float32(d.SidebarWidth))
		}
		if d.NicklistWidth > 0 {
			a.nickW = clampPanel(float32(d.NicklistWidth))
		}
	}
	a.textSize = defaultTextSize // a removed font_size goes back to the default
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
	a.syncMerged()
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
	if size > 0 {
		a.textSize = clampTextSize(size)
	}
	for _, n := range a.networks() {
		for _, v := range n.views {
			v.visFor = visKey{}
		}
	}
}

// fontSize is the text size in effect: the transcript is drawn at it and the
// rest of the interface in proportion.
func (a *App) fontSize() int { return clampTextSize(a.textSize) }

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
	if a.modal(gtx, 680, 50, a.settingsPanel) {
		a.closeSettings()
	}
}

// settingsPanel is the title and tabs, the open tab's page, and Close. The
// page scrolls, so every control stays reachable at large text sizes and in
// short windows.
func (a *App) settingsPanel(gtx layout.Context) layout.Dimensions {
	s := &a.settings
	s.panelH = gtx.Constraints.Max.Y
	if s.bodyTab != s.tab {
		s.bodyTab, s.body.Position = s.tab, layout.Position{}
	}
	var page []layout.Widget
	// A page is a list of small items, so Tab can scroll to each control.
	switch s.tab {
	case 0:
		page = a.settingsAppearance()
	case 1:
		page = a.settingsLayout()
	case 2:
		page = a.settingsSidebar()
	case 3:
		page = a.settingsNotifications()
	case 4:
		page = a.settingsSharing()
	default:
		page = a.settingsHistory()
	}
	header := []layout.Widget{
		a.bold(17, a.col.Fg, "Settings").Layout,
		spacer(0, 10),
		a.settingsTabs,
		spacer(0, 12),
	}
	var footer []layout.Widget
	if s.note != "" {
		footer = append(footer, inset(0, 4, 0, 0, a.sans(12, a.col.Muted, s.note).Layout))
	}
	footer = append(footer, spacer(0, 12), func(gtx layout.Context) layout.Dimensions {
		return rightAlign(gtx, a.button(&s.close, "Close", true))
	})
	return a.headBodyFoot(gtx, header, page, footer, &s.body)
}

func (a *App) settingsTabs(gtx layout.Context) layout.Dimensions {
	s := &a.settings
	children := make([]layout.Widget, len(settingTabs))
	for i, name := range settingTabs {
		i, name := i, name
		children[i] = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.clickable(gtx, &s.tabBtn[i], 14, func(gtx layout.Context) layout.Dimensions {
					bg, fg := a.col.Panel, a.col.Fg
					if s.tab == i {
						bg, fg = a.col.Lit, a.col.LitFg
					}
					return background(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 14, Right: 14, Top: 5, Bottom: 5}.Layout(gtx, a.sans(13, fg, name).Layout)
					})
				})
			})
		}
	}
	return flow(gtx, children)
}

// chip is a selectable pill, used for fonts and notification modes.
func (a *App) chip(gtx layout.Context, key, label string, active bool) (clicked bool, dims layout.Dimensions) {
	btn := a.click(key)
	clicked = btn.Clicked(gtx)
	dims = layout.Inset{Right: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.clickable(gtx, btn, 14, func(gtx layout.Context) layout.Dimensions {
			bg, fg := a.col.Panel, a.col.Fg
			if active {
				bg, fg = a.col.Lit, a.col.LitFg
			}
			return background(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx, a.sans(13, fg, label).Layout)
			})
		})
	})
	return
}

func (a *App) settingsAppearance() []layout.Widget {
	s := &a.settings
	cur := a.themeName
	if cur == "" {
		cur = "Irkki"
	}
	items := []layout.Widget{
		a.bold(13, a.col.Muted, "Theme").Layout,
		spacer(0, 6),
		func(gtx layout.Context) layout.Dimensions {
			// Shorter in a short panel, so the font controls under it stay
			// within reach.
			gtx.Constraints.Max.Y = max(gtx.Dp(80), min(gtx.Dp(190), s.panelH/4))
			return a.list(gtx, &s.themeList, len(s.themes), func(gtx layout.Context, i int) layout.Dimensions {
				name := s.themes[i]
				p := s.catalog[name]
				btn := a.click("theme:" + name)
				if btn.Clicked(gtx) {
					a.changeTheme(name)
				}
				return a.clickable(gtx, btn, 8, func(gtx layout.Context) layout.Dimensions {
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
						return background(gtx, a.col.Lit, 8, row)
					case btn.Hovered():
						return background(gtx, a.col.Hover, 8, row)
					}
					return row(gtx)
				})
			})
		},
		spacer(0, 6),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.button(&s.themeBtn, "Import theme file…", false)),
				layout.Rigid(spacer(10, 0)),
				layout.Flexed(1, a.sans(12, a.col.Muted, "A Ghostty theme file, 64 KiB at most.").Layout),
			)
		},
		spacer(0, 14),
		a.bold(13, a.col.Muted, "Font").Layout,
		spacer(0, 6),
		func(gtx layout.Context) layout.Dimensions {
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
		},
		func(gtx layout.Context) layout.Dimensions {
			step := func(b *widget.Clickable, label, tip string) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := a.button(b, label, false)(gtx)
					a.tooltip(gtx, b, b.Hovered(), tip)
					return d
				})
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.sans(13, a.col.Muted, "Size").Layout),
				layout.Rigid(spacer(12, 0)),
				step(&s.sizeDown, "−", "Smaller text"),
				layout.Rigid(spacer(10, 0)),
				layout.Rigid(a.sans(14, a.col.Fg, itoa(a.fontSize())).Layout),
				layout.Rigid(spacer(10, 0)),
				step(&s.sizeUp, "+", "Larger text"),
			)
		},
		spacer(0, 14),
	}
	return append(items, a.settingsWallpaper()...)
}

// settingsWallpaper is the adaptive palette: colours taken from the desktop
// wallpaper or from an image of your choice.
func (a *App) settingsWallpaper() []layout.Widget {
	s := &a.settings
	note := "Colours come from the desktop wallpaper, checked every 30 seconds. The window itself stays opaque."
	switch {
	case a.adaptive.err != "":
		note = a.adaptive.err
	case a.adaptive.on && a.adaptive.image != "":
		note = "Colours come from " + a.adaptive.image
	}
	return []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "adaptive", "Match the colours to the desktop wallpaper (replaces the theme)", func() bool { return a.adaptive.on }, a.setAdaptive)
		},
		func(gtx layout.Context) layout.Dimensions {
			if s.imageBtn.Clicked(gtx) {
				a.pickFile("a wallpaper image", a.chooseAdaptiveImage)
			}
			if s.desktopBtn.Clicked(gtx) {
				a.adaptive.image = ""
				a.saveDesktop(func(d *core.DesktopSettings) { d.AdaptiveImage = "" })
				a.refreshAdaptive(true)
			}
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(a.button(&s.imageBtn, "Use an image…", false)),
				layout.Rigid(spacer(8, 0)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if a.adaptive.image == "" {
						return layout.Dimensions{}
					}
					return a.button(&s.desktopBtn, "Use the wallpaper", false)(gtx)
				}),
			)
		},
		spacer(0, 4),
		a.sans(12, a.col.Muted, note).Layout,
	}
}

func (a *App) settingsLayout() []layout.Widget {
	save := func(f func(*core.ThemeSettings)) { a.saveTheme(f) }
	items := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "buffers", "Show the network and buffer sidebar", func() bool { return a.showBuffers }, func(on bool) {
				a.showBuffers = on
				save(func(t *core.ThemeSettings) { t.HideBuffers = !on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "nicks", "Show the nicklist in channels", func() bool { return a.showNicks }, func(on bool) {
				a.showNicks = on
				save(func(t *core.ThemeSettings) { t.HideNicks = !on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "events", "Show join, part and quit lines", func() bool { return a.showEvents }, func(on bool) {
				a.showEvents = on
				save(func(t *core.ThemeSettings) { t.HideEvents = !on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "groupevents", "Fold runs of join, part and quit lines into one row", func() bool { return !a.individualEvents }, func(on bool) {
				a.individualEvents = !on
				a.saveDesktop(func(d *core.DesktopSettings) { d.IndividualEvents = !on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "quiet", "Quiet events: join, part, quit and nick lines only for people who spoke in the last 5 minutes", func() bool { return a.mgr.Prefs.QuietEvents }, a.setQuietEvents)
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "colornicks", "Colour nicknames", func() bool { return a.colorNicks }, func(on bool) {
				a.colorNicks = on
				save(func(t *core.ThemeSettings) { t.ColorNicks = on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "groupnicks", "Group the nicklist by rank (Owners, Operators, Voiced, Users)", func() bool { return !a.flatNicklist }, func(on bool) {
				a.flatNicklist = !on
				a.saveDesktop(func(d *core.DesktopSettings) { d.FlatNicklist = !on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "colornicklist", "Colour nicknames in the nicklist", func() bool { return !a.plainNicklist }, func(on bool) {
				a.plainNicklist = !on
				a.saveDesktop(func(d *core.DesktopSettings) { d.PlainNicklist = !on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "compactinput", "Compact input: a one-line IRC-style prompt with a status line", func() bool { return a.compactInput }, func(on bool) {
				a.compactInput = on
				a.saveDesktop(func(d *core.DesktopSettings) { d.CompactInput = on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "ircformat", "Show IRC colours and text styles (off draws them as plain text)", func() bool { return !a.plainChat }, func(on bool) {
				a.plainChat = !on
				a.saveDesktop(func(d *core.DesktopSettings) { d.PlainChat = !on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "previews", "Offer a preview button on links (nothing loads until you press it)", func() bool { return a.linkPreviews }, a.setLinkPreviews)
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "typing-show", "Show who is typing", func() bool { return a.mgr.Prefs.ShowTyping }, func(on bool) {
				a.mgr.Prefs.ShowTyping = on
				a.saveTyping()
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "typing-send", "Tell others when I am typing", func() bool { return a.mgr.Prefs.SendTyping }, func(on bool) {
				a.mgr.Prefs.SendTyping = on
				a.saveTyping()
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "stamps", "Show a timestamp before each line", func() bool { return !a.hideStamps }, func(on bool) {
				a.hideStamps = !on
				a.saveDesktop(func(d *core.DesktopSettings) { d.HideTimestamps = !on })
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, "modes", "Show the speaker's status symbol (~ & @ % +) before the nick", func() bool { return a.showModes }, func(on bool) {
				a.showModes = on
				save(func(t *core.ThemeSettings) { t.ShowModes = on })
			})
		},
		a.nickAffixes,
		a.scrollbackRow,
		spacer(0, 6),
		func(gtx layout.Context) layout.Dimensions {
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
		},
	}
	return items
}

// nickAffixes edits nick_prefix and nick_suffix, the text around a speaker's
// nick in the transcript.
func (a *App) nickAffixes(gtx layout.Context) layout.Dimensions {
	s := &a.settings
	edit := func(e *widget.Editor, dst *string, apply func(*core.ThemeSettings, string)) {
		for {
			ev, ok := e.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok {
				v := cleanNickAffix(e.Text())
				*dst = v
				a.saveTheme(func(t *core.ThemeSettings) { apply(t, v) })
			}
		}
	}
	edit(&s.nickPre, &a.nickPrefix, func(t *core.ThemeSettings, v string) { t.NickPrefix = v })
	edit(&s.nickSuf, &a.nickSuffix, func(t *core.ThemeSettings, v string) { t.NickSuffix = v })
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(a.sans(13, a.col.Fg, "Around the nick: before").Layout),
			layout.Rigid(spacer(8, 0)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return fixedWidth(gtx, gtx.Dp(70), a.field(&s.nickPre, "<"))
			}),
			layout.Rigid(spacer(12, 0)),
			layout.Rigid(a.sans(13, a.col.Fg, "after").Layout),
			layout.Rigid(spacer(8, 0)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return fixedWidth(gtx, gtx.Dp(70), a.field(&s.nickSuf, ">"))
			}),
		)
	})
}

// settingsSidebar holds the sidebar mode and which rows sit above the networks.
func (a *App) settingsSidebar() []layout.Widget {
	// set applies at once; save runs later, off the window goroutine.
	row := func(key, label string, get func() bool, set func(bool), save func(bool, *core.DesktopSettings)) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return a.toggle(gtx, key, label, get, func(on bool) {
				set(on)
				a.saveDesktop(func(d *core.DesktopSettings) { save(on, d) })
			})
		}
	}
	return []layout.Widget{
		row("tabs", "Open one network at a time: the others fold to their name (off lists every network's buffers)",
			func() bool { return a.sidebarTabs },
			func(on bool) { a.sidebarTabs = on },
			func(on bool, d *core.DesktopSettings) { d.SidebarTabs = on }),
		row("flatnets", "List a connection's networks level with it, not indented under it",
			func() bool { return a.flatNetworks },
			func(on bool) { a.flatNetworks = on },
			func(on bool, d *core.DesktopSettings) { d.FlatNetworkList = on }),
		row("numbers", "Number the buffers, as /go and the number shortcuts count them",
			func() bool { return a.showNumbers },
			func(on bool) { a.showNumbers = on },
			func(on bool, d *core.DesktopSettings) { d.ShowNumbers = on }),
		spacer(0, 4),
		a.bold(13, a.col.Muted, "Rows above the networks").Layout,
		spacer(0, 6),
		row("row-irkki", "Irkki",
			func() bool { return !a.hideRows.irkki },
			func(on bool) { a.hideRows.irkki = !on; a.syncMerged() },
			func(on bool, d *core.DesktopSettings) { d.HideIrkkiRow = !on }),
		row("row-mentions", "Mentions",
			func() bool { return !a.hideRows.mentions },
			func(on bool) { a.hideRows.mentions = !on },
			func(on bool, d *core.DesktopSettings) { d.HideMentionsRow = !on }),
		row("row-catchup", "Catch up",
			func() bool { return !a.hideRows.catchup },
			func(on bool) { a.hideRows.catchup = !on },
			func(on bool, d *core.DesktopSettings) { d.HideCatchupRow = !on }),
		row("row-saved", "Saved",
			func() bool { return !a.hideRows.saved },
			func(on bool) { a.hideRows.saved = !on },
			func(on bool, d *core.DesktopSettings) { d.HideSavedRow = !on }),
		row("row-scripts", "Script windows",
			func() bool { return !a.hideRows.scripts },
			func(on bool) { a.hideRows.scripts = !on },
			func(on bool, d *core.DesktopSettings) { d.HideScriptsRow = !on }),
		row("merge-irkki", "Show relay hosts' Irkki windows in mine",
			func() bool { return a.mergeIrkki },
			func(on bool) { a.mergeIrkki = on; a.syncMerged() },
			func(on bool, d *core.DesktopSettings) { d.MergeIrkki = on }),
		a.sans(12, a.col.Muted, "A hidden view stays reachable with its key (Mentions: Ctrl+Shift+M) and its slash command (/go Irkki, /mentions, /catchup, /saved, /script).").Layout,
	}
}

func (a *App) settingsNotifications() []layout.Widget {
	s := &a.settings
	return []layout.Widget{
		a.bold(13, a.col.Muted, "Alert on mentions and private messages").Layout,
		spacer(0, 6),
		func(gtx layout.Context) layout.Dimensions {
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
		},
		a.sans(12, a.col.Muted, "The choice is saved for every Irkki client. Alerts never fire for the buffer you are looking at in a focused window; unread and mention badges always work.").Layout,
	}
}

func (a *App) settingsHistory() []layout.Widget {
	s := &a.settings
	return []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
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
		},
		a.sans(12, a.col.Muted, "Search it with /search words, optionally from:nick in:#channel net:name.").Layout,
	}
}

func (a *App) changeTheme(name string) {
	p, ok := appearance.Catalog(a.customThemes)[name]
	if !ok {
		return
	}
	if a.adaptive.on {
		// Choosing a theme by hand ends the wallpaper palette.
		a.adaptive.on = false
		a.adaptive.seq++
		a.saveDesktop(func(d *core.DesktopSettings) { d.AdaptivePalette = false })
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

// scrolled lays out widgets one under another in a list that scrolls when the
// panel is shorter than they are; reserve is the height in dp the panel needs
// for everything around the list.
func (a *App) scrolled(gtx layout.Context, list *widget.List, items []layout.Widget, reserve unit.Dp) layout.Dimensions {
	list.Axis = layout.Vertical
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(reserve), gtx.Dp(120))
	return material.List(a.th, list).Layout(gtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
		return items[i](gtx)
	})
}

// scrollbackNow is the per-buffer line limit in effect.
func (a *App) scrollbackNow() int {
	if a.mgr.Prefs.Scrollback > 0 {
		return a.mgr.Prefs.Scrollback
	}
	return core.DefaultDesktopScrollback
}

// applyScrollback sets the per-buffer limit, trims buffers that hold more and
// forgets the cached row lists. Caller holds the manager lock.
func (a *App) applyScrollback(n int) {
	a.mgr.SetScrollback(n)
	for _, net := range a.networks() {
		for _, v := range net.views {
			v.visFor = visKey{}
		}
	}
}

// scrollbackRow edits scrollback_lines: how many lines each buffer keeps.
// A value outside the range is not applied and the note says why.
func (a *App) scrollbackRow(gtx layout.Context) layout.Dimensions {
	s := &a.settings
	for {
		ev, ok := s.scroll.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(s.scroll.Text()))
		if err != nil || n < core.MinScrollback || n > core.MaxScrollback {
			s.scrollBad = true
			continue
		}
		s.scrollBad = false
		if n != a.scrollbackNow() {
			a.applyScrollback(n)
			a.saveDesktop(func(d *core.DesktopSettings) { d.ScrollbackLines = n })
		}
	}
	note := fmt.Sprintf("Lines kept per buffer, %d to %d. Lowering it drops the oldest lines now; more lines use more memory.", core.MinScrollback, core.MaxScrollback)
	col := a.col.Muted
	if s.scrollBad {
		note, col = fmt.Sprintf("Enter a whole number from %d to %d; the current limit stays.", core.MinScrollback, core.MaxScrollback), a.col.ANSI[1]
	}
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(a.sans(13, a.col.Fg, "Scrollback: lines kept per buffer").Layout),
					layout.Rigid(spacer(8, 0)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return fixedWidth(gtx, gtx.Dp(90), a.field(&s.scroll, "10000"))
					}),
				)
			}),
			layout.Rigid(a.sans(12, col, note).Layout),
		)
	})
}
