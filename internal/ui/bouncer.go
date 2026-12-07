package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

type discoveredNetwork struct {
	id, name, state                              string
	host, nickname, username, realname, password string
	port                                         int
	tls                                          bool
	removed                                      bool
}
type networkDiscovery struct {
	token    string
	rows     []string
	networks map[string]discoveredNetwork
}

type discoveryOrigin struct {
	view       *view
	buffer     string
	generation int
	until      time.Time
}

// discoLog also reports discovery replies in the buffer that requested them.
func (v *view) discoLog(text string) {
	v.append("Server", text)
	origin := v.discoveryEcho
	if e := origin.view; e != nil && origin.generation == e.generation &&
		time.Now().Before(origin.until) && slices.Contains(e.channels, origin.buffer) {
		e.append(origin.buffer, text)
	}
}

func (v *view) refreshNetworks() {
	if v.workspace != nil && v.profile.ParentID != "" && v.profile.NetworkID != "" && v.profile.Bouncer != "" {
		for _, n := range v.workspace.networks {
			if n.view.profile.ID == v.profile.ParentID {
				n.view.discoveryEcho = discoveryOrigin{
					view:       v,
					buffer:     v.target,
					generation: v.generation,
					until:      time.Now().Add(20 * time.Second),
				}
				n.view.requestNetworks()
				return
			}
		}
	}
	v.discoveryEcho = discoveryOrigin{}
	v.requestNetworks()
}

func (v *view) requestNetworks() {
	if !v.ready || v.client == nil || v.profile.Bouncer == "" || v.profile.NetworkID != "" {
		v.discoLog("Choose a soju or ZNC connection to discover networks.")
		return
	}
	if v.discovery == nil {
		v.discovery = &networkDiscovery{networks: map[string]discoveredNetwork{}}
	}
	if v.profile.Bouncer == "soju" {
		if !v.client.HasCapability("soju.im/bouncer-networks") && !v.client.HasCapability("draft/bouncer-networks") {
			v.discoLog("All-networks mode is selected, but bouncer discovery was not negotiated. Reconnect with the account username without /network. Use /cap offered to inspect the server's capabilities.")
			return
		}
		v.discoLog("Requesting bouncer network list…")
		v.protocolOperation(func(c chatClient) error { return c.BouncerNetworks() })
		gen := v.generation
		ctx := v.connectionContext
		time.AfterFunc(core.SojuDiscoveryTimeout, func() {
			if ctx != nil && ctx.Err() != nil {
				return
			}
			fyne.Do(func() {
				if gen == v.generation && v.discovery != nil && len(v.discovery.networks) == 0 {
					v.discoLog("No networks were returned by the bouncer. Use /networks to retry; /cap offered shows its advertised discovery support.")
				}
			})
		})
		return
	}
	if v.discovery.token != "" {
		return
	}
	token := "irkki-networks-" + profileID()
	v.discovery.token = token
	v.discovery.rows = nil
	gen := v.generation
	v.protocolOperation(func(c chatClient) error { return c.ZNCNetworks(token) })
	timerContext := v.connectionContext
	time.AfterFunc(core.ZNCDiscoveryTimeout, func() {
		if timerContext != nil && timerContext.Err() != nil {
			return
		}
		fyne.Do(func() {
			if gen == v.generation && v.discovery != nil && v.discovery.token == token {
				v.discovery.token = ""
				v.discoLog("ZNC network discovery timed out. Use /networks to retry.")
			}
		})
	})
}
func (v *view) bouncerMessage(m irc.Message) bool {
	if !v.bouncerControl {
		return false
	}
	p := m.Params
	if m.Command == "BOUNCER" && len(p) >= 3 && strings.EqualFold(p[0], "NETWORK") && v.profile.Bouncer == "soju" {
		if v.discovery == nil {
			v.discovery = &networkDiscovery{networks: map[string]discoveredNetwork{}}
		}
		id := p[1]
		if !networkToken(id) {
			return true
		}
		update := v.discovery.networks[id]
		update.id = id
		if p[2] == "*" {
			update.removed = true
			delete(v.discovery.networks, id)
		} else {
			attrs := irc.BouncerAttributes(p[2])
			update.host = attrs["host"]
			update.nickname = attrs["nickname"]
			update.username = attrs["username"]
			update.realname = attrs["realname"]
			update.password = attrs["pass"]
			update.port, _ = strconv.Atoi(attrs["port"])
			update.tls = attrs["tls"] != "0"
			if name, ok := attrs["name"]; ok {
				update.name = name
			}
			if state, ok := attrs["state"]; ok {
				update.state = state
			}
			if update.name == "" {
				update.name = id
			}
			v.discovery.networks[id] = update
			v.discoLog("Bouncer network: " + update.name + " · " + update.state)
		}
		v.refreshSojuNetworksDialog()
		if v.workspace != nil {
			v.workspace.discovered(v, update)
		}
		return true
	}
	if v.profile.Bouncer == "znc" && v.discovery != nil && v.discovery.token != "" {
		if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(p) >= 2 && strings.EqualFold(m.Nick(), "*status") {
			if len(v.discovery.rows) < 256 {
				v.discovery.rows = append(v.discovery.rows, p[1])
			}
			return true
		}
		if m.Command == "PONG" && len(p) > 0 && p[len(p)-1] == v.discovery.token {
			v.discovery.token = ""
			updates := parseZNCNetworks(v.discovery.rows)
			if len(updates) == 0 && !validZNCNetworkTable(v.discovery.rows) {
				v.discoLog("ZNC returned no network rows. Check its *status reply and use /networks to retry.")
				return true
			}
			seen := map[string]bool{}
			for _, update := range updates {
				seen[update.id] = true
				v.discovery.networks[update.id] = update
				if v.workspace != nil {
					v.workspace.discovered(v, update)
				}
			}
			for id, old := range v.discovery.networks {
				if !seen[id] {
					old.removed = true
					if v.workspace != nil {
						v.workspace.discovered(v, old)
					}
					delete(v.discovery.networks, id)
				}
			}
			return true
		}
	}
	// ZNC attaches its control login to a network. Its chat must not duplicate
	// the independently bound child. Preserve module replies in Server activity.
	if m.Command == "PRIVMSG" || m.Command == "NOTICE" {
		if (strings.HasPrefix(m.Nick(), "*") || v.profile.Bouncer == "soju") && len(p) > 1 {
			v.append("Server", m.Nick()+": "+p[1])
		}
		return true
	}
	switch m.Command {
	case "JOIN", "PART", "KICK", "QUIT", "NICK", "MODE", "TOPIC", "353", "366", "332", "331":
		return true
	}
	return false
}
func networkToken(s string) bool { return core.ValidNetworkToken(s) }
func parseZNCNetworks(lines []string) []discoveredNetwork {
	var out []discoveredNetwork
	for _, n := range core.ParseZNCNetworks(lines) {
		out = append(out, discoveredNetwork{id: n.ID, name: n.Name, state: n.State})
	}
	return out
}
func (s *workspace) discovered(parent *view, update discoveredNetwork) {
	id := childProfileID(parent.profile, update.id)
	if s.dismissed[id] {
		return
	}
	for _, n := range s.networks {
		if n.view.profile.ID == id {
			if update.removed {
				s.removeDiscovered(n.view)
				return
			}
			n.view.profile.Name = parent.profile.Name + " / " + update.name
			if update.state != "" && update.state != n.view.upstreamState {
				n.view.upstreamState = update.state
				n.view.status.SetText(n.view.profile.Name + " · upstream " + update.state)
			}
			if !n.view.ready && (n.view.sessionContext == nil || n.view.sessionContext.Err() != nil) {
				profile := n.view.profile
				inheritTransport(parent.profile, &profile)
				s.startBouncerChild(n.view, profile, parent.sessionPassword)
			}
			s.refreshTab(n.view)
			return
		}
	}
	if update.removed || s.closed {
		return
	}
	children := 0
	for _, n := range s.networks {
		if n.view.bouncerParent == parent {
			children++
		}
	}
	if children >= core.MaxBouncerChildren {
		parent.append("Server", "Bouncer network limit reached (32). Connect additional networks with separate profiles.")
		return
	}
	child := makeView(s.app, s.w)
	child.bouncerParent = parent
	child.upstreamState = update.state
	profile := connectionProfile{ID: id, ParentID: parent.profile.ID, Name: parent.profile.Name + " / " + update.name, Address: parent.profile.Address, Nick: parent.nick, SASLUser: parent.profile.SASLUser, Bouncer: parent.profile.Bouncer, NetworkID: update.id, Reconnect: parent.profile.Reconnect}
	active := s.active
	s.syncing = true
	s.attach(child)
	s.active = active
	s.syncing = false
	inheritTransport(parent.profile, &profile)
	s.startBouncerChild(child, profile, parent.sessionPassword)
	s.refreshTab(child)
}
func (s *workspace) disconnectChildren(parent *view) {
	for _, n := range s.networks {
		if n.view.bouncerParent == parent {
			n.view.disconnect()
		}
	}
}
func (s *workspace) removeDiscovered(v *view) {
	v.disconnect()
	if s.active != nil && s.active.view == v {
		s.activate(v.bouncerParent)
	}
	s.syncing = true
	for i, n := range s.networks {
		if n.view == v {
			s.networks = append(s.networks[:i], s.networks[i+1:]...)
			s.tabs.Remove(n.item)
			break
		}
	}
	s.syncing = false
	s.refreshTree()
}

func zncLogin(user, network string) string {
	if network != "" {
		return user + "/" + network
	}
	name, client, hasClient := strings.Cut(user, "@")
	if !hasClient {
		client = "irkki"
	}
	return name + "@" + client + "-control"
}

func (s *workspace) startBouncerChild(child *view, profile connectionProfile, password string) {
	if s.startDiscovered != nil {
		s.startDiscovered(child, profile, password)
	} else {
		child.startProfileHere(profile, password)
	}
}

func validZNCNetworkTable(rows []string) bool { return core.ValidZNCNetworkTable(rows) }
func (s *workspace) removeBouncerChildren(parent *view) {
	for _, n := range append([]*networkTab(nil), s.networks...) {
		if n.view.bouncerParent == parent {
			s.removeDiscovered(n.view)
		}
	}
}

// childProfileID matches the terminal frontend for soju (parent/soju/<id>);
// ZNC children keep parent/<id>.
func childProfileID(parent connectionProfile, networkID string) string {
	if parent.Bouncer == "soju" {
		return core.SojuChildID(parent.ID, networkID)
	}
	return parent.ID + "/" + networkID
}

// legacyChildID is the pre-unification soju child ID, used to read old
// preferences.
func (v *view) legacyChildID() string {
	if v.profile.ParentID != "" && v.profile.Bouncer == "soju" {
		return v.profile.ParentID + "/" + v.profile.NetworkID
	}
	return ""
}
