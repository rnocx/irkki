//go:build cgo && !ci

package gioui

import "github.com/rnocx/irkki/internal/core"

// saveTheme writes the shared [theme] table. The table only counts once it has
// a name, so an untouched config gets the default name.
func (a *App) saveTheme(change func(*core.ThemeSettings)) {
	if !a.mgr.Persist {
		return
	}
	go func() {
		err := core.UpdateConfig(func(cfg *core.Config) error {
			if cfg.Theme.Name == "" {
				cfg.Theme = defaultTheme()
				cfg.Theme.Name = "Irkki"
			}
			change(&cfg.Theme)
			return nil
		})
		if err != nil {
			a.update(func() { a.localNotice("Settings were not saved: " + err.Error()) })
		}
	}()
}

// defaultTheme is what the terminal client starts with when nothing is saved.
func defaultTheme() core.ThemeSettings {
	return core.ThemeSettings{Name: "Irkki", ThemeBackground: true, ColorNicks: true, ColorChat: true, ShowTyping: true, ClassicLayout: true}
}

func (a *App) saveTyping() {
	show, send := a.mgr.Prefs.ShowTyping, a.mgr.Prefs.SendTyping
	a.saveTheme(func(t *core.ThemeSettings) { t.ShowTyping, t.SendTyping = show, send })
}

// saveDesktop writes the [desktop] table, which only this client reads.
func (a *App) saveDesktop(change func(*core.DesktopSettings)) {
	if !a.mgr.Persist {
		return
	}
	go func() {
		err := core.UpdateConfig(func(cfg *core.Config) error {
			if cfg.Desktop == nil {
				cfg.Desktop = &core.DesktopSettings{}
			}
			change(cfg.Desktop)
			return nil
		})
		if err != nil {
			a.update(func() { a.localNotice("Settings were not saved: " + err.Error()) })
		}
	}()
}
