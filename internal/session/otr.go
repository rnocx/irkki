package session

import (
	"errors"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

// OTRPeer is the encryption controls of a connection, keyed by nickname. Those
// that can also report a session's state offer OTRSession(peer).
type OTRPeer interface {
	OTRRequire(peer string)
	OTRControl(peer, operation, fingerprint string) ([]string, error)
}

// OTR is how this network encrypts private conversations, or nil when Irkki
// doesn't do it here: on a WeeChat relay WeeChat's own plugin does. A direct
// IRC client offers it itself; Injected sessions are keyed by buffer id, so
// they are wrapped. The caller holds the Manager lock; the result may be used
// from any goroutine.
func (n *Network) OTR() OTRPeer {
	if c, ok := n.Client.(*relayClient); ok {
		if s, ok := c.session.(relay.OTRBuffers); ok {
			return relayOTR{c, s}
		}
		return nil
	}
	c, _ := n.Client.(OTRPeer)
	return c
}

type relayOTR struct {
	c *relayClient
	s relay.OTRBuffers
}

// openWait is how long a control waits for a conversation it had to open on
// the backend.
const openWait = 10 * time.Second

// id finds the backend's buffer for a nickname without waiting.
func (o relayOTR) id(peer string) (relay.ID, error) {
	if b, ok := o.c.buffer(peer); ok {
		return b.ID, nil
	}
	o.c.mu.RLock()
	ids := make(map[string]relay.ID, len(o.c.buffers))
	for target, b := range o.c.buffers {
		ids[target] = b.ID
	}
	o.c.mu.RUnlock()
	return relay.PickBuffer(peer, ids)
}

func (o relayOTR) OTRRequire(peer string) {
	if id, err := o.id(peer); err == nil {
		o.s.OTRRequire(id)
	}
}

// OTRControl may block, so call it off the UI goroutine.
func (o relayOTR) OTRControl(peer, operation, fingerprint string) ([]string, error) {
	id, err := o.id(peer)
	// A conversation only this window has, such as one restored from an earlier
	// run, is opened on the backend first.
	if errors.Is(err, relay.ErrNoOTRBuffer) && operation == "start" && otr.Peer(peer) {
		if o.c.openQuery(peer) == nil {
			for until := time.Now().Add(openWait); err != nil && time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
				id, err = o.id(peer)
			}
			if err == nil {
				o.s.OTRRequire(id)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return o.s.OTRControl(id, operation, fingerprint)
}

// OTRSession is asked for every row of the buffer list on every frame, so it
// only looks through the buffers already bound.
func (o relayOTR) OTRSession(peer string) (otr.Lock, bool) {
	s, ok := o.s.(interface {
		OTRSession(relay.ID) (otr.Lock, bool)
	})
	if !ok {
		return otr.LockNone, false
	}
	b, ok := o.c.buffer(peer)
	if !ok {
		// The window may spell the nickname differently from the backend.
		o.c.mu.RLock()
		for target, x := range o.c.buffers {
			if strings.EqualFold(target, peer) {
				b, ok = x, true
				break
			}
		}
		o.c.mu.RUnlock()
	}
	if !ok {
		return otr.LockNone, false
	}
	return s.OTRSession(b.ID)
}

// openQuery asks the backend to open a private conversation.
func (c *relayClient) openQuery(nick string) error {
	if nick == "" || nick == "Server" || IsChannel(nick) || strings.ContainsAny(nick, " \r\n\x00:") || strings.HasPrefix(nick, "*") {
		return errors.New("not a nickname")
	}
	return c.input("Server", "/query "+nick)
}

// WeeChatOTR hands a typed /otr line to WeeChat's own plugin, in the buffer it
// was typed in. handled is false on connections that are not a WeeChat relay.
// err is why the line was not sent, when that is known at once; a failure to
// send is passed to report later, from another goroutine. The caller holds the
// Manager lock.
func (n *Network) WeeChatOTR(buffer, text string, report func(error)) (handled bool, err error) {
	if !core.IsWeeChatBackend(n.relayBackend()) {
		return false, nil
	}
	c, ok := n.Client.(*relayClient)
	if !ok || !n.Ready {
		return true, errors.New("not connected")
	}
	if err := relay.OTRCommandError(c.session, text); err != nil {
		return true, err
	}
	go func() {
		if err := c.input(buffer, text); err != nil {
			report(err)
		}
	}()
	return true, nil
}

// ForwardCommand sends a slash command the client has no use for to the backend
// of a relay session, as input in the buffer it was typed in: WeeChat owns its
// own command registry, and Injected accepts a fixed few. handled is false on
// connections that are not a relay. err is why the line was not sent, when that
// is known at once; a failure to send is passed to report later, from another
// goroutine. The caller holds the Manager lock.
func (n *Network) ForwardCommand(buffer, text string, report func(error)) (handled bool, err error) {
	backend := n.relayBackend()
	if !core.IsWeeChatBackend(backend) && !core.IsInjectedBackend(backend) {
		return false, nil
	}
	if err := core.BackendCommandError(backend, text); err != nil {
		return true, err
	}
	if strings.ContainsAny(text, "\r\n\x00") {
		return true, errors.New("send one line at a time")
	}
	c, ok := n.Client.(*relayClient)
	if !ok || !n.Ready {
		return true, errors.New("not connected")
	}
	if err := relay.OTRCommandError(c.session, text); err != nil {
		return true, err
	}
	go func() {
		if err := c.input(buffer, text); err != nil {
			report(err)
		}
	}()
	return true, nil
}
