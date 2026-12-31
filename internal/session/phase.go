package session

import (
	"fmt"
	"time"
)

// Phase is where a network is in its connection life, for the sidebar and the
// Connections dialog.
type Phase int

const (
	// PhaseOffline: not connected and nothing scheduled.
	PhaseOffline Phase = iota
	// PhaseConnecting: dialing or registering.
	PhaseConnecting
	// PhaseConnected: registered and usable.
	PhaseConnected
	// PhaseReconnecting: the link dropped and a retry is scheduled.
	PhaseReconnecting
)

// String is the short state name shown next to a profile.
func (p Phase) String() string {
	switch p {
	case PhaseConnecting:
		return "Connecting"
	case PhaseConnected:
		return "Connected"
	case PhaseReconnecting:
		return "Reconnecting"
	}
	return "Offline"
}

// Phase reports the connection state. Caller holds the lock.
func (n *Network) Phase() Phase {
	switch {
	case n.Ready:
		return PhaseConnected
	case n.retrying && n.Client == nil:
		return PhaseReconnecting
	case n.Client != nil || n.cancel != nil:
		return PhaseConnecting
	}
	return PhaseOffline
}

// Listed reports whether the network belongs in the sidebar: it is connected,
// connecting, waiting to reconnect (or paused with CancelRetry), or it hangs
// under a bouncer or relay
// connection that is, unless the user switched it off. A network the user
// disconnected, or one whose connection ended with no retry, is not listed;
// its buffers stay in memory and return when it connects again. Caller holds
// the lock.
func (n *Network) Listed() bool {
	if n.Parent != nil {
		return n.Parent.Listed() && !n.userOff
	}
	return n.Phase() != PhaseOffline || n.retryPaused
}

// Show brings back the group of an Injected network that CloseBuffer hid.
func (n *Network) Show() {
	if n.InjectedGroup() || n.Guest() && n.Parent != nil {
		n.userOff = false
	}
}

// UserDisconnect is Disconnect for an action of the user (/disconnect, closing
// the Server buffer of a network that is not Injected's): the network leaves the sidebar and does not retry. A
// relay group is carried by its parent, so the parent disconnects, except for
// a network of an Injected account: Injected is told to disconnect that one.
func (n *Network) UserDisconnect() {
	if n.InjectedGroup() {
		n.ControlInjectedGroup(NetworkDisconnect, nil)
		return
	}
	if n.Parent != nil && n.relayChild() {
		n.Parent.UserDisconnect()
		return
	}
	n.Retry.Reset()
	n.Disconnect()
	if n.Parent != nil {
		n.userOff = true
	}
}

// ShowRetry puts the network in the reconnecting (or, with paused, the paused)
// state without starting a timer, so demo mode and tests can show it. attempt
// is the number of tries so far.
func (n *Network) ShowRetry(delay time.Duration, attempt int, paused bool) {
	n.Retry.Attempts = attempt
	n.retrying, n.retryPaused = !paused, paused
	n.RetryAt = time.Now().Add(delay)
	if paused {
		n.Status = "Offline · retry canceled"
		return
	}
	n.Status = fmt.Sprintf("Disconnected · reconnect in %ds", int(delay.Seconds()))
}
