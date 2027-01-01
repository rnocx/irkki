package session

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

// Connect starts, or restarts, the session of a profile. totp is a fresh
// authenticator code for WeeChat relays that asked for one.
func (m *Manager) Connect(p core.Profile, password, totp string) *Network {
	for id := range m.dismissed {
		if id == p.ID || strings.HasPrefix(id, p.ID+"/") {
			delete(m.dismissed, id)
		}
	}
	n := m.Add(p)
	n.connect(p, password, totp)
	return n
}

func (n *Network) connect(p core.Profile, password, totp string) {
	n.Disconnect()
	n.dropChangedChildren(p)
	n.userOff, n.retrying, n.retryPaused = false, false, false
	if password == "" {
		password = p.Password
	}
	n.reset(p)
	n.loadPlayback(p)
	n.Secret = password
	n.NeedTOTP = false
	ctx, cancel := context.WithCancel(n.m.ctx)
	n.cancel = cancel
	n.Gen++
	gen := n.Gen
	n.Status = "Connecting · " + n.Label()
	n.Diag.Dial()
	where := p.Address
	if p.Backend == guestBackend {
		where = n.Label() // a relay's address stays off the screen
	}
	n.Notice("Server", "Connecting to "+where+"…")
	if p.Backend == guestBackend {
		go n.dialGuest(ctx, gen, p, password)
		return
	}
	if p.Backend == "weechat" || core.IsInjectedBackend(p.Backend) {
		go n.dialRelay(ctx, gen, p, password, totp)
		return
	}
	go n.dialIRC(ctx, gen, p, password)
}

func (n *Network) failed(gen int, err error) {
	n.m.Update(func() {
		if n.Gen == gen {
			n.lost(gen, err)
		}
	})
}

func (n *Network) dialIRC(ctx context.Context, gen int, p core.Profile, password string) {
	dial, tlsConfig, err := core.Transport(p)
	if err != nil {
		n.failed(gen, &irc.AuthError{Reason: err.Error()})
		return
	}
	cfg := irc.Config{
		OTRAccount: p.ID, Debugf: core.Debugf, Bouncer: p.Bouncer, BindNetwork: p.NetworkID,
		Address: p.Address, Nick: p.Nick, User: p.Nick, RealName: "Irkki IRC",
		SASLUser: p.SASLUser, SASLPassword: password,
		Plain: p.DisableTLS, TLSConfig: tlsConfig, DialContext: dial,
	}
	if p.Bouncer != "" && p.NetworkID == "" {
		// A bouncer control login talks to *status and friends, which OTR
		// refuses as targets; it carries no private chat of its own.
		cfg.OTRAccount = ""
	}
	if p.Bouncer == "znc" && p.SASLUser != "" {
		// ZNC picks the network from the PASS line, not from SASL or BIND.
		cfg.ServerPassword = core.ZNCLogin(p.SASLUser, p.NetworkID) + ":" + password
		cfg.SASLUser, cfg.SASLPassword, cfg.BindNetwork = "", "", ""
	}
	client, err := irc.Connect(ctx, cfg)
	if err != nil {
		n.failed(gen, err)
		return
	}
	stale := false
	n.m.Update(func() {
		if n.Gen != gen {
			stale = true
			return
		}
		n.IRC, n.Client = client, client
		n.Status = "Registering · " + n.Label()
	})
	if stale {
		client.Close()
		return
	}
	events := make(chan irc.Event, 64)
	go client.Run(ctx, events)
	hooks, netID, netName := n.m.Hooks, p.ID, p.Name
	for e := range events {
		e := e
		if hooks != nil && e.Err == nil && e.History == nil && e.Status == "" &&
			(e.Message.Command == "PRIVMSG" || e.Message.Command == "NOTICE" || e.Message.Command == "JOIN" || e.Message.Command == "PART" || e.Message.Command == "QUIT") {
			var drop bool
			if e.Message, drop = hooks.FilterIRC(netID, netName, e.Message); drop {
				continue
			}
		}
		n.m.Update(func() {
			if n.Gen == gen {
				n.handleIRC(gen, e)
			}
		})
	}
	n.m.Update(func() {
		if n.Gen == gen && ctx.Err() == nil {
			n.lost(gen, errors.New("IRC event stream closed"))
		}
	})
}

// lost handles a dropped or failed connection and schedules a reconnect when
// the profile asks for one. Caller holds the lock.
func (n *Network) lost(gen int, err error) {
	if n.Gen != gen {
		return
	}
	n.Diag.End(n.IRC, err)
	// A guest is sent the host's window again, so it has nothing to recover.
	guest := n.Profile.Backend == guestBackend
	if (n.Ready || n.Recovery.Active) && !guest {
		n.beginRecovery() // before teardown drops the client
	}
	n.teardown()
	n.emit("disconnect")
	n.Notice("Server", "Connection lost: "+err.Error())
	n.certificateRefused(err)
	n.pauseChildren()
	// A snapshot the host can't fit would be refused again.
	decision, delay := n.Retry.Next(err, n.Profile.Reconnect && !errors.Is(err, relayapi.ErrSnapshotTooLarge))
	switch decision {
	case core.ReconnectDenied:
		n.Status = "Authentication failed · reconnect stopped"
		// The host turning a guest away says nothing about its password.
		var auth *relay.AuthError
		if guest && errors.As(err, &auth) && auth.Reason == relayapi.DisconnectedReason {
			n.Status = "Offline · disconnected by the host"
		}
		return
	case core.ReconnectOff:
		n.Status = "Offline · connection lost"
		return
	}
	n.m.emit("reconnecting", map[string]any{"network": n.Profile.Name, "attempt": n.Retry.Attempts, "delay": delay.Seconds()})
	n.scheduleRetry(delay)
}

// scheduleRetry waits delay, then dials again. Caller holds the lock.
func (n *Network) scheduleRetry(delay time.Duration) {
	n.Diag.Retry(delay)
	n.retrying, n.retryPaused = true, false
	n.RetryAt = time.Now().Add(delay)
	n.Status = fmt.Sprintf("Disconnected · reconnect in %ds", int(delay.Seconds()))
	n.Notice("Server", fmt.Sprintf("Reconnecting in %ds…", int(delay.Seconds())))
	next := n.Gen
	ctx, cancel := context.WithCancel(n.m.ctx)
	n.cancel = cancel
	go func() {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		n.m.Update(func() {
			if n.Gen != next || ctx.Err() != nil {
				return
			}
			n.Status = "Reconnecting · " + n.Label()
			n.connect(n.Profile, n.Secret, "")
		})
	}()
}

// CancelRetry stops a pending reconnect without leaving the sidebar: the
// network stays listed, offline, and ResumeRetry continues the backoff where
// it stopped. It reports whether a retry was pending.
func (n *Network) CancelRetry() bool {
	if n.Parent != nil && n.relayChild() {
		return n.Parent.CancelRetry()
	}
	if !n.retrying || n.Client != nil {
		return false
	}
	if n.cancel != nil {
		n.cancel()
		n.cancel = nil
	}
	n.Gen++
	n.retrying, n.retryPaused = false, true
	n.Diag.Retry(0)
	n.Status = "Offline · retry canceled"
	return true
}

// RetryPaused reports whether CancelRetry stopped a reconnect that
// ResumeRetry can continue.
func (n *Network) RetryPaused() bool {
	if n.Parent != nil && n.relayChild() {
		return n.Parent.RetryPaused()
	}
	return n.retryPaused
}

// ResumeRetry schedules the reconnect that CancelRetry stopped, using the
// delay of the attempt it interrupted. It reports whether anything resumed.
func (n *Network) ResumeRetry() bool {
	if n.Parent != nil && n.relayChild() {
		return n.Parent.ResumeRetry()
	}
	if !n.retryPaused {
		return false
	}
	n.scheduleRetry(core.ReconnectDelay(n.Retry.Attempts - 1))
	return true
}

// teardown closes the transport and invalidates every queued callback.
func (n *Network) teardown() {
	if n.cancel != nil {
		n.cancel()
		n.cancel = nil
	}
	if n.Client != nil {
		n.Client.Close()
	}
	n.Client, n.IRC, n.Relay = nil, nil, nil
	n.failRequests(errors.New("the connection to the bouncer closed"))
	n.relayS, n.guest = nil, nil
	n.List = nil
	n.Gen++
	n.Ready = false
	n.Typing = core.NewTyping(n.State.Roster.Fold)
	n.sender.Stop()
	n.hist = map[string]time.Time{}
}

// Disconnect closes the session but keeps the transcript.
func (n *Network) Disconnect() {
	was := n.Ready || n.Client != nil
	n.teardown()
	n.retrying, n.retryPaused = false, false
	n.pauseChildren()
	if was || n.Status != "Offline" {
		n.Status = "Offline · disconnected"
	}
}

// pauseChildren stops the connections that hang off this one. Bouncer children
// come back when discovery reports them again; relay groups when the relay does.
func (n *Network) pauseChildren() {
	for _, c := range n.m.Children(n) {
		if c.relayChild() {
			c.List = nil
			c.Ready = false
			c.Client, c.guest = nil, nil
			c.Status = "Offline · waiting for " + n.Label()
			continue
		}
		c.Disconnect()
		c.userOff = false
		c.Status = "Offline · waiting for " + n.Label()
	}
}

func (n *Network) relayChild() bool {
	return n.Parent != nil && strings.HasPrefix(n.ID, n.Parent.ID+"/relay/")
}

// Reconnect restarts the session with the stored credentials.
func (n *Network) Reconnect() {
	if n.Parent != nil && n.relayChild() {
		n.Parent.Reconnect()
		return
	}
	n.Retry.Reset()
	n.connect(n.Profile, n.Secret, "")
}

// Remove drops a child network (a bouncer network the user dismissed).
func (m *Manager) Remove(n *Network) {
	for _, c := range append([]*Network(nil), m.Children(n)...) {
		m.Remove(c)
	}
	n.flush()
	n.savePlayback()
	n.Disconnect()
	for i, o := range m.Nets {
		if o == n {
			m.Nets = append(m.Nets[:i], m.Nets[i+1:]...)
			break
		}
	}
	if n.Parent != nil {
		m.dismissed[n.ID] = true
	}
	if m.OnNetworkRemoved != nil {
		m.OnNetworkRemoved(n)
	}
}

// emit tells scripts about a connection-level event of this network.
func (n *Network) emit(event string) {
	n.m.emit(event, map[string]any{"network": n.Profile.Name})
}

func (m *Manager) emit(event string, fields map[string]any) {
	if m.Hooks != nil {
		m.Hooks.Emit(event, fields)
	}
}
