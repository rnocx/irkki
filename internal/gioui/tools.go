//go:build cgo && !ci

package gioui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
)

// jumpLast returns to the view shown before this one, for /go and its shortcut.
func (a *App) jumpLast() {
	p := a.prevSel
	if !a.hasPrev || p == a.sel {
		a.localNotice("No previous buffer.")
		return
	}
	if p.net != nil {
		for _, r := range a.allBuffers() {
			if r.net == p.net && r.net.State.Roster.Same(r.name, p.name) {
				a.selectBuffer(r.net, r.name)
				return
			}
		}
		// A host's window that has since been merged is part of this one.
		if a.merged() && p.net.IsHostWindow(p.name) && a.mgr.Network(p.net.ID) == p.net.Network {
			a.selectBuffer(p.net, p.name)
			return
		}
		a.localNotice("The previous buffer is gone.")
		return
	}
	if key, ok := strings.CutPrefix(p.name, windowPrefix); ok && a.windowByKey(key) == nil || p.name == helpView && !a.helpPane.open {
		a.localNotice("The previous buffer is gone.")
		return
	}
	a.selectBuffer(nil, p.name)
}

// bufferNumbers are the positions /go and Alt+1-9 count by, keyed like
// sidebar rows.
func (a *App) bufferNumbers() map[string]int {
	if !a.showNumbers {
		return nil
	}
	numbers := map[string]int{}
	for i, r := range a.allBuffers() {
		numbers[numberKey(r.net, r.name)] = i + 1
	}
	return numbers
}

func numberKey(n *network, name string) string { return n.ID + "\x00" + n.State.Roster.Fold(name) }

func (a *App) numbersCommand(arg string) {
	show, ok := core.ParseToggle(strings.TrimSpace(arg), a.showNumbers)
	if !ok {
		a.localNotice("Usage: /numbers [on|off]")
		return
	}
	a.showNumbers = show
	a.saveDesktop(func(d *core.DesktopSettings) { d.ShowNumbers = show })
	if show {
		a.localNotice("Buffer numbers shown.")
		return
	}
	a.localNotice("Buffer numbers hidden.")
}

// debugCommand traces unread and mention handling to a local file. Message
// text is never written.
func (a *App) debugCommand(arg string) {
	if a.demo {
		a.localNotice("The demo writes no trace.")
		return
	}
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "", "on":
		path, err := core.DebugEnable()
		if err != nil {
			a.localNotice("Debug log failed: " + err.Error())
			return
		}
		a.debugState("tracing enabled")
		a.localNotice("Debug trace on · " + path + " · /debug state dumps buffers · /debug off stops")
	case "off":
		core.DebugDisable()
		a.localNotice("Debug trace off.")
	case "state":
		if !core.DebugOn() {
			if _, err := core.DebugEnable(); err != nil {
				a.localNotice("Debug log failed: " + err.Error())
				return
			}
		}
		a.debugState("manual dump")
		path, _ := core.DebugPath()
		a.localNotice("Buffer state written to " + path)
	default:
		a.localNotice("Usage: /debug [on|off|state]")
	}
}

// debugState writes every buffer's unread bookkeeping to the trace.
func (a *App) debugState(why string) {
	selected := a.sel.name
	core.Debugf("== state (%s) selected=%q", why, selected)
	for _, n := range a.networks() {
		core.Debugf("network %q backend=%q status=%q", n.Label(), n.Profile.Backend, n.Status)
		for _, b := range n.State.Buffers {
			fold := n.State.Roster.Fold(b.Name)
			core.Debugf("  %s | %s | savedReadMarker=%s muted=%t", b.Name, b.Describe(),
				fmt.Sprint(n.Profile.ReadMarkers[fold].UTC().Format("15:04:05.000")), n.Muted(b.Name))
		}
	}
}

// changeVaultPassword asks for the old and new master password.
func (a *App) changeVaultPassword(v *credentials.Vault, note string) {
	busy := false
	p := &promptState{title: "Change master password", action: "Change", text: note,
		fields: []*promptField{
			newField("Current password", "current password", true),
			newField("New password", "new password", true),
			newField("Repeat new", "repeat password", true),
		}}
	p.submit = func(values []string) string {
		switch {
		case busy:
			return "Changing it…"
		case values[1] == "":
			return "The new password can't be empty."
		case values[1] != values[2]:
			return "The two new passwords differ."
		}
		busy = true
		current, next := values[0], values[1]
		// Deriving the key takes a moment.
		go func() {
			err := v.ChangePassword(current, next)
			a.update(func() {
				busy = false
				if a.prompt != p {
					// Cancelled while it ran, so say how it ended.
					if err != nil {
						a.localNotice("Master password not changed: " + err.Error())
					} else {
						a.localNotice("Master password changed.")
					}
					return
				}
				if errors.Is(err, credentials.ErrLocked) {
					// Locked meanwhile, perhaps by a change in the other app.
					a.closePrompt(false)
					a.quiet()
					a.unlockVault(v, func(ok bool) {
						if ok {
							a.changeVaultPassword(v, "The passwords were locked meanwhile. Enter them again.")
						}
					})
					return
				}
				if err != nil {
					p.err = err.Error()
					return
				}
				a.closePrompt(false)
				a.quiet()
				a.localNotice("Master password changed.")
			})
		}()
		return "Changing it…"
	}
	a.openPrompt(p)
}
