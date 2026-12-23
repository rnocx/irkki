package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// zncDiscovery is a ZNC network listing in progress on a control connection.
type zncDiscovery struct {
	token string
	rows  []string
	seq   int
}

// zncControl reports whether n is the control login of a ZNC account, which
// lists the networks and carries no chat of its own.
func zncControl(n *network) bool {
	return n.profile.Bouncer == "znc" && n.profile.NetworkID == ""
}

// discoverZNC asks *status for the account's networks.
func (a *app) discoverZNC(n *network) {
	client := n.irc
	if client == nil || n.znc.token != "" {
		return
	}
	n.znc.seq++
	token := fmt.Sprintf("irkki-networks-%d", n.znc.seq)
	n.znc.token, n.znc.rows = token, nil
	generation := n.generation
	go func() {
		if err := client.ZNCNetworks(token); err != nil {
			a.post(func() {
				if generation == n.generation {
					n.znc.token = ""
					n.state.Buffer("Server").Append(err.Error())
					a.render()
				}
			})
		}
	}()
	time.AfterFunc(core.ZNCDiscoveryTimeout, func() {
		a.post(func() {
			if generation == n.generation && n.znc.token == token {
				n.znc.token = ""
				n.state.Buffer("Server").Append("ZNC network discovery timed out. Use /networks to retry.")
				a.render()
			}
		})
	})
}

// zncMessage handles the traffic of a ZNC control connection. It reports true
// when the line is consumed.
func (a *app) zncMessage(n *network, m irc.Message, password string) bool {
	if !zncControl(n) {
		return false
	}
	p := m.Params
	if n.znc.token != "" {
		if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(p) >= 2 && strings.EqualFold(m.Nick(), "*status") {
			if len(n.znc.rows) < 256 {
				n.znc.rows = append(n.znc.rows, p[1])
			}
			return true
		}
		if m.Command == "PONG" && len(p) > 0 && p[len(p)-1] == n.znc.token {
			n.znc.token = ""
			a.zncListed(n, n.znc.rows, password)
			return true
		}
	}
	switch m.Command {
	case "PRIVMSG", "NOTICE":
		// The control login's own chat must not duplicate the bound networks;
		// module replies are kept in Server.
		if strings.HasPrefix(m.Nick(), "*") && len(p) > 1 {
			n.state.Buffer("Server").Append(m.Nick() + ": " + p[1])
		}
		return true
	case "JOIN", "PART", "KICK", "QUIT", "NICK", "MODE", "TOPIC", "353", "366", "332", "331":
		return true
	}
	return false
}

// zncListed connects the networks of a complete listing and drops the ones it
// no longer names.
func (a *app) zncListed(parent *network, rows []string, password string) {
	found := core.ParseZNCNetworks(rows)
	if len(found) == 0 && !core.ValidZNCNetworkTable(rows) {
		parent.state.Buffer("Server").Append("ZNC returned no network rows. Use /networks to retry.")
		return
	}
	listed := map[string]core.DiscoveredNetwork{}
	for _, u := range found {
		listed[u.ID] = u
	}
	parent.zncNetworks = listed
	prefix := parent.profile.ID + "/"
	for _, child := range append([]*network(nil), a.networks...) {
		if child.profile.ParentID != parent.profile.ID {
			continue
		}
		if _, ok := listed[child.profile.NetworkID]; !ok {
			a.removeChild(parent, child)
		}
	}
	// A network removed in ZNC was not closed by the user: it may come back.
	for key := range a.dismissed {
		if id, ok := strings.CutPrefix(key, prefix); ok {
			if _, still := listed[id]; !still {
				delete(a.dismissed, key)
			}
		}
	}
	count := 0
	for _, child := range a.networks {
		if child.profile.ParentID == parent.profile.ID {
			count++
		}
	}
	for _, u := range found {
		key := prefix + u.ID
		if a.dismissed[key] {
			continue
		}
		var existing *network
		for _, child := range a.networks {
			if child.profile.ID == key {
				existing = child
			}
		}
		switch {
		case existing != nil:
			if existing.irc == nil && (existing.ctx == nil || existing.ctx.Err() != nil) {
				a.connectNetwork(existing.profile, password, "", false)
			}
		case count >= core.MaxBouncerChildren:
			parent.state.Buffer("Server").Append("ZNC network limit reached (32)")
			return
		default:
			count++
			// As with soju, children use the parent's in-memory secret and are
			// never added to the saved profiles or the vault.
			a.connectNetwork(core.ChildProfile(parent.profile, key, u.ID, u.Name), password, "", false)
		}
	}
}

// zncNetworksDialog lists the networks of a ZNC account. They are added and
// removed in ZNC itself.
func (a *app) zncNetworksDialog(parent *network) {
	if parent.irc == nil {
		a.message("Connect the ZNC account first")
		return
	}
	list := tview.NewList().ShowSecondaryText(true)
	names := make([]string, 0, len(parent.zncNetworks))
	for id := range parent.zncNetworks {
		names = append(names, id)
	}
	sort.Strings(names)
	for _, id := range names {
		u := parent.zncNetworks[id]
		list.AddItem(u.Name, u.State, 0, func() {
			a.dismiss()
			key := parent.profile.ID + "/" + u.ID
			for _, child := range a.networks {
				if child.profile.ID == key {
					a.selectBuffer(selection{child, "Server"})
					a.render()
					return
				}
			}
			// Closed earlier: opening it again connects it.
			delete(a.dismissed, key)
			a.connectNetwork(core.ChildProfile(parent.profile, key, u.ID, u.Name), parent.secret, "", true)
		})
	}
	if len(names) == 0 {
		list.AddItem("No ZNC networks listed", "Press r to ask again", 0, nil)
	}
	list.AddItem("Refresh", "Ask ZNC for the list again", 'r', func() {
		a.dismiss()
		a.discoverZNC(parent)
		a.message("Requested ZNC networks")
	})
	list.SetDoneFunc(a.dismiss)
	a.listModal("ZNC networks · Enter opens · r refresh · add or remove them in ZNC", list, 8)
}
