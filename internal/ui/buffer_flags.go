package ui

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
)

// setBufferFlag turns a per-buffer setting on or off, saves it with the rest of
// the buffer layout, and redraws.
func (v *view) setBufferFlag(target, flag string, on bool) {
	v.profile.SetBufferFlag(v.roster, target, flag, on)
	v.saveBufferState()
	if v.target == target {
		v.render()
	}
	if v.sidebar != nil {
		v.sidebar.Refresh()
	}
}

// bufferFlagCommand handles /mute and /hideevents for the buffer on screen.
func (v *view) bufferFlagCommand(name, arg, origin string) {
	flag, label := core.FlagMute, "Muted"
	if name == "hideevents" {
		flag, label = core.FlagHideEvents, "Hiding join/part/quit lines"
	}
	target := v.target
	if target == "" || target == "Server" || v.profile.ID == "" {
		v.append(origin, "/"+name+" applies to a channel or query")
		return
	}
	on, ok := core.ParseToggle(strings.TrimSpace(arg), v.profile.BufferFlag(v.roster, target, flag))
	if !ok {
		v.append(origin, "Usage: /"+name+" [on|off]")
		return
	}
	v.setBufferFlag(target, flag, on)
	state := "off"
	if on {
		state = "on"
	}
	v.append(origin, label+" "+target+": "+state)
}

// bufferFlagsForScripts lists the per-buffer settings that are on, by buffer.
func (v *view) bufferFlagsForScripts() map[string]map[string]bool {
	var out map[string]map[string]bool
	for _, name := range v.channels {
		for _, flag := range []string{core.FlagMute, core.FlagHideEvents} {
			if !v.profile.BufferFlag(v.roster, name, flag) {
				continue
			}
			if out == nil {
				out = map[string]map[string]bool{}
			}
			if out[name] == nil {
				out[name] = map[string]bool{}
			}
			out[name][flag] = true
		}
	}
	return out
}
