//go:build cgo && !ci

package gioui

import (
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/desktopnotify"
	"github.com/rnocx/irkki/internal/session"
)

// Alerts for mentions and private messages follow the saved [theme] notify
// mode, the same one the terminal client uses: off, desktop, terminal or bell.
// A graphical client has no terminal of its own, so "terminal" and "bell" write
// to the terminal Irkki was started from, if there is one.

const alertGap = 2 * time.Second // a busy channel is not a flood

func normalizeNotify(mode string) string {
	switch mode {
	case "desktop", "terminal", "bell":
		return mode
	}
	return "off"
}

// onAlert is the session callback for a new unread mention or private message.
// The manager only raises it for unread lines, so the focused, visible buffer
// never gets here; the check below also covers a focus change racing the line.
func (a *App) onAlert(sn *session.Network, buffer string, e core.Entry) {
	mode := normalizeNotify(a.notifyMode)
	if mode == "off" || e.Kind != core.EventNone || a.demo {
		return
	}
	n := a.netOf(sn)
	if n.Closed.Has(n.State.Roster, buffer) || a.viewing(n, buffer) {
		return
	}
	now := time.Now()
	if now.Sub(n.lastAlert) < alertGap {
		return
	}
	n.lastAlert = now
	body := stripFormatting(e.Text)
	if r := []rune(body); len(r) > 200 {
		body = string(r[:200]) + "..."
	}
	a.raiseAlert(mode, n.Profile.Name+" · "+buffer, body)
}

// viewing reports whether the buffer is on screen in a focused window.
func (a *App) viewing(n *network, buffer string) bool {
	return a.mgr.Focused && a.sel.net == n && n != nil && n.State.Roster.Same(a.sel.name, buffer)
}

func (a *App) raiseAlert(mode, title, body string) {
	if a.notifier != nil {
		a.notifier(mode, title, body)
		return
	}
	switch mode {
	case "desktop":
		go func() {
			if err := desktopnotify.Native(title, body); err != nil {
				a.update(func() { a.localNotice("Desktop notification failed: " + err.Error()) })
			}
		}()
	case "terminal", "bell":
		if !term.IsTerminal(int(os.Stdout.Fd())) {
			return
		}
		if mode == "bell" {
			_, _ = os.Stdout.WriteString(desktopnotify.Bell)
		} else {
			_, _ = os.Stdout.WriteString(desktopnotify.Terminal(title, body, os.Getenv))
		}
	}
}

func (a *App) setNotifyMode(mode string) {
	mode = normalizeNotify(mode)
	a.notifyMode = mode
	a.settings.notify = mode
	a.saveTheme(func(t *core.ThemeSettings) { t.Notify = mode })
}

// notifyCommand handles /notify [off|desktop|terminal|bell|test].
func (a *App) notifyCommand(fields []string) {
	current := normalizeNotify(a.notifyMode)
	if len(fields) == 0 {
		a.localNotice("Alerts: " + current + ". Use /notify off|desktop|terminal|bell|test")
		return
	}
	switch arg := strings.ToLower(fields[0]); arg {
	case "off", "desktop", "terminal", "bell":
		a.setNotifyMode(arg)
		a.localNotice("Alerts: " + arg)
		if arg != "off" {
			a.raiseAlert(arg, "Irkki", "Alerts are on")
		}
	case "test":
		if current == "off" {
			a.localNotice("Alerts are off. Turn them on first: /notify desktop")
			return
		}
		a.raiseAlert(current, "Irkki", "This is a test alert")
	default:
		a.localNotice("Usage: /notify [off|desktop|terminal|bell|test]")
	}
}
