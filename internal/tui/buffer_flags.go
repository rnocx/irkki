package tui

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
)

// eventsHidden reports whether join, part and quit lines are hidden in sel:
// everywhere by the global setting, or in this buffer alone.
func (a *app) eventsHidden(sel selection) bool {
	if a.visual.HideEvents {
		return true
	}
	return sel.n != nil && sel.n.state != nil && sel.n.profile.BufferFlag(sel.n.state.Roster, sel.name, core.FlagHideEvents)
}

// setBufferFlag turns a per-buffer setting on or off and saves it.
func (a *app) setBufferFlag(n *network, name, flag string, on bool) {
	n.profile.SetBufferFlag(n.state.Roster, name, flag, on)
	a.chatCache = nil
	a.saveSettings()
	a.render()
}

// bufferFlagCommand handles /mute and /hideevents, each with an optional on or
// off. With no argument they flip the setting for the buffer on screen.
func (a *app) bufferFlagCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	var flag, label string
	switch strings.ToLower(fields[0]) {
	case "/mute":
		flag, label = core.FlagMute, "Muted"
	case "/hideevents":
		flag, label = core.FlagHideEvents, "Hiding join/part/quit lines"
	default:
		return false
	}
	n := a.selected.n
	if n == nil || n.state == nil || isVirtual(a.selected) || a.selected.name == "Server" {
		a.message(fields[0] + " applies to a channel or query")
		return true
	}
	name := a.selected.name
	current := n.profile.BufferFlag(n.state.Roster, name, flag)
	arg := ""
	if len(fields) > 1 {
		arg = fields[1]
	}
	on, ok := core.ParseToggle(arg, current)
	if !ok || len(fields) > 2 {
		a.message("Usage: " + strings.ToLower(fields[0]) + " [on|off]")
		return true
	}
	a.setBufferFlag(n, name, flag, on)
	a.message(label + " " + clean(n.bufferLabel(name)) + ": " + onOff(on))
	return true
}
