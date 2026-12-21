package session

import (
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// discovery is the bouncer network list a control connection has learned.
type discovery struct {
	token    string
	rows     []string
	networks map[string]core.DiscoveredNetwork
}

func (n *Network) control() bool {
	return n.Profile.Bouncer != "" && n.Profile.NetworkID == "" && n.IRC != nil
}

// childID is the profile ID of a discovered network: soju children match the
// terminal client (parent/soju/<id>), ZNC children keep parent/<id>.
func childID(parent core.Profile, networkID string) string {
	if parent.Bouncer == "soju" {
		return core.SojuChildID(parent.ID, networkID)
	}
	return parent.ID + "/" + networkID
}

// Discover asks a bouncer connection to list its networks again.
func (n *Network) Discover() {
	if !n.Ready || n.IRC == nil || !n.control() {
		n.Notice("Server", "Choose a soju or ZNC connection to discover networks.")
		return
	}
	switch n.Profile.Bouncer {
	case "soju":
		n.discoverSoju()
	case "znc":
		n.discoverZNC()
	}
}

func (n *Network) discoverSoju() {
	if n.disco == nil {
		n.disco = &discovery{networks: map[string]core.DiscoveredNetwork{}}
	}
	c := n.IRC
	if !c.HasCapability("soju.im/bouncer-networks") && !c.HasCapability("draft/bouncer-networks") {
		n.Notice("Server", "All-networks mode is selected, but bouncer discovery was not negotiated. Reconnect with the account username without /network.")
		return
	}
	n.Notice("Server", "Requesting bouncer network list…")
	gen, d := n.Gen, n.disco
	go func() {
		if err := c.BouncerNetworks(); err != nil {
			n.m.Update(func() {
				if n.Gen == gen {
					n.Notice("Server", err.Error())
				}
			})
		}
	}()
	n.m.After(core.SojuDiscoveryTimeout, func() {
		if n.Gen == gen && n.disco == d && len(d.networks) == 0 {
			n.Notice("Server", "No networks were returned by the bouncer. Use /networks to retry.")
		}
	})
}

func (n *Network) discoverZNC() {
	if n.disco == nil {
		n.disco = &discovery{networks: map[string]core.DiscoveredNetwork{}}
	}
	if n.disco.token != "" {
		return
	}
	token := "irkki-networks-" + time.Now().Format("150405.000")
	token = strings.ReplaceAll(token, ".", "")
	n.disco.token, n.disco.rows = token, nil
	c, gen, d := n.IRC, n.Gen, n.disco
	go func() {
		if err := c.ZNCNetworks(token); err != nil {
			n.m.Update(func() {
				if n.Gen == gen {
					d.token = ""
					n.Notice("Server", err.Error())
				}
			})
		}
	}()
	n.m.After(core.ZNCDiscoveryTimeout, func() {
		if n.Gen == gen && n.disco == d && d.token == token {
			d.token = ""
			n.Notice("Server", "ZNC network discovery timed out. Use /networks to retry.")
		}
	})
}

// bouncerMessage handles the traffic of a bouncer control connection. It
// reports true when the line is consumed.
func (n *Network) bouncerMessage(m irc.Message) bool {
	if !n.control() {
		return false
	}
	p := m.Params
	if n.disco == nil {
		n.disco = &discovery{networks: map[string]core.DiscoveredNetwork{}}
	}
	if m.Command == "BOUNCER" && n.Profile.Bouncer == "soju" {
		found, ok := core.ParseSojuNetwork(p)
		if !ok {
			return true
		}
		if found.Removed {
			delete(n.disco.networks, found.ID)
		} else {
			n.disco.networks[found.ID] = found
			n.Notice("Server", "Bouncer network: "+found.Name+" · "+found.State)
		}
		n.discovered(found)
		return true
	}
	if n.Profile.Bouncer == "znc" && n.disco.token != "" {
		if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(p) >= 2 && strings.EqualFold(m.Nick(), "*status") {
			if len(n.disco.rows) < 256 {
				n.disco.rows = append(n.disco.rows, p[1])
			}
			return true
		}
		if m.Command == "PONG" && len(p) > 0 && p[len(p)-1] == n.disco.token {
			n.disco.token = ""
			updates := core.ParseZNCNetworks(n.disco.rows)
			if len(updates) == 0 && !core.ValidZNCNetworkTable(n.disco.rows) {
				n.Notice("Server", "ZNC returned no network rows. Use /networks to retry.")
				return true
			}
			seen := map[string]bool{}
			for _, u := range updates {
				seen[u.ID] = true
				n.disco.networks[u.ID] = u
				n.discovered(u)
			}
			for id, old := range n.disco.networks {
				if !seen[id] {
					old.Removed = true
					n.discovered(old)
					delete(n.disco.networks, id)
				}
			}
			return true
		}
	}
	// The control login's own chat must not duplicate the bound children; keep
	// module replies in Server.
	if m.Command == "PRIVMSG" || m.Command == "NOTICE" {
		if (strings.HasPrefix(m.Nick(), "*") || n.Profile.Bouncer == "soju") && len(p) > 1 {
			n.Notice("Server", m.Nick()+": "+p[1])
		}
		return true
	}
	switch m.Command {
	case "JOIN", "PART", "KICK", "QUIT", "NICK", "MODE", "TOPIC", "353", "366", "332", "331":
		return true
	}
	return false
}

// discovered creates, updates or removes the child network of one upstream.
func (n *Network) discovered(found core.DiscoveredNetwork) {
	m := n.m
	id := childID(n.Profile, found.ID)
	if m.dismissed[id] {
		return
	}
	if child := m.Network(id); child != nil {
		if found.Removed {
			m.Remove(child)
			return
		}
		if found.Name != "" {
			child.Profile.Name = n.Profile.Name + " / " + found.Name
		}
		if found.State != "" {
			child.UpstreamState = found.State
		}
		if child.Client == nil && !child.connecting() && !child.userOff {
			child.connect(child.Profile, n.Secret, "")
		}
		return
	}
	if found.Removed {
		return
	}
	if len(m.Children(n)) >= core.MaxBouncerChildren {
		n.Notice("Server", "Bouncer network limit reached (32). Connect additional networks with separate profiles.")
		return
	}
	p := core.ChildProfile(n.Profile, id, found.ID, found.Name)
	p.Backend = ""
	child := m.Add(p)
	child.Parent = n
	child.UpstreamState = found.State
	child.connect(p, n.Secret, "")
}

// connecting reports whether a session attempt is under way or scheduled.
func (n *Network) connecting() bool { return n.cancel != nil }
