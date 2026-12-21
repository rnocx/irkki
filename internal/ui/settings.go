package ui

import (
	"encoding/json"
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/version"
	"github.com/rnocx/irkki/internal/windowfx"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

func (v *view) showSettings() {
	custom := append([]customTheme(nil), v.customThemes...)
	catalog := themeCatalog(custom)
	themeOptions := func() []string { return append(catalogNames(catalog), "Adaptive wallpaper") }
	themes := widget.NewSelect(themeOptions(), nil)
	themes.SetSelected(activePalette.Name)
	imported := widget.NewLabel("")
	imported.Wrapping = fyne.TextWrapWord
	importButton := flatButton("[import theme]", func() {
		picker := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			if reader == nil {
				return
			}
			defer reader.Close()
			data, err := boundedRead(reader, 64<<10)
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			name := "Custom: " + reader.URI().Name()
			parsed, err := parseTheme(name, string(data))
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			replaced := false
			for i, c := range custom {
				if c.Name == name {
					custom[i].Text = string(data)
					replaced = true
					break
				}
			}
			if !replaced {
				if len(custom) >= 20 {
					dialog.ShowError(fmt.Errorf("up to 20 custom themes can be saved"), v.w)
					return
				}
				custom = append(custom, customTheme{Name: name, Text: string(data)})
			}
			catalog[name] = parsed
			themes.Options = themeOptions()
			themes.Refresh()
			themes.SetSelected(name)
			imported.SetText("Imported " + reader.URI().Name() + " · Save to apply")
		}, v.w)
		showFilePicker(picker, v.w)
	})
	removeTheme := flatButton("[remove]", func() {
		name := themes.Selected
		kept := custom[:0]
		for _, c := range custom {
			if c.Name != name {
				kept = append(kept, c)
			}
		}
		custom = kept
		delete(catalog, name)
		themes.Options = themeOptions()
		themes.Refresh()
		themes.SetSelected("Irkki")
	})
	themes.OnChanged = func(name string) {
		if strings.HasPrefix(name, "Custom: ") {
			removeTheme.Enable()
		} else {
			removeTheme.Disable()
		}
	}
	themes.OnChanged(themes.Selected)
	wallpaperPath := v.app.Preferences().String("adaptiveImage")
	autoWallpaper := widget.NewCheck("Use the current desktop wallpaper automatically", nil)
	autoWallpaper.SetChecked(wallpaperPath == "")
	imageName := widget.NewLabel("Current desktop wallpaper")
	imageName.Truncation = fyne.TextTruncateEllipsis
	if wallpaperPath != "" {
		imageName.SetText(filepath.Base(wallpaperPath))
	}
	chooseImage := flatButton("[choose image]", func() {
		picker := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			if reader == nil {
				return
			}
			defer reader.Close()
			if reader.URI().Scheme() != "file" {
				dialog.ShowError(fmt.Errorf("choose a local wallpaper image"), v.w)
				return
			}
			wallpaperPath = reader.URI().Path()
			imageName.SetText(reader.URI().Name())
			autoWallpaper.SetChecked(false)
		}, v.w)
		picker.SetFilter(storage.NewExtensionFileFilter([]string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic", ".heif"}))
		showFilePicker(picker, v.w)
	})
	wallpaperOptions := container.NewVBox(autoWallpaper, container.NewBorder(nil, nil, nil, chooseImage, imageName), widget.NewLabel("Colors update when the wallpaper changes. Image stays on this device."))
	themeChanged := themes.OnChanged
	themes.OnChanged = func(name string) {
		themeChanged(name)
		if name == "Adaptive wallpaper" {
			wallpaperOptions.Show()
		} else {
			wallpaperOptions.Hide()
		}
	}
	themes.OnChanged(themes.Selected)
	font, fontPath := activeFont, v.fontPath
	fontName := widget.NewLabel("Built-in monospace")
	fontName.Truncation = fyne.TextTruncateEllipsis
	if font != nil {
		fontName.SetText(filepath.Base(fontPath))
	} else if fontPath != "" {
		fontName.SetText("Font unavailable; using built-in monospace")
	}
	fontChoices := append(append([]string(nil), bundledFontNames...), "Custom file")
	fontChoice := widget.NewSelect(fontChoices, nil)
	initialChoice := v.app.Preferences().StringWithFallback("fontChoice", "Built-in Mono")
	if fontPath != "" {
		initialChoice = "Custom file"
	}
	fontChoice.SetSelected(initialChoice)
	if initialChoice != "Custom file" {
		fontName.SetText(initialChoice)
	}
	fontChoice.OnChanged = func(name string) {
		if name == "Custom file" {
			return
		}
		resource, err := bundledFont(name)
		if err != nil {
			dialog.ShowError(err, v.w)
			return
		}
		font = resource
		fontPath = ""
		fontName.SetText(name)
	}
	chooseFont := flatButton("[choose font]", func() {
		picker := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			if reader == nil {
				return
			}
			defer reader.Close()
			data, err := boundedRead(reader, 10<<20)
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			resource, err := fontResource(reader.URI().Name(), data)
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			if reader.URI().Scheme() != "file" {
				dialog.ShowError(fmt.Errorf("choose a local font file"), v.w)
				return
			}
			font, fontPath = resource, reader.URI().Path()
			fontChoice.SetSelected("Custom file")
			fontName.SetText(reader.URI().Name())
		}, v.w)
		picker.SetFilter(storage.NewExtensionFileFilter([]string{".ttf", ".otf"}))
		showFilePicker(picker, v.w)
	})
	resetFont := flatButton("[default]", func() {
		font = nil
		fontPath = ""
		fontName.SetText("Built-in monospace")
		fontChoice.SetSelected("Built-in Mono")
	})
	size := widget.NewSlider(10, 24)
	size.Step = 1
	size.SetValue(float64(activeFontSize))
	sizeLabel := widget.NewLabel(fmt.Sprintf("%.0f pt", size.Value))
	size.OnChanged = func(n float64) { sizeLabel.SetText(fmt.Sprintf("%.0f pt", n)) }
	sample := widget.NewLabel("00:00 <nick> The quick brown fox 0123456789")
	sample.TextStyle.Monospace = true
	appearance := container.NewVBox(widget.NewForm(widget.NewFormItem("Theme", container.NewBorder(nil, nil, nil, container.NewHBox(importButton, removeTheme), themes)), widget.NewFormItem("Chat font", fontChoice), widget.NewFormItem("Custom chat font", container.NewBorder(nil, nil, nil, container.NewHBox(chooseFont, resetFont), fontName)), widget.NewFormItem("Size", container.NewBorder(nil, nil, nil, sizeLabel, size))), imported, wallpaperOptions, sample, widget.NewLabel("Fonts apply to chat, input and nicknames. Interface labels use the desktop font.\nGhostty themes · local TTF/OTF fonts · changes apply on Save"))
	opacity := widget.NewSlider(40, 100)
	opacity.Step = 1
	opacity.SetValue(windowfx.Clamp(v.app.Preferences().FloatWithFallback("opacity", 1)) * 100)
	opacityLabel := widget.NewLabel(fmt.Sprintf("%.0f%%", opacity.Value))
	opacity.OnChanged = func(n float64) { opacityLabel.SetText(fmt.Sprintf("%.0f%%", n)) }
	opacityInfo := widget.NewLabel("Whole-window opacity. Applies on Save.")
	if !windowfx.Supported(v.w) {
		opacity.Disable()
		opacityInfo.SetText("Whole-window opacity is unavailable on this display.")
	}
	appearance.Add(widget.NewForm(widget.NewFormItem("Opacity", container.NewBorder(nil, nil, nil, opacityLabel, opacity))))
	appearance.Add(opacityInfo)
	highlights := widget.NewEntry()
	highlights.SetText(strings.Join(v.highlightWords, ", "))
	notify := widget.NewCheck("Desktop alerts for mentions and private messages", nil)
	notify.SetChecked(v.notifications)
	stamps := widget.NewCheck("Show timestamps", nil)
	stamps.SetChecked(v.timestamps)
	ignored := widget.NewEntry()
	ignored.SetText(strings.Join(v.ignoreRules, ", "))
	quiet := widget.NewCheck("Quiet join/part/quit/nick events (recent speakers only)", nil)
	quiet.SetChecked(v.quietEvents)
	eventMode := widget.NewSelect(eventModes, nil)
	eventMode.SetSelected(v.eventMode())
	showModes := widget.NewCheck("Show a nick's highest status (~ @ % +) before the name in chat", nil)
	showModes.SetChecked(v.showModes)
	showTyping := widget.NewCheck("Show who is typing", nil)
	showTyping.SetChecked(v.showTyping())
	sendTyping := widget.NewCheck("Tell others when I'm typing", nil)
	sendTyping.SetChecked(v.sendTyping())
	unified := widget.NewCheck("Use unified network and buffer sidebar", nil)
	unified.SetChecked(v.app.Preferences().BoolWithFallback("unifiedSidebar", true))
	flatNetworks := widget.NewCheck("List a connection's networks beside it, not under it", nil)
	flatNetworks.SetChecked(v.app.Preferences().Bool("flatNetworkList"))
	mentionsRow := widget.NewCheck("Show Mentions as a row in the network list", nil)
	mentionsRow.SetChecked(v.app.Preferences().BoolWithFallback("mentionsInList", true))
	scriptsRow := widget.NewCheck("Show Scripts as a row in the network list", nil)
	scriptsRow.SetChecked(v.app.Preferences().BoolWithFallback("scriptsInList", true))
	groupNicks := widget.NewCheck("Group nicklist by rank", nil)
	groupNicks.SetChecked(v.groupNicks)
	colorNicks := widget.NewCheck("Color nicknames in the nicklist", nil)
	colorNicks.SetChecked(v.colorNicklist)
	chat := container.NewVBox(unified, flatNetworks, mentionsRow, scriptsRow, flatButton("Catch up channels", v.catchSettingsDialog), groupNicks, colorNicks, widget.NewForm(widget.NewFormItem("Ignored nicks / masks", ignored)), widget.NewForm(widget.NewFormItem("IRC events", eventMode)), quiet, showModes, showTyping, sendTyping, widget.NewForm(widget.NewFormItem("Highlight words", highlights)), notify, stamps, widget.NewLabel("History and drafts remain in this session.\nAlerts apply outside the current view."))
	keys, saveKeys := v.keybindingPanel()
	sharing, readSharing := v.sharingPanel()
	tabs := container.NewAppTabs(container.NewTabItem("Appearance", appearance), container.NewTabItem("Chat", chat), container.NewTabItem("Sharing", sharing), container.NewTabItem("Keybindings", keys))
	build := widget.NewLabel(version.Get().String())
	build.Wrapping = fyne.TextWrapWord
	build.Importance = widget.LowImportance
	content := container.NewBorder(nil, container.NewVBox(widget.NewSeparator(), build), nil, nil, tabs)
	form := dialog.NewCustomConfirm("Settings", "Save", "Cancel", content, func(ok bool) {
		if !ok {
			return
		}
		if fontChoice.Selected == "Custom file" && (fontPath == "" || font == nil) {
			dialog.ShowError(fmt.Errorf("choose a font file or a bundled font preset"), v.w)
			return
		}
		if themes.Selected == "Adaptive wallpaper" && !autoWallpaper.Checked && wallpaperPath == "" {
			dialog.ShowError(fmt.Errorf("choose a wallpaper image or enable automatic detection"), v.w)
			return
		}
		if err := saveKeys(); err != nil {
			dialog.ShowError(err, v.w)
			return
		}
		v.colorNicklist = colorNicks.Checked
		v.app.Preferences().SetBool("colorNicklist", v.colorNicklist)
		v.groupNicks = groupNicks.Checked
		v.app.Preferences().SetBool("groupNicks", v.groupNicks)
		v.ignoreRules = nil
		for _, rule := range strings.Split(ignored.Text, ",") {
			rule = strings.TrimSpace(rule)
			if rule != "" && len(rule) <= 128 && len(v.ignoreRules) < 100 {
				v.ignoreRules = append(v.ignoreRules, rule)
			}
		}
		v.quietEvents = quiet.Checked
		v.showModes = showModes.Checked
		v.app.Preferences().SetBool("showModes", v.showModes)
		if v.eventMode() != eventMode.Selected {
			v.setEventMode(eventMode.Selected)
		}
		v.setTypingPrefs(showTyping.Checked, sendTyping.Checked)
		v.app.Preferences().SetString("ignoreRules", strings.Join(v.ignoreRules, ","))
		v.app.Preferences().SetBool("quietEvents", v.quietEvents)
		v.highlightWords = strings.Split(highlights.Text, ",")
		v.notifications = notify.Checked
		v.timestamps = stamps.Checked
		v.fontPath = fontPath
		v.customThemes = custom
		p := v.app.Preferences()
		p.SetBool("unifiedSidebar", unified.Checked)
		if v.workspace != nil {
			v.workspace.setUnified(unified.Checked)
			v.workspace.setFlatNetworks(flatNetworks.Checked)
			v.workspace.setMentionsRow(mentionsRow.Checked)
			v.workspace.setScriptsRow(scriptsRow.Checked)
		}
		p.SetString("highlightWords", highlights.Text)
		p.SetBool("notifications", v.notifications)
		p.SetBool("timestamps", v.timestamps)
		p.SetString("themeName", themes.Selected)
		sharingSettings := readSharing()
		sharingErr := core.ValidateSharing(sharingSettings)
		if sharingErr != nil {
			dialog.ShowError(fmt.Errorf("Sharing settings were not saved. %w", sharingErr), v.w)
		}
		if err := core.UpdateConfig(func(cfg *core.Config) error {
			if sharingErr == nil {
				cfg.Sharing = &sharingSettings
			}
			cfg.HighlightKeywords = splitHighlightWords(highlights.Text)
			cfg.Theme.Name = themes.Selected
			cfg.Theme.ShowModes = showModes.Checked
			cfg.Theme.CustomThemes = nil
			for _, customTheme := range custom {
				cfg.Theme.CustomThemes = append(cfg.Theme.CustomThemes, core.CustomTheme{Name: customTheme.Name, Text: customTheme.Text})
			}
			return nil
		}); err != nil {
			dialog.ShowError(err, v.w)
		}
		if autoWallpaper.Checked {
			p.SetString("adaptiveImage", "")
		} else {
			p.SetString("adaptiveImage", wallpaperPath)
		}
		p.SetString("fontPath", fontPath)
		p.SetString("fontChoice", fontChoice.Selected)
		p.SetFloat("opacity", opacity.Value/100)
		if windowfx.Supported(v.w) {
			if err := windowfx.Apply(v.w, opacity.Value/100); err != nil {
				dialog.ShowError(err, v.w)
			}
		}
		p.SetFloat("fontSize", size.Value)
		encoded, _ := json.Marshal(custom)
		p.SetString("customThemes", string(encoded))
		if v.workspace != nil {
			for _, n := range v.workspace.networks {
				other := n.view
				other.colorNicklist = v.colorNicklist
				other.groupNicks = v.groupNicks
				other.highlightWords = append([]string(nil), v.highlightWords...)
				other.ignoreRules = append([]string(nil), v.ignoreRules...)
				other.quietEvents = v.quietEvents

				other.showModes = v.showModes
				other.notifications = v.notifications
				other.timestamps = v.timestamps
				other.fontPath = fontPath
				other.customThemes = append([]customTheme(nil), custom...)
			}
		}
		chosen := catalog[themes.Selected]
		if themes.Selected == "Adaptive wallpaper" {
			chosen = activePalette
			chosen.Name = "Adaptive wallpaper"
		}
		v.applyAppearance(chosen, font, float32(size.Value))
		v.refreshAdaptive(true)
	}, v.w)
	form.Resize(fyne.NewSize(720, 480))
	form.Show()
}

func splitHighlightWords(text string) []string {
	var words []string
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' }) {
		if word = strings.TrimSpace(word); word != "" {
			words = append(words, word)
		}
	}
	return words
}
