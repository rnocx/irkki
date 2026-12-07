package tui

import (
	"fmt"
	"strings"

	"github.com/rnocx/irkki/internal/core"
)

// /debug [on|off|state] traces unread and mention handling to a local file
// (message text is never written) so a problem can be diagnosed on a live run.
func (a *app) debugCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || fields[0] != "/debug" {
		return false
	}
	arg := ""
	if len(fields) > 1 {
		arg = strings.ToLower(fields[1])
	}
	switch arg {
	case "", "on":
		path, err := core.DebugEnable()
		if err != nil {
			a.message("Debug log failed: " + err.Error())
			return true
		}
		a.debugState("tracing enabled")
		a.message("Debug trace on · " + path + " · /debug state dumps buffers · /debug off stops")
	case "off":
		core.DebugDisable()
		a.message("Debug trace off")
	case "state":
		if !core.DebugOn() {
			if _, err := core.DebugEnable(); err != nil {
				a.message("Debug log failed: " + err.Error())
				return true
			}
		}
		a.debugState("manual dump")
		path, _ := core.DebugPath()
		a.message("Buffer state written to " + path)
	default:
		a.message("Usage: /debug [on|off|state]")
	}
	return true
}

// debugState writes every buffer's unread bookkeeping to the trace.
func (a *app) debugState(why string) {
	core.Debugf("== state (%s) selected=%q mentionsWindow(hide=%t)", why, a.selected.name, a.visual.HideMentions)
	for _, n := range a.networks {
		core.Debugf("network %q backend=%q status=%q", n.displayName(), n.profile.Backend, n.status)
		for _, b := range n.state.Buffers {
			fold := n.state.Roster.Fold(b.Name)
			v := a.view(selection{n, b.Name})
			core.Debugf("  %s | %s | savedReadMarker=%s locallyRead=%t hold=%t badgeShown=%t",
				b.Name, b.Describe(), fmt.Sprint(n.profile.ReadMarkers[fold].UTC().Format("15:04:05.000")), v.LocallyRead, v.Hold, a.badgeShown(n, b))
		}
	}
}
