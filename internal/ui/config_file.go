package ui

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/rnocx/irkki/internal/core"
)

// settingsButton is the cogwheel. It offers the settings window and the
// config file, for the things settings does not cover.
func (v *view) settingsButton(icon fyne.Resource) *widget.Button {
	var b *widget.Button
	b = iconButton(icon, func() {
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(b)
		pos.Y += b.Size().Height
		v.settingsMenu(pos)
	})
	return b
}

func (v *view) settingsMenu(pos fyne.Position) {
	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Open settings", v.showSettings),
		fyne.NewMenuItem("Catch up channels", v.catchSettingsDialog),
		fyne.NewMenuItem("Open config file", v.openConfigFile),
	)
	widget.ShowPopUpMenuAtPosition(menu, v.w.Canvas(), pos)
}

// openConfigFile opens config.toml in the system's editor, creating it first
// when there is none. Irkki picks up changes when it is saved.
func (v *view) openConfigFile() {
	path, err := core.ConfigPath()
	if err == nil {
		if _, statErr := os.Stat(path); statErr != nil {
			err = core.UpdateConfig(func(*core.Config) error { return nil })
		}
	}
	if err == nil {
		err = openInEditor(path)
	}
	if err != nil {
		v.flashStatus("Could not open the config file: " + err.Error())
	}
}

func openInEditor(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-t", path) // the default text editor
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return fyne.CurrentApp().OpenURL(&url.URL{Scheme: "file", Path: filepath.ToSlash(path)})
	}
	go cmd.Wait()
	return nil
}

// watchConfig re-reads config.toml whenever it changes on disk, so edits made
// in an editor take effect without a restart.
func (s *workspace) watchConfig() {
	path, err := core.ConfigPath()
	if err != nil {
		return
	}
	stamp := func() (time.Time, int64) {
		if info, err := os.Stat(path); err == nil {
			return info.ModTime(), info.Size()
		}
		return time.Time{}, -1
	}
	seenAt, seenSize := stamp()
	go func() {
		for range time.Tick(2 * time.Second) {
			at, size := stamp()
			if at.Equal(seenAt) && size == seenSize {
				continue
			}
			seenAt, seenSize = at, size
			fyne.Do(s.reloadConfig)
		}
	}()
}

// reloadConfig applies what the config file controls to every open view.
// A file that does not parse is ignored until it does.
func (s *workspace) reloadConfig() {
	cfg, err := core.LoadConfig()
	if err != nil {
		if s.active != nil {
			s.active.view.flashStatus("config.toml has an error and was not reloaded: " + err.Error())
		}
		return
	}
	s.loadCatchUp(cfg.Theme)
	prefix, suffix := cleanNickAffix(cfg.Theme.NickPrefix), cleanNickAffix(cfg.Theme.NickSuffix)
	words := cfg.HighlightKeywords

	for _, n := range s.networks {
		v := n.view
		if cfg.HighlightKeywords != nil && !slices.Equal(v.highlightWords, words) {
			v.highlightWords = append([]string(nil), words...)
		}
		if v.nickPrefix != prefix || v.nickSuffix != suffix || v.showModes != cfg.Theme.ShowModes {
			v.nickPrefix, v.nickSuffix, v.showModes = prefix, suffix, cfg.Theme.ShowModes
			if v.target != "" {
				v.render()
			}

		}
	}
	if s.active != nil {
		first := s.active.view
		current := activePalette.Name
		if cfg.Theme.Name != "" && (cfg.Theme.Name != current || customThemesChanged(first.customThemes, cfg.Theme.CustomThemes)) {
			first.reloadTheme(cfg)
		}
	}
	s.refreshTree()
}

func customThemesChanged(have []customTheme, want []core.CustomTheme) bool {
	if len(have) != len(want) {
		return true
	}
	for i := range have {
		if have[i].Name != want[i].Name || have[i].Text != want[i].Text {
			return true
		}
	}
	return false
}

// reloadTheme switches to the theme the config file names, with its custom
// themes. The font and size stay as they are.
func (v *view) reloadTheme(cfg core.Config) {
	var custom []customTheme
	for _, c := range cfg.Theme.CustomThemes {
		custom = append(custom, customTheme{Name: c.Name, Text: c.Text})
	}
	if v.workspace != nil {
		for _, n := range v.workspace.networks {
			n.view.customThemes = append([]customTheme(nil), custom...)
		}
	}
	v.customThemes = custom
	if cfg.Theme.Name == "Adaptive wallpaper" {
		return
	}
	chosen, ok := themeCatalog(custom)[cfg.Theme.Name]
	if !ok {
		v.flashStatus("config.toml names an unknown theme: " + cfg.Theme.Name)
		return
	}
	v.app.Preferences().SetString("themeName", cfg.Theme.Name)
	v.applyAppearance(chosen, activeFont, activeFontSize)
	v.refreshAdaptive(true)
}

// saveConfiguration writes config.toml and state.toml now and says where. The
// desktop client saves as you go, so this is mostly a way to see the paths and
// to recreate a file that was deleted.
func (v *view) saveConfiguration() {
	if v.workspace != nil {
		for _, n := range v.workspace.networks {
			n.view.saveBufferState()
		}
	} else {
		v.saveBufferState()
	}
	path, err := core.ConfigPath()
	if err == nil {
		err = core.UpdateConfig(func(*core.Config) error { return nil })
	}
	if err != nil {
		v.append("Server", "Could not save the configuration: "+err.Error())
		v.flashStatus("Could not save the configuration: " + err.Error())
		return
	}
	v.append("Server", "Configuration saved to "+path)
	v.flashStatus("Configuration saved")
}
