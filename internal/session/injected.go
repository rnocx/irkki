package session

// The networks of an Injected account: listing them, changing them and telling
// Injected to connect or disconnect them. Unlike a bouncer's, they are managed
// over the REST API, and connecting one here moves the account's own
// connection to it.

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/relay"
)

// InjectedNetwork is one network of the account and, when it has one, the
// group of buffers it shows.
type InjectedNetwork struct {
	injected.Network
	Child *Network
}

// InjectedNetworks is the account's network list as last read.
type InjectedNetworks struct {
	Networks        []InjectedNetwork
	Loaded, Loading bool
	// Err is why the last read failed.
	Err string
}

type injectedList struct {
	list            []injected.Network
	loaded, loading bool
	// again is set when the list changed while it was being read.
	again   bool
	err     string
	waiting []func(error)
}

// NetworkAction is what Injected can be told to do with a network.
type NetworkAction string

const (
	NetworkConnect    NetworkAction = "connect"
	NetworkDisconnect NetworkAction = "disconnect"
	NetworkReconnect  NetworkAction = "reconnect"
)

var errNotInjected = errors.New("connect to the Injected account first")

var errManageScope = errors.New("your Injected API token needs the manage scope to change networks; create one with manage access under Account settings → API tokens")

// injectedState is the session this network belongs to, when it is a connected
// Injected account or one of its networks.
func (n *Network) injectedState() *relayState {
	// A network keeps the pointer after the account's session ends.
	if rs := n.relayS; rs != nil && rs.manager != nil && rs.owner.relayS == rs {
		return rs
	}
	return nil
}

// HasInjectedNetworks reports whether the account's networks can be listed
// through this network.
func (n *Network) HasInjectedNetworks() bool { return n.injectedState() != nil }

// CanManageInjected reports whether the token may add, change, remove, connect
// and disconnect networks.
func (n *Network) CanManageInjected() bool {
	rs := n.injectedState()
	if rs == nil {
		return false
	}
	gate, ok := rs.manager.(interface{ APIScopeAllowed(string) bool })
	return !ok || gate.APIScopeAllowed("manage")
}

// InjectedID is the Injected ID of the network whose buffers this group holds.
func (n *Network) InjectedID() (string, bool) {
	rs := n.injectedState()
	if rs == nil || rs.owner == n {
		return "", false
	}
	for id, child := range rs.servers {
		if child == n {
			return id, true
		}
	}
	return "", false
}

// InjectedGroup reports whether this is the group of one network of an
// Injected account, connected or not. It has no connection of its own here.
func (n *Network) InjectedGroup() bool {
	return n.relayChild() && core.IsInjectedBackend(n.Parent.Profile.Backend)
}

// InjectedGroupName is what Injected calls the network of this group.
func (n *Network) InjectedGroupName() string {
	if id, ok := n.InjectedID(); ok {
		if network, ok := n.InjectedNetwork(id); ok {
			if network.Name != "" {
				return network.Name
			}
			return network.Host
		}
	}
	if n.Parent == nil {
		return n.Label()
	}
	return strings.TrimPrefix(n.Label(), n.Parent.Label()+" / ")
}

// ControlInjectedGroup is ControlInjected for the network of this group. It
// never touches the account's own session: while that is down there is nothing
// to ask, which the group's Server buffer says.
func (n *Network) ControlInjectedGroup(action NetworkAction, done func(error)) {
	report := func(err error) {
		if errors.Is(err, errNotInjected) {
			n.Notice("Server", "Injected: "+err.Error())
		}
		if done != nil {
			done(err)
		}
	}
	id, ok := n.InjectedID()
	if !ok {
		report(errNotInjected)
		return
	}
	n.ControlInjected(id, action, report)
}

// InjectedNetworks is the list read by RefreshInjected, kept up to date from
// the event stream.
func (n *Network) InjectedNetworks() InjectedNetworks {
	rs := n.injectedState()
	if rs == nil {
		return InjectedNetworks{}
	}
	out := InjectedNetworks{Loaded: rs.nets.loaded, Loading: rs.nets.loading, Err: rs.nets.err}
	for _, network := range rs.nets.list {
		out.Networks = append(out.Networks, InjectedNetwork{network, rs.servers[network.ID]})
	}
	return out
}

// InjectedNetwork finds a listed network by its Injected ID.
func (n *Network) InjectedNetwork(id string) (InjectedNetwork, bool) {
	for _, network := range n.InjectedNetworks().Networks {
		if network.ID == id {
			return network, true
		}
	}
	return InjectedNetwork{}, false
}

// RefreshInjected reads the network list again. done, which may be nil, runs
// with the Manager lock held.
func (n *Network) RefreshInjected(done func(error)) {
	rs := n.injectedState()
	if rs == nil {
		if done != nil {
			done(errNotInjected)
		}
		return
	}
	if done != nil {
		rs.nets.waiting = append(rs.nets.waiting, done)
	}
	if rs.nets.loading {
		rs.nets.again = true
		return
	}
	rs.readInjected()
}

func (rs *relayState) readInjected() {
	rs.nets.loading, rs.nets.again = true, false
	owner, gen, manager := rs.owner, rs.owner.Gen, rs.manager
	go func() {
		list, err := manager.ListNetworks(context.Background())
		owner.m.Update(func() {
			current := owner.Gen == gen && owner.relayS == rs
			if current && err == nil && rs.nets.again {
				rs.readInjected()
				return
			}
			waiting := rs.nets.waiting
			rs.nets.waiting, rs.nets.loading = nil, false
			switch {
			case !current:
				err = errNotInjected
			case err != nil:
				rs.nets.err = err.Error()
				owner.Notice("Server", "Injected: could not list networks: "+err.Error())
			default:
				rs.nets.list, rs.nets.loaded, rs.nets.err = list, true, ""
				for _, network := range list {
					if child := rs.servers[network.ID]; child != nil && network.State.Status != "" {
						child.UpstreamState = network.State.Status
					}
				}
			}
			for _, done := range waiting {
				done(err)
			}
		})
	}()
}

// SaveInjected adds a network (no ID) or changes one. Only the fields that
// differ from the listed network are sent. done runs once with the Manager
// lock held; an *injected.ConnectError means the network was saved.
func (n *Network) SaveInjected(network injected.Network, done func(error)) {
	verb, past := "save", "saved"
	if network.ID == "" {
		verb, past = "add", "added"
	}
	name := network.Name
	if name == "" {
		name = network.Host
	}
	n.manageInjected(verb+" network "+name, "Injected: "+past+" network "+name, done, func(m injected.NetworkManager) error {
		return m.SaveNetwork(context.Background(), network)
	})
}

// RemoveInjected deletes a network from the account.
func (n *Network) RemoveInjected(id string, done func(error)) {
	if known, ok := n.InjectedNetwork(id); ok && known.Bouncer {
		if done != nil {
			done(injected.ErrManagedZNC)
		}
		return
	}
	name := n.injectedName(id)
	n.manageInjected("remove network "+name, "Injected: removed network "+name, done, func(m injected.NetworkManager) error {
		return m.DeleteNetwork(context.Background(), id)
	})
}

// ControlInjected tells Injected to connect, disconnect or reconnect a network.
func (n *Network) ControlInjected(id string, action NetworkAction, done func(error)) {
	name := n.injectedName(id)
	n.manageInjected(string(action)+" "+name, "Injected: asked to "+string(action)+" "+name, done, func(m injected.NetworkManager) error {
		switch action {
		case NetworkConnect:
			return m.ConnectNetwork(context.Background(), id)
		case NetworkDisconnect:
			return m.DisconnectNetwork(context.Background(), id)
		case NetworkReconnect:
			return m.ReconnectNetwork(context.Background(), id)
		}
		return errors.New("unknown network action")
	})
}

func (n *Network) injectedName(id string) string {
	if network, ok := n.InjectedNetwork(id); ok {
		if network.Name != "" {
			return network.Name
		}
		return network.Host
	}
	if rs := n.injectedState(); rs != nil {
		if child := rs.servers[id]; child != nil {
			return child.Label()
		}
	}
	return id
}

// manageInjected runs one change off the lock, writes the outcome to the
// account's Server buffer and reads the list again.
func (n *Network) manageInjected(what, success string, done func(error), call func(injected.NetworkManager) error) {
	finish := func(err error) {
		if done != nil {
			done(err)
		}
	}
	rs := n.injectedState()
	if rs == nil {
		finish(errNotInjected)
		return
	}
	owner, gen, manager := rs.owner, rs.owner.Gen, rs.manager
	go func() {
		err := call(manager)
		owner.m.Update(func() {
			if injected.IsScopeError(err) {
				err = errManageScope
			}
			// The change happened, or not, whether or not the session is
			// still here to show it.
			var saved *injected.ConnectError
			switch {
			case errors.As(err, &saved):
				owner.Notice("Server", saved.Error())
			case err != nil:
				owner.Notice("Server", "Injected: could not "+what+": "+err.Error())
			default:
				owner.Notice("Server", success)
			}
			if owner.Gen == gen && owner.relayS == rs {
				owner.RefreshInjected(nil)
			}
			finish(err)
		})
	}()
}

// injectedResponse keeps the list and the groups in step with the session.
func (n *Network) injectedResponse(r relay.Response) {
	rs := n.injectedState()
	if rs == nil {
		return
	}
	if r.Type == "networks-changed" {
		if rs.nets.loaded || rs.nets.loading {
			rs.owner.RefreshInjected(nil)
		}
		return
	}
	if r.Type == "networks-listed" {
		var ids []string
		if json.Unmarshal(r.Body, &ids) == nil {
			n.dropUnlisted(ids)
		}
		return
	}
	var update injected.NetworkUpdate
	if json.Unmarshal(r.Body, &update) != nil || update.ID == "" {
		return
	}
	listed := slices.IndexFunc(rs.nets.list, func(x injected.Network) bool { return x.ID == update.ID })
	if r.Type == "network-removed" {
		if listed >= 0 {
			rs.nets.list = slices.Delete(slices.Clone(rs.nets.list), listed, listed+1)
		}
		if child := rs.servers[update.ID]; child != nil {
			n.dropGroup(child)
		}
		return
	}
	if child := rs.servers[update.ID]; child != nil && update.Status != "" {
		child.UpstreamState = update.Status
	}
	if listed < 0 {
		return
	}
	state := &rs.nets.list[listed].State
	if update.Modes != nil {
		state.Modes = *update.Modes
	}
	if update.IsOper != nil {
		state.IsOper = *update.IsOper
	}
	if update.ChannelCount != nil {
		state.ChannelCount = *update.ChannelCount
	}
	if update.Status == "disconnected" {
		state.Modes = ""
		state.IsOper = false
		state.ChannelCount = 0
	}
	if update.Status != "" {
		state.Status = update.Status
	}
	if update.Nickname != "" {
		state.Nickname = update.Nickname
	}
	switch {
	case update.Error != "":
		state.LastError = update.Error
	case update.Status == "connected":
		state.LastError = ""
	}
}

// dropUnlisted removes the groups of networks the account no longer has, such
// as one removed on Injected's website while Irkki was not connected.
func (n *Network) dropUnlisted(ids []string) {
	owner := n.relayS.owner
	prefix := owner.ID + "/relay/id:"
	for _, child := range owner.m.Children(owner) {
		if id, ok := strings.CutPrefix(child.ID, prefix); ok && !slices.Contains(ids, id) {
			n.dropGroup(child)
		}
	}
}

// UpstreamStatus is the state Injected reports for the network of this group,
// in lower case. It is unknown for every other network, and while the account
// is not connected, when Phase says what there is to say.
func (n *Network) UpstreamStatus() (string, bool) {
	// A guest is told only when the host has a network offline.
	if n.Guest() {
		if !n.Ready || n.UpstreamState == "" {
			return "", false
		}
		return strings.ToLower(n.UpstreamState), true
	}
	rs := n.injectedState()
	if rs == nil || rs.owner == n || !n.Ready || n.UpstreamState == "" {
		return "", false
	}
	return strings.ToLower(n.UpstreamState), true
}

// StatusText is the line that describes the network: Status, unless Injected
// does not hold a connection for it.
func (n *Network) StatusText() string {
	if status, ok := n.UpstreamStatus(); ok && status != "connected" {
		where := " on Injected"
		if n.Guest() {
			where = " on the host"
		}
		return strings.ToUpper(status[:1]) + status[1:] + where
	}
	return n.Status
}

// NetworkActions are the actions that apply to a network in the state Injected
// reports. All of them do while the state is unknown.
func NetworkActions(status string) []NetworkAction {
	switch strings.ToLower(status) {
	case "":
		return []NetworkAction{NetworkConnect, NetworkDisconnect, NetworkReconnect}
	case "connected":
		return []NetworkAction{NetworkDisconnect, NetworkReconnect}
	case "connecting", "reconnecting", "registering":
		return []NetworkAction{NetworkDisconnect}
	}
	return []NetworkAction{NetworkConnect}
}

// dropGroup removes the group of a network that is gone. A later network of
// the same name gets a new one.
func (n *Network) dropGroup(g *Network) {
	rs := n.relayS
	if g == rs.owner || g.Parent != rs.owner {
		return
	}
	for key, child := range rs.groups {
		if child == g {
			delete(rs.groups, key)
		}
	}
	for id, child := range rs.servers {
		if child == g {
			delete(rs.servers, id)
		}
	}
	for id, b := range rs.bindings {
		if b.net == g {
			delete(rs.bindings, id)
			rs.names.Delete(id)
		}
	}
	n.m.Remove(g)
	delete(n.m.dismissed, g.ID)
}

// ShowInjected gives an account that never connects a network manager and the
// groups of its networks, so demo mode and tests can show them.
func (n *Network) ShowInjected(manager injected.NetworkManager, groups map[string]*Network) {
	n.relayS = &relayState{owner: n, bindings: map[relay.ID]*binding{}, groups: map[string]*Network{}, refresh: map[relay.ID]bool{}, manager: manager, servers: groups}
	for _, g := range groups {
		g.relayS = n.relayS
	}
	list, err := manager.ListNetworks(context.Background())
	if err == nil {
		n.relayS.nets.list, n.relayS.nets.loaded = list, true
	}
}

func (n *Network) InjectedAccount() string {
	if rs := n.injectedState(); rs != nil {
		if info, ok := rs.manager.(interface{ AccountSummary() string }); ok {
			return info.AccountSummary()
		}
	}
	return ""
}

func (n *Network) InjectedReadOnly() bool {
	if rs := n.injectedState(); rs != nil {
		gate, ok := rs.manager.(interface{ APIScopeAllowed(string) bool })
		return ok && !gate.APIScopeAllowed("send")
	}
	return false
}

func (n *Network) InjectedChannelDetails(target string) string {
	if c, ok := n.Client.(*relayClient); ok && n.injectedState() != nil {
		if b, found := c.buffer(target); found {
			return injected.ChannelDetails(b.Local)
		}
	}
	return ""
}
