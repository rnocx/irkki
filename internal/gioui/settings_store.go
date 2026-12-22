//go:build cgo && !ci

package gioui

import (
	"sync"

	"github.com/rnocx/irkki/internal/core"
)

// saveQueue runs config writes one at a time, in the order they were asked
// for. Each write reads the file, changes one key and writes it back, so
// separate goroutines could finish out of order and leave the older value.
type saveQueue struct {
	mu      sync.Mutex
	pending []func()
	running bool
	idle    *sync.Cond
}

func (q *saveQueue) add(f func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.idle == nil {
		q.idle = sync.NewCond(&q.mu)
	}
	q.pending = append(q.pending, f)
	if !q.running {
		q.running = true
		go q.run()
	}
}

func (q *saveQueue) run() {
	for {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.running = false
			q.idle.Broadcast()
			q.mu.Unlock()
			return
		}
		f := q.pending[0]
		q.pending = q.pending[1:]
		q.mu.Unlock()
		f()
	}
}

// wait blocks until every queued write has finished.
func (q *saveQueue) wait() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for q.running {
		q.idle.Wait()
	}
}

// saveTheme writes the shared [theme] table. The table only counts once it has
// a name, so an untouched config gets the default name.
func (a *App) saveTheme(change func(*core.ThemeSettings)) {
	if !a.mgr.Persist {
		return
	}
	a.saves.add(func() {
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
	})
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
	a.saves.add(func() {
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
	})
}
