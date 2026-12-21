//go:build cgo && !ci

package gioui

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/session"
)

// newManager builds the session layer and wires its callbacks to the window.
// Every callback runs with the manager lock held.
func (a *App) newManager() {
	m := session.NewManager()
	a.mgr = m
	m.Notify = func() {
		if w := a.win.Load(); w != nil {
			w.Invalidate()
		}
	}
	m.OnOwnJoin = func(sn *session.Network, channel string) {
		n := a.netOf(sn)
		wasServer := a.sel.net == n && a.sel.name == "Server"
		if (n.JoinFocus != "" && n.State.Roster.Same(n.JoinFocus, channel)) || wasServer {
			n.JoinFocus = ""
			a.selectBuffer(n, channel)
		}
	}
	m.OnNetworkRemoved = func(sn *session.Network) {
		n := a.netOf(sn)
		if a.sel.net == n {
			if sn.Parent != nil {
				a.selectBuffer(a.netOf(sn.Parent), "Server")
			} else {
				a.selectBuffer(nil, "")
			}
		}
		delete(a.wrap, sn)
	}
}

// addSavedProfiles lists configured networks in the sidebar, offline.
func (a *App) addSavedProfiles(profiles []core.Profile) {
	for _, p := range profiles {
		if p.ParentID != "" {
			continue
		}
		n := a.netOf(a.mgr.Add(p))
		n.Notice("Server", "Not connected. Press Ctrl+N to connect.")
	}
}

// connectProfile starts (or restarts) a session for the profile.
func (a *App) connectProfile(p core.Profile, password string) {
	n := a.netOf(a.mgr.Connect(p, password, ""))
	a.selectBuffer(n, "Server")
}

// disconnect closes the session but keeps the transcript.
func (a *App) disconnect(n *network) { n.Disconnect() }

func (a *App) shutdown() {
	a.mgr.Shutdown()
}

func (n *network) knownBuffers() []string {
	var out []string
	for _, b := range n.State.Buffers {
		if b.Name != "Server" {
			out = append(out, b.Name)
		}
	}
	return out
}

// completionCandidates picks what Tab completes at the cursor.
func (a *App) completionCandidates(word string, atStart bool) []string {
	n, _ := a.currentBuffer()
	if n == nil {
		return nil
	}
	switch {
	case strings.HasPrefix(word, "/") && atStart:
		return matchPrefix(word, commandNames())
	case isChannel(word):
		return matchPrefix(word, n.knownBuffers())
	case isChannel(a.sel.name):
		return matchPrefix(word, n.Members(a.sel.name))
	}
	return matchPrefix(word, n.knownBuffers())
}
