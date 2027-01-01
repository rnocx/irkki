//go:build cgo && !ci

package gioui

import (
	"errors"
	"image/color"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/share"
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
	// A session can change with no line to show for it, as when the peer ends
	// it: the header and the padlocks still need a new frame.
	a.unwatchOTR = otr.Watch(func() {
		if m.Notify != nil {
			m.Notify()
		}
	})
	m.OnAlert = a.onAlert
	m.OnCommandError = func(n *session.Network, message string) { a.setFlash(n.Label() + " · " + message) }
	m.OnOwnJoin = func(sn *session.Network, channel string) {
		n := a.netOf(sn)
		wasServer := a.sel.net == n && a.sel.name == "Server"
		if a.stayPut() {
			n.JoinFocus = ""
			return
		}
		// A relay's channel shows up when the host gets to it, by which time
		// the user may be somewhere else.
		if sn.Guest() && a.sel != a.joinFrom {
			n.JoinFocus = ""
			return
		}
		if (n.JoinFocus != "" && n.State.Roster.Same(n.JoinFocus, channel)) || wasServer {
			n.JoinFocus = ""
			a.offerView(n, channel)
		}
	}
	m.OnRelayRename = func(sn *session.Network, oldName, newName string) {
		n := a.netOf(sn)
		before, after := n.Fold(oldName), n.Fold(newName)
		if v := n.views[before]; v != nil {
			delete(n.views, before)
			n.views[after] = v
		}
		if a.sel.net == n && n.Fold(a.sel.name) == before {
			a.sel.name = newName
		}
		if a.prevSel.net == n && n.Fold(a.prevSel.name) == before {
			a.prevSel.name = newName
		}
	}
	m.OnRelayState = a.returnDrafts
	m.OnCertificate = a.certificateFailed
	m.OnRelayClosing = func(sn *session.Network, name string) {
		n := a.netOf(sn)
		if a.sel.net == n && n.IsHostWindow(a.sel.name) && n.IsHostWindow(name) {
			// A line meant for the host must not run here on the next Enter.
			typed := a.input.Text()
			a.input.SetText("")
			n.view(name).draft = ""
			a.selectBuffer(n, "Server")
			switch {
			case sensitiveLine(strings.TrimSpace(typed)):
				n.Notice("Server", "The line typed there was dropped, as it may hold a password.")
			case a.input.Text() == "" && typed != "":
				a.input.SetText(share.LiteralDraft(typed))
			case typed != "":
				v := a.homeView(n)
				v.history = append(v.history, share.LiteralDraft(typed))
				n.Notice("Server", "The line typed there is in the input history here. Press Up to get it.")
			}
			a.holdHere()
			n.Notice("Server", "The host stopped sharing its window, so nothing typed there was sent.")
			return
		}
		// Read before keepDraft takes away what is typed.
		asked := time.Since(a.left[a.relayKey(n, name)]) < leaveWindow && strings.TrimSpace(a.input.Text()) == ""
		a.keepDraft(n, name)
		if a.sel.net == n && n.State.Roster.Same(a.sel.name, name) {
			a.leaveView(n, "Server", asked)
		}
		if a.prevSel.net == n && n.State.Roster.Same(a.prevSel.name, name) {
			a.prevSel, a.hasPrev = selection{}, false
		}
	}
	m.OnNetworkRemoved = func(sn *session.Network) {
		n := a.netOf(sn)
		a.keepDraft(n, "Server")
		a.forgetMirror(n.ID)
		if a.sel.net == n {
			if sn.Parent != nil {
				a.forceView(a.netOf(sn.Parent), "Server")
			} else {
				a.forceView(nil, "")
			}
		}
		delete(a.wrap, sn)
	}
}

// addSavedProfiles lists configured networks in the sidebar, offline.
func (a *App) addSavedProfiles(profiles []core.Profile) {
	for _, p := range profiles {
		if p.ParentID != "" || p.Backend == "irkki" {
			continue
		}
		n := a.netOf(a.mgr.Add(p))
		a.onDisk[p.ID] = true
		n.Notice("Server", "Not connected. Press Ctrl+N to connect.")
	}
}

// connectProfile starts (or restarts) a session for the profile.
func (a *App) connectProfile(p core.Profile, password string) {
	if a.demo {
		a.demoNoConnect(a.netOf(a.mgr.Add(p)))
		return
	}
	a.offerView(a.netOf(a.mgr.Connect(p, password, "")), "Server")
}

// connectClicked is connectProfile for a connection the user just asked for.
func (a *App) connectClicked(p core.Profile, password string, at clickState) {
	if a.demo {
		a.connectProfile(p, password)
		return
	}
	sn := a.mgr.Connect(p, password, "")
	a.showAsked(a.netOf(sn), "Server", at)
	a.askForCertificate(sn)
}

// demoNoConnect answers a connect request in demo mode, whose profiles carry
// the addresses of real networks.
func (a *App) demoNoConnect(n *network) {
	n.Notice("Server", "The demo does not connect to servers.")
	a.selectBuffer(n, "Server")
}

// connectSaved (re)connects a network from its saved profile. A password kept
// in the credential store is fetched first; when that store is the encrypted
// file and still locked, the master-password prompt comes up before dialing,
// and cancelling it aborts without connecting.
func (a *App) connectSaved(n *network) {
	a.dropped = nil
	if a.demo {
		a.demoNoConnect(n)
		return
	}
	if n.InjectedGroup() {
		a.controlInjectedGroup(n, session.NetworkReconnect)
		return
	}
	// A WeeChat relay's group has no connection of its own: reconnect the relay.
	if n.relayChild() {
		n = a.netOf(n.Parent)
	}
	// A remote's address and password are read again, as either may have changed.
	if n.Guest() {
		a.openRemote(n.Profile.Name, true)
		return
	}
	n.adoptSaved()
	p, secret := n.Profile, n.Secret
	at := a.clickState()
	if !(p.RememberPassword || p.RememberSSH) || (secret != "" && !p.RememberSSH) {
		a.connectClicked(p, secret, at)
		return
	}
	go func() {
		store, vault, err := a.resolveStore()
		a.update(func() {
			fail := func(err error) {
				delete(a.starting, n.ID)
				n.Notice("Server", "Cannot read the saved password: "+err.Error())
			}
			if err != nil {
				fail(err)
				return
			}
			load := func() {
				go func() {
					pw, ssh, err := loadSecrets(store, p)
					a.update(func() {
						if err != nil {
							fail(err)
							return
						}
						if secret == "" {
							secret = pw
						}
						p.SSHSecret = ssh
						if !a.stillSaved(n, p) {
							delete(a.starting, n.ID)
							a.localNotice(p.Name + " changed while its password was being read. Connect again.")
							return
						}
						a.connectClicked(p, secret, at)
					})
				}()
			}
			if vault != nil && !vault.Unlocked() {
				a.unlockVault(vault, func(ok bool) {
					if !ok {
						delete(a.starting, n.ID)
						n.Notice("Server", "Saved passwords are locked; not connecting.")
						return
					}
					load()
				})
				return
			}
			load()
		})
	}()
}

// loadSecrets reads the remembered account password and SSH secret. It blocks.
func loadSecrets(store credentials.Store, p core.Profile) (password, ssh string, err error) {
	if store == nil {
		return "", "", errors.New("saved-password store is unavailable")
	}
	if p.RememberPassword {
		if password, err = store.Get(core.CredentialKey(p, false)); err != nil {
			return "", "", err
		}
	}
	if p.RememberSSH {
		if ssh, err = store.Get(core.CredentialKey(p, true)); err != nil {
			return "", "", err
		}
	}
	return password, ssh, nil
}

// disconnect closes the session but keeps the transcript. For a network of an
// Injected account it asks Injected to disconnect that network instead.
func (a *App) disconnect(n *network) {
	a.dropped, a.droppedAt = n.Network, time.Now()
	// This also stops a connection still being set up.
	if n.Guest() {
		a.disconnectRemote(a.relayName(n))
		return
	}
	if n.InjectedGroup() {
		a.controlInjectedGroup(n, session.NetworkDisconnect)
		return
	}
	n.UserDisconnect()
}

// phaseColor is the status dot colour: accent when connected, yellow while
// connecting or waiting to reconnect, muted when offline.
func (a *App) phaseColor(p session.Phase) color.NRGBA {
	switch p {
	case session.PhaseConnected:
		return a.col.Accent
	case session.PhaseConnecting, session.PhaseReconnecting:
		return a.col.ANSI[3]
	}
	return a.col.Muted
}

func (a *App) shutdown() {
	a.unwatchOTR()
	a.stopScripts()
	a.mgr.Shutdown()
}

// dotColor is the colour of a network's dot in the sidebar. A network of an
// Injected account shows the connection Injected holds, not Irkki's to it.
func (a *App) dotColor(n *network) color.NRGBA {
	if status, ok := n.UpstreamStatus(); ok {
		_, t := injectedState(injected.NetworkState{Status: status})
		return a.toneColor(t)
	}
	return a.phaseColor(n.Phase())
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
	if a.onConsole() && strings.HasPrefix(word, "/") && atStart {
		return matchPrefix(word, a.commandNames())
	}
	if n == nil {
		return nil
	}
	switch {
	case strings.HasPrefix(word, "/") && atStart:
		return matchPrefix(word, a.commandNames())
	case isChannel(word):
		return matchPrefix(word, n.knownBuffers())
	case isChannel(a.sel.name):
		return matchPrefix(word, n.Members(a.sel.name))
	}
	return matchPrefix(word, n.knownBuffers())
}
