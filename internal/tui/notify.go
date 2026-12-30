package tui

import (
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/desktopnotify"
)

// Alerts for mentions and private messages. They are off until turned on, and
// leave the transcript alone: nothing here is ever sent to a server.

const alertGap = 2 * time.Second // at most one alert in this span, so a busy channel is not a flood

func normalizeNotify(mode string) string {
	switch mode {
	case "desktop", "terminal", "bell":
		return mode
	}
	return "off"
}

// alert is called for each new unread mention or private message.
func (a *app) alert(n *network, buffer string, e core.Entry) {
	if core.IsWeeChatBackend(n.profile.Backend) && !n.profile.WeeChat.AllowsAlert(n.metadata[buffer], e.Highlight) {
		return
	}
	mode := normalizeNotify(a.visual.Notify)
	if mode == "off" || e.Kind != core.EventNone || n.closed.Has(n.state.Roster, buffer) || n.profile.BufferFlag(n.state.Roster, buffer, core.FlagMute) {
		return
	}
	if now := time.Now(); now.Sub(n.lastAlert) < alertGap {
		return
	} else {
		n.lastAlert = now
	}
	body := clean(e.Text)
	if r := []rune(body); len(r) > 200 {
		body = string(r[:200]) + "..."
	}
	title := buffer
	if n.profile.Backend == "irkki" {
		title = n.bufferLabel(buffer)
	}
	a.raiseAlert(mode, n.profile.Name+" · "+title, body)
}

func (a *app) raiseAlert(mode, title, body string) {
	switch mode {
	case "desktop":
		go func() {
			if err := desktopnotify.Native(title, body); err != nil {
				a.post(func() { a.message("Desktop notification failed: " + err.Error() + ". Try /notify terminal.") })
			}
		}()
	case "terminal":
		a.writeTerminal(desktopnotify.Terminal(title, body, os.Getenv))
	case "bell":
		a.writeTerminal(desktopnotify.Bell)
	}
}

func (a *app) writeTerminal(seq string) {
	if term.IsTerminal(int(os.Stdout.Fd())) {
		_, _ = os.Stdout.WriteString(seq)
	}
}

// notifyCommand handles /notify [off|desktop|terminal|bell|test].
func (a *app) notifyCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "/notify") {
		return false
	}
	current := normalizeNotify(a.visual.Notify)
	if len(fields) == 1 {
		a.message("Alerts: " + current + ". Use /notify off|desktop|terminal|bell|test")
		return true
	}
	arg := strings.ToLower(fields[1])
	switch arg {
	case "off", "desktop", "terminal", "bell":
		a.visual.Notify = arg
		a.saveVisual()
		a.message("Alerts: " + arg)
		if arg != "off" {
			a.raiseAlert(arg, "Irkki", "Alerts are on")
		}
	case "test":
		if current == "off" {
			a.message("Alerts are off. Turn them on first: /notify desktop")
			break
		}
		a.raiseAlert(current, "Irkki", "This is a test alert")
	default:
		a.message("Usage: /notify off|desktop|terminal|bell|test")
	}
	return true
}
