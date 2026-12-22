package tui

import (
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// removeChild invalidates the child's generation before closing sockets, so
// queued callbacks from previous discovery sessions cannot revive it.
func (a *app) removeChild(parent, child *network) {
	a.removeChildren(child)
	child.generation++
	if child.cancel != nil {
		child.cancel()
	}
	if child.irc != nil {
		child.irc.Close()
	}
	if child.relay != nil {
		child.relay.Close()
	}
	for i, n := range a.networks {
		if n == child {
			a.networks = append(a.networks[:i], a.networks[i+1:]...)
			break
		}
	}
	if a.selected.n == child {
		a.selected = selection{parent, "Server"}
	}
}

// removeChildren removes every network derived from parent.
func (a *app) removeChildren(parent *network) {
	if parent.profile.ID == "" {
		return
	}
	for _, child := range append([]*network(nil), a.networks...) {
		if child.profile.ParentID == parent.profile.ID {
			a.removeChild(parent, child)
		}
	}
}
func (a *app) sojuMessage(parent *network, m irc.Message, password string) {
	if parent.profile.Bouncer != "soju" || parent.profile.NetworkID != "" || m.Command != "BOUNCER" {
		return
	}
	var prev core.DiscoveredNetwork
	if len(m.Params) > 1 {
		prev = parent.sojuNetworks[m.Params[1]]
	}
	found, ok := core.ApplySojuNetwork(prev, m.Params)
	if !ok {
		return
	}
	if parent.sojuNetworks == nil {
		parent.sojuNetworks = map[string]core.DiscoveredNetwork{}
	}
	if found.Removed {
		delete(parent.sojuNetworks, found.ID)
	} else {
		parent.sojuNetworks[found.ID] = found
	}
	id := found.ID
	key := core.SojuChildID(parent.profile.ID, id)
	if a.dismissed[key] {
		return
	}
	for _, child := range a.networks {
		if child.profile.ID != key {
			continue
		}
		if found.Removed {
			a.removeChild(parent, child)
			return
		}
		if name := irc.BouncerAttributes(m.Params[2])["name"]; name != "" {
			child.profile.Name = parent.profile.Name + " / " + name
		}
		if child.irc == nil && (child.ctx == nil || child.ctx.Err() != nil) {
			a.connectNetwork(child.profile, password, "", false)
		}
		return
	}
	if found.Removed {
		return
	}
	count := 0
	for _, child := range a.networks {
		if child.profile.ParentID == parent.profile.ID {
			count++
		}
	}
	if count >= core.MaxBouncerChildren {
		parent.state.Buffer("Server").Append("Soju network limit reached (32)")
		return
	}
	// Children inherit the authenticated parent's in-memory secrets and verified
	// transport settings; they are never added to saved profiles or the vault.
	a.connectNetwork(core.ChildProfile(parent.profile, key, id, found.Name), password, "", false)
}
