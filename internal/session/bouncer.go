package session

import (
	"errors"
	"fmt"
	"sort"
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
	// seen collects the IDs of a soju listing in progress.
	seen map[string]bool
	seq  int
	// demo marks a list made up by ShowUpstreams.
	demo bool
}

// upstreamRequest is a network change soju has not answered yet.
type upstreamRequest struct {
	verb, id string
	done     func(error)
}

// Upstream is one network a bouncer or relay serves. Child is the connection
// to it, or nil when there is none.
type Upstream struct {
	core.DiscoveredNetwork
	Child *Network
}

// upstreamWait is how long soju may take to answer a network change.
const upstreamWait = 20 * time.Second

// BouncerKind is "soju", "znc" or "" for a plain connection.
func (n *Network) BouncerKind() string {
	if n.Profile.Bouncer != "" {
		return n.Profile.Bouncer
	}
	return n.detected
}

func (n *Network) control() bool {
	return n.BouncerKind() != "" && n.Profile.NetworkID == "" && n.IRC != nil
}

// childID is the profile ID of a discovered network: soju children match the
// terminal client (parent/soju/<id>), ZNC children keep parent/<id>.
func childID(kind, parent, networkID string) string {
	if kind == "soju" {
		return core.SojuChildID(parent, networkID)
	}
	return parent + "/" + networkID
}

// dropChangedChildren forgets the networks of a bouncer account when the
// profile now points at another one. p is the profile about to connect.
func (n *Network) dropChangedChildren(p core.Profile) {
	if p.ParentID != "" {
		return
	}
	identity := strings.Join([]string{p.Backend, p.Bouncer, p.Address, p.SASLUser}, "\x00")
	if n.identity != "" && n.identity != identity {
		for _, c := range append([]*Network(nil), n.m.Children(n)...) {
			id := c.ID
			n.m.Remove(c)
			delete(n.m.dismissed, id)
		}
	}
	n.identity = identity
}

// Discover asks a bouncer connection to list its networks again.
func (n *Network) Discover() {
	if !n.Ready || n.IRC == nil || !n.control() {
		n.Notice("Server", "Choose a soju or ZNC connection to discover networks.")
		return
	}
	switch n.BouncerKind() {
	case "soju":
		n.discoverSoju()
	case "znc":
		n.discoverZNC()
	}
}

func (n *Network) discovery() *discovery {
	if n.disco == nil {
		n.disco = &discovery{networks: map[string]core.DiscoveredNetwork{}}
	}
	return n.disco
}

func (n *Network) discoverSoju() {
	d := n.discovery()
	c := n.IRC
	if !c.HasCapability("soju.im/bouncer-networks") && !c.HasCapability("draft/bouncer-networks") {
		n.Notice("Server", "All-networks mode is selected, but bouncer discovery was not negotiated. Reconnect with the account username without /network.")
		return
	}
	n.Notice("Server", "Requesting bouncer network list…")
	d.seq++
	d.token, d.seen = fmt.Sprintf("irkki-networks-%d", d.seq), map[string]bool{}
	gen, token := n.Gen, d.token
	go func() {
		if err := c.BouncerNetworksSync(token); err != nil {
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
	d := n.discovery()
	if d.token != "" {
		return
	}
	d.seq++
	token := fmt.Sprintf("irkki-networks-%d", d.seq)
	d.token, d.rows = token, nil
	c, gen := n.IRC, n.Gen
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
	d := n.discovery()
	soju := n.BouncerKind() == "soju"
	if m.Command == "BOUNCER" && soju {
		n.sojuLine(p)
		return true
	}
	if m.Command == "FAIL" && len(p) >= 3 && p[0] == "BOUNCER" {
		n.sojuFailed(p)
		return true
	}
	if soju && d.seen != nil && m.Command == "PONG" && len(p) > 0 && p[len(p)-1] == d.token {
		// The listing is complete: what it did not name is gone.
		seen := d.seen
		d.seen, d.token = nil, ""
		n.prune(seen)
		return true
	}
	if !soju && d.token != "" {
		if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(p) >= 2 && strings.EqualFold(m.Nick(), "*status") {
			if len(d.rows) < 256 {
				d.rows = append(d.rows, p[1])
			}
			return true
		}
		if m.Command == "PONG" && len(p) > 0 && p[len(p)-1] == d.token {
			d.token = ""
			updates := core.ParseZNCNetworks(d.rows)
			if len(updates) == 0 && !core.ValidZNCNetworkTable(d.rows) {
				n.Notice("Server", "ZNC returned no network rows. Use /networks to retry.")
				return true
			}
			seen := map[string]bool{}
			for _, u := range updates {
				seen[u.ID] = true
				d.networks[u.ID] = u
				n.discovered(u)
			}
			n.prune(seen)
			return true
		}
	}
	// The control login's own chat must not duplicate the bound children; keep
	// module replies in Server.
	if m.Command == "PRIVMSG" || m.Command == "NOTICE" {
		if (strings.HasPrefix(m.Nick(), "*") || soju) && len(p) > 1 {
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

// sojuLine handles BOUNCER NETWORK and the replies to our network changes.
func (n *Network) sojuLine(p []string) {
	d := n.discovery()
	if len(p) >= 2 && !strings.EqualFold(p[0], "NETWORK") {
		verb, id := strings.ToUpper(p[0]), p[1]
		req := n.takeRequest(verb)
		if verb == "DELNETWORK" && core.ValidNetworkToken(id) {
			n.withdraw(id)
		}
		if verb != "DELNETWORK" && !n.IRC.HasCapability("soju.im/bouncer-networks-notify") && !n.IRC.HasCapability("draft/bouncer-networks-notify") {
			n.discoverSoju() // nothing else will tell us
		}
		if req != nil && req.done != nil {
			req.done(nil)
		}
		return
	}
	var prev core.DiscoveredNetwork
	if len(p) > 1 {
		prev = d.networks[p[1]]
	}
	found, ok := core.ApplySojuNetwork(prev, p)
	if !ok {
		return
	}
	if d.seen != nil {
		d.seen[found.ID] = true
	}
	if found.Removed {
		n.withdraw(found.ID)
		return
	}
	d.networks[found.ID] = found
	if found.Name != prev.Name || found.State != prev.State || found.Error != prev.Error {
		text := "Bouncer network: " + found.Name + " · " + found.State
		if found.Error != "" {
			text += " · " + found.Error
		}
		n.Notice("Server", text)
	}
	n.discovered(found)
}

func (n *Network) sojuFailed(p []string) {
	code, verb, text := p[1], strings.ToUpper(p[2]), p[len(p)-1]
	msg := "soju refused " + verb + " (" + code + "): " + text
	n.Notice("Server", msg)
	if verb == "LISTNETWORKS" && n.disco != nil {
		n.disco.seen = nil // no listing, so nothing to prune
	}
	if req := n.takeRequest(verb); req != nil && req.done != nil {
		req.done(errors.New(msg))
	}
}

// withdraw removes a network the bouncer no longer has.
func (n *Network) withdraw(id string) {
	old, known := n.discovery().networks[id]
	delete(n.disco.networks, id)
	if !known {
		old.ID = id
	}
	old.Removed = true
	n.discovered(old)
}

// prune drops the networks a complete listing did not name, including ones
// removed while we were offline.
func (n *Network) prune(seen map[string]bool) {
	var gone []string
	for id := range n.discovery().networks {
		if !seen[id] {
			gone = append(gone, id)
		}
	}
	for _, c := range n.m.Children(n) {
		id := c.Profile.NetworkID
		if _, known := n.disco.networks[id]; !known && !seen[id] {
			gone = append(gone, id)
		}
	}
	for _, id := range gone {
		n.withdraw(id)
	}
}

// discovered creates, updates or removes the child network of one upstream.
func (n *Network) discovered(found core.DiscoveredNetwork) {
	m := n.m
	id := childID(n.BouncerKind(), n.ID, found.ID)
	if found.Removed {
		if child := m.Network(id); child != nil {
			m.Remove(child)
		}
		// Withdrawn by the bouncer, not dismissed: it may come back.
		delete(m.dismissed, id)
		return
	}
	if m.dismissed[id] {
		return
	}
	if child := m.Network(id); child != nil {
		if found.Name != "" {
			child.Profile.Name = n.Profile.Name + " / " + found.Name
		}
		if found.State != "" {
			child.UpstreamState = found.State
		}
		if child.Client == nil && !child.connecting() && !child.userOff {
			child.connect(n.childProfile(child.Profile, found), n.Secret, "")
		}
		return
	}
	if len(m.Children(n)) >= core.MaxBouncerChildren {
		n.Notice("Server", "Bouncer network limit reached (32). Connect additional networks with separate profiles.")
		return
	}
	p := n.childProfile(core.Profile{}, found)
	child := m.Add(p)
	child.Parent = n
	child.UpstreamState = found.State
	child.connect(p, n.Secret, "")
}

// childProfile derives the profile of a child from the parent as it is now,
// keeping the buffer layout an existing child already has.
func (n *Network) childProfile(old core.Profile, found core.DiscoveredNetwork) core.Profile {
	p := core.ChildProfile(n.Profile, childID(n.BouncerKind(), n.ID, found.ID), found.ID, found.Name)
	p.Backend, p.Bouncer = "", n.BouncerKind()
	if old.ID != "" {
		p.BufferOrder, p.ClosedBuffers, p.HiddenBuffers = old.BufferOrder, old.ClosedBuffers, old.HiddenBuffers
		p.MutedBuffers, p.QuietBuffers, p.ReadMarkers = old.MutedBuffers, old.QuietBuffers, old.ReadMarkers
		if found.Name == "" {
			p.Name = old.Name
		}
	}
	return p
}

// connecting reports whether a session attempt is under way or scheduled.
func (n *Network) connecting() bool { return n.cancel != nil }

// Upstreams lists the networks behind a bouncer or relay, by name.
func (n *Network) Upstreams() []Upstream {
	var out []Upstream
	used := map[*Network]bool{}
	if n.disco != nil {
		for id, d := range n.disco.networks {
			c := n.m.Network(childID(n.BouncerKind(), n.ID, id))
			if c != nil {
				used[c] = true
			}
			out = append(out, Upstream{d, c})
		}
	}
	for _, c := range n.m.Children(n) {
		if !used[c] {
			name := strings.TrimPrefix(c.Label(), n.Label()+" / ")
			out = append(out, Upstream{core.DiscoveredNetwork{ID: c.Profile.NetworkID, Name: name, State: c.UpstreamState}, c})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Upstream is what the bouncer reported about one network.
func (n *Network) Upstream(id string) (core.DiscoveredNetwork, bool) {
	if n.disco == nil {
		return core.DiscoveredNetwork{}, false
	}
	d, ok := n.disco.networks[id]
	return d, ok
}

// ShowUpstreams fills the network list without a server, so demo mode and
// tests can show it.
func (n *Network) ShowUpstreams(list ...core.DiscoveredNetwork) {
	d := n.discovery()
	d.demo = true
	for _, u := range list {
		d.networks[u.ID] = u
	}
}

// AttachUpstream connects to a network of a connected bouncer again, after the
// user disconnected it.
func (n *Network) AttachUpstream(id string) {
	if !n.Ready || !n.control() {
		n.Notice("Server", "Connect the bouncer account first.")
		return
	}
	cid := childID(n.BouncerKind(), n.ID, id)
	delete(n.m.dismissed, cid)
	if c := n.m.Network(cid); c != nil {
		found, _ := n.Upstream(id)
		found.ID = id
		c.Retry.Reset()
		c.connect(n.childProfile(c.Profile, found), n.Secret, "")
		return
	}
	if found, ok := n.Upstream(id); ok {
		n.discovered(found)
	}
}

// CanManageNetworks reports whether networks can be added, changed and removed
// here: a connected soju account.
func (n *Network) CanManageNetworks() bool {
	if n.disco != nil && n.disco.demo {
		return n.Ready && n.BouncerKind() == "soju"
	}
	return n.Ready && n.control() && n.BouncerKind() == "soju" &&
		(n.IRC.HasCapability("soju.im/bouncer-networks") || n.IRC.HasCapability("draft/bouncer-networks"))
}

// AddUpstream asks soju to add a network. done runs once, with the Manager
// lock held: nil when soju accepted it, else why not.
func (n *Network) AddUpstream(u irc.BouncerNetwork, done func(error)) {
	n.request("ADDNETWORK", "", done, func(c *irc.Client) error { return c.AddBouncerNetwork(u) })
}

// ChangeUpstream asks soju to change the network u.ID.
func (n *Network) ChangeUpstream(u irc.BouncerNetwork, done func(error)) {
	n.request("CHANGENETWORK", u.ID, done, func(c *irc.Client) error { return c.ChangeBouncerNetwork(u) })
}

// RemoveUpstream asks soju to delete a network.
func (n *Network) RemoveUpstream(id string, done func(error)) {
	n.request("DELNETWORK", id, done, func(c *irc.Client) error { return c.DeleteBouncerNetwork(id) })
}

func (n *Network) request(verb, id string, done func(error), send func(*irc.Client) error) {
	if !n.CanManageNetworks() {
		if done != nil {
			done(errors.New("connect to a soju account first"))
		}
		return
	}
	if n.IRC == nil {
		if done != nil {
			done(errors.New("this is a demonstration; there is no server"))
		}
		return
	}
	req := &upstreamRequest{verb: verb, id: id, done: done}
	n.requests = append(n.requests, req)
	c, gen := n.IRC, n.Gen
	fail := func(err error) {
		if n.dropRequest(req) {
			n.Notice("Server", verb+": "+err.Error())
			if req.done != nil {
				req.done(err)
			}
		}
	}
	go func() {
		if err := send(c); err != nil {
			n.m.Update(func() {
				if n.Gen == gen {
					fail(err)
				}
			})
		}
	}()
	n.m.After(upstreamWait, func() { fail(errors.New("soju did not answer")) })
}

func (n *Network) dropRequest(req *upstreamRequest) bool {
	for i, r := range n.requests {
		if r == req {
			n.requests = append(n.requests[:i:i], n.requests[i+1:]...)
			return true
		}
	}
	return false
}

// takeRequest removes the oldest unanswered request of a kind.
func (n *Network) takeRequest(verb string) *upstreamRequest {
	for _, r := range n.requests {
		if r.verb == verb {
			n.dropRequest(r)
			return r
		}
	}
	return nil
}

func (n *Network) failRequests(err error) {
	pending := n.requests
	n.requests = nil
	for _, r := range pending {
		if r.done != nil {
			r.done(err)
		}
	}
}
