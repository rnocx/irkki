package session

import (
	"errors"
	"strings"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

// OTRView is what the window offers for OTR on this network: Irkki's own
// session where it runs one, and on a WeeChat relay a thin remote control for
// WeeChat's built-in plugin. Scripts use OTR, which stays nil on WeeChat.
func (n *Network) OTRView() OTRPeer {
	if p := n.OTR(); p != nil {
		return p
	}
	c, ok := n.Client.(*relayClient)
	if !ok || !core.IsWeeChatBackend(n.relayBackend()) {
		return nil
	}
	if s, ok := c.session.(relay.OTRSupport); ok {
		if have, _ := s.NativeOTR(); have {
			return weechatOTR{c}
		}
	}
	return nil
}

// weechatOTR drives WeeChat's own OTR plugin by typing its commands into the
// private buffer. The plugin answers with lines in that buffer, which the
// window shows like any other line, so the controls return no notices.
type weechatOTR struct{ c *relayClient }

func (weechatOTR) OTRRequire(string) {}

var weechatOTRCommand = map[string]string{
	"start":  "/otr start",
	"stop":   "/otr finish",
	"status": "/otr status",
	"trust":  "/otr trust",
}

func (o weechatOTR) OTRControl(peer, operation, _ string) ([]string, error) {
	if operation == "verify" {
		return nil, errors.New("WeeChat verifies by trusting the fingerprint it shows: press Status, compare it with your contact, then press Trust")
	}
	line, ok := weechatOTRCommand[operation]
	if !ok {
		return nil, errors.New("WeeChat's OTR plugin has no \"" + operation + "\" control here")
	}
	if !o.c.has(peer) {
		return nil, relay.ErrNoOTRBuffer
	}
	return nil, o.c.input(peer, line)
}

// TrustOnly marks a controller that cannot check a typed fingerprint.
func (weechatOTR) TrustOnly() bool { return true }

func (o weechatOTR) OTRSession(peer string) (otr.Lock, bool) {
	o.c.mu.RLock()
	defer o.c.mu.RUnlock()
	b, ok := o.c.buffers[peer]
	if !ok {
		for name, other := range o.c.buffers {
			if strings.EqualFold(name, peer) {
				b, ok = other, true
				break
			}
		}
	}
	if !ok {
		return otr.LockNone, false
	}
	if l, seen := o.c.otrSeen[b.ID]; seen {
		return l, true
	}
	if b.Local["otr_encrypted"] == "" {
		return otr.LockNone, false
	}
	return lockFromLocals(b.Local), true
}

// lockFromLocals reads the buffer variables the plugin keeps for its bar item.
// They are refreshed when the bar is drawn, so a relay with no bar can leave
// them stale. noteOTRLine, which follows the plugin's own messages, wins.
func lockFromLocals(local map[string]string) otr.Lock {
	switch {
	case local["otr_encrypted"] != "true":
		return otr.LockNone
	case local["otr_authenticated"] == "true":
		return otr.LockVerified
	}
	return otr.LockUnverified
}

func (c *relayClient) has(target string) bool {
	_, ok := c.buffer(target)
	return ok
}

// noteOTRLine follows a session by what the plugin prints in the private
// buffer. The wording is the plugin's English text, so a WeeChat running in
// another language falls back to the buffer variables.
func (c *relayClient) noteOTRLine(id relay.ID, line relay.Line) {
	if strings.TrimSpace(appearance.Plain(line.Prefix)) != "=otr=" {
		return
	}
	text := appearance.Plain(line.Message)
	var l otr.Lock
	switch {
	case strings.Contains(text, "Authenticated OTR session started"),
		strings.Contains(text, "is now authenticated"),
		strings.Contains(text, "SMP verification succeeded"),
		strings.Contains(text, "The peer's identity has been verified"):
		l = otr.LockVerified
	case strings.Contains(text, "Unauthenticated OTR session started"),
		strings.Contains(text, "is no longer authenticated"),
		strings.Contains(text, "You have not verified the peer's identity"):
		l = otr.LockUnverified
	case strings.Contains(text, "OTR session ended"),
		strings.Contains(text, "has ended the OTR session"),
		strings.Contains(text, "This conversation is not encrypted"),
		strings.Contains(text, "There is no OTR session to finish"):
		l = otr.LockNone
	default:
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.otrSeen == nil {
		c.otrSeen = map[relay.ID]otr.Lock{}
	}
	c.otrSeen[id] = l
}

// dropOTR forgets the session of a buffer the relay closed.
func (c *relayClient) dropOTR(id relay.ID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.otrSeen, id)
}
