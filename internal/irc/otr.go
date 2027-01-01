package irc

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/otr"
)

func newOTRAccount(cfg Config) (*otr.Account, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	key := sha256.Sum256([]byte(cfg.OTRAccount + "\x00" + strings.ToLower(cfg.Address) + "\x00" + cfg.BindNetwork + "\x00" + strings.ToLower(cfg.User)))
	return otr.New(filepath.Join(dir, "irkki", "otr", fmt.Sprintf("%x", key)), cfg.Nick), nil
}

// prefixRoom is how many bytes the server may put in front of our lines. Until
// our real hostmask has been seen it assumes the longest one a server allows,
// which only leaves room for about 150 bytes of text.
func (c *Client) prefixRoom() int {
	c.capMu.RLock()
	nick, own := c.nick, c.ownPrefix
	c.capMu.RUnlock()
	prefix := 1 + max(64, len(nick)) + 1 + max(32, len(c.config.User)) + 1 + 253 + 1
	if own != "" {
		prefix = min(prefix, otr.PrefixRoom(own))
	}
	return prefix
}

// TextRoom is how much text fits in one PRIVMSG to target after the server
// adds our hostmask.
func (c *Client) TextRoom(target string) int {
	return 510 - c.prefixRoom() - len("PRIVMSG "+target+" :")
}

// learnPrefix keeps our own hostmask from what the server tells us: the welcome
// line, anything it relays with our nick as sender, a changed host, a nick change.
func (c *Client) learnPrefix(m Message) {
	c.capMu.Lock()
	defer c.capMu.Unlock()
	fromNick := func(prefix string) string { n, _, _ := strings.Cut(prefix, "!"); return n }
	full := func(p string) bool {
		return strings.Contains(p, "!") && strings.Contains(p, "@") && !strings.ContainsAny(p, " \r\n")
	}
	switch {
	case m.Command == "001" && len(m.Params) > 1:
		words := strings.Fields(m.Params[len(m.Params)-1])
		if len(words) > 0 && full(words[len(words)-1]) && strings.EqualFold(fromNick(words[len(words)-1]), c.nick) {
			c.ownPrefix = words[len(words)-1]
		}
	case m.Command == "NICK" && len(m.Params) > 0:
		if old := fromNick(c.ownPrefix); c.ownPrefix != "" && strings.EqualFold(m.Nick(), old) {
			c.ownPrefix = m.Params[0] + c.ownPrefix[len(old):]
		}
	case m.Command == "CHGHOST" && len(m.Params) > 1 && strings.EqualFold(m.Nick(), c.nick):
		c.ownPrefix = c.nick + "!" + m.Params[0] + "@" + m.Params[1]
	case m.Command == "396" && len(m.Params) > 1 && c.ownPrefix != "":
		if user, _, ok := strings.Cut(strings.TrimPrefix(c.ownPrefix[strings.Index(c.ownPrefix, "!"):], "!"), "@"); ok {
			c.ownPrefix = fromNick(c.ownPrefix) + "!" + user + "@" + m.Params[1]
		}
	case full(m.Prefix) && strings.EqualFold(fromNick(m.Prefix), c.nick):
		c.ownPrefix = m.Prefix
	}
}
func (c *Client) writeOTR(peer, text string) error {
	if !otr.Peer(peer) || !otr.IsFrame(text) || len(text) > c.TextRoom(peer) {
		return fmt.Errorf("invalid OTR frame")
	}
	// Handshakes can span dozens of frames. Pace them independently of Lua's
	// send limit so IRC servers can drain their flood queues during negotiation.
	c.otrWireMu.Lock()
	defer c.otrWireMu.Unlock()
	if wait := time.Until(c.otrWireAt.Add(c.otrWireEvery)); wait > 0 {
		time.Sleep(wait)
	}
	c.otrWireAt = time.Now()
	c.traceOTR("send", peer, text)
	return c.write("PRIVMSG " + peer + " :" + text)
}

// traceOTR logs the shape of one protocol frame when tracing is on: which way,
// with whom, how big and what kind. Never the frame itself.
func (c *Client) traceOTR(dir, peer, text string) {
	if c.config.Debugf != nil {
		c.config.Debugf("otr %s peer=%s len=%d kind=%s", dir, peer, len(text), otr.FrameKind(text))
	}
}

// OTRControl is exposed through Lua. It must run on a worker: key generation
// and writes can block. No script is needed to keep encryption enforced.
func (c *Client) OTRRequire(peer string) {
	if c.otr != nil {
		c.otr.Require(peer)
	}
}

func (c *Client) OTRControl(peer, operation, fingerprint string) ([]string, error) {
	if c.otr == nil {
		return nil, fmt.Errorf("OTR storage is not configured for this connection")
	}
	return c.otr.Control(operation, peer, fingerprint, c.TextRoom(peer), c.writeOTR)
}
func (c *Client) sendOTR(target, text string, action bool, parts []string) (handled, echo bool, err error) {
	if c.otr == nil {
		return false, false, nil
	}
	// *status and the other modules of a bouncer are not nicknames anyone can
	// take, and speak no OTR.
	if c.config.Bouncer != "" && strings.HasPrefix(target, "*") {
		return false, false, nil
	}
	if !otr.Peer(target) {
		if !strings.HasPrefix(target, "#") && !strings.HasPrefix(target, "&") {
			return true, false, fmt.Errorf("OTR-enabled connections require a plain nickname or channel target")
		}
		return false, false, nil
	}
	payload := text
	if action {
		payload = "\x01ACTION " + text + "\x01"
	}
	_, err = c.otr.Send(target, payload, c.TextRoom(target), c.writeOTR, func() error {
		var e error
		echo, e = c.sendPlainChat(target, parts, action)
		return e
	})
	return true, echo, err
}
func (c *Client) receiveOTR(m Message) (Message, []string, bool) {
	if c.otr == nil || (m.Command != "PRIVMSG" && m.Command != "NOTICE") || len(m.Params) < 2 {
		return m, nil, false
	}
	target, text := m.Params[0], m.Params[1]
	if !otr.Peer(target) || !otr.Peer(m.Nick()) {
		return m, nil, false
	}
	c.capMu.RLock()
	self := strings.EqualFold(m.Nick(), c.nick)
	toUs := strings.EqualFold(target, c.nick)
	c.capMu.RUnlock()
	protocol := otr.IsFrame(text)
	if self && protocol {
		return m, nil, true
	} // ciphertext echoes never replace local plaintext echoes
	if !toUs || self {
		return m, nil, false
	}
	// A sender or server may cut a long frame in two lines. Put it back.
	joined, wait := c.otrJoin.Join(m.Nick(), text, time.Now())
	if wait {
		return m, nil, true
	}
	if joined != text {
		text = joined
		m.Params[1] = joined
		protocol = otr.IsFrame(text)
	}
	if protocol {
		// Replayed AKE must not change a live session. Batch history bypasses this
		// path entirely; old unbatched bouncer backlog is also never negotiated.
		if stamp, err := time.Parse(time.RFC3339Nano, m.Tags["time"]); err == nil && time.Since(stamp) > time.Minute {
			m.Params[1] = "[OTR history: ciphertext cannot be replayed]"
			return m, nil, false
		}
		c.traceOTR("recv", m.Nick(), text)
		plain, notices, err := c.otr.Receive(m.Nick(), text, c.TextRoom(m.Nick()), c.writeOTR)
		if c.config.Debugf != nil {
			c.config.Debugf("otr handled peer=%s err=%v notices=%q decrypted=%t", m.Nick(), err, notices, plain != "")
		}
		if err != nil {
			return m, []string{"OTR: " + err.Error()}, true
		}
		if plain == "" {
			return m, notices, true
		}
		// The lock is data on the message, not text in it.
		lock := c.otr.Trust(m.Nick())
		if lock == otr.LockNone {
			lock = otr.LockUnverified // it decrypted, so never present it as plain
		}
		if m.Tags == nil {
			m.Tags = map[string]string{}
		}
		m.Tags[otr.LockTag] = string(lock)
		// Keep the CTCP ACTION framing for the existing IRC parser.
		if strings.HasPrefix(plain, "\x01ACTION ") && strings.HasSuffix(plain, "\x01") {
			m.Params[1] = "\x01ACTION " + strings.TrimSuffix(strings.TrimPrefix(plain, "\x01ACTION "), "\x01") + "\x01"
		} else if strings.ContainsRune(plain, '\x01') {
			return m, []string{"OTR: unsupported encrypted CTCP was discarded"}, true
		} else {
			m.Params[1] = plain
		}
		return m, notices, false
	}
	required, err := c.otr.Required(m.Nick())
	if err != nil {
		return m, []string{"OTR: " + err.Error()}, true
	}
	if required {
		if m.Tags == nil {
			m.Tags = map[string]string{}
		}
		m.Tags[otr.LockTag] = string(otr.LockPlain)
	}
	return m, nil, false
}

// otrNotices turns what the OTR engine reports into status events for the
// conversation with peer. A session that came up unverified needs the user to
// act, so say how: sending stays blocked until the fingerprint is confirmed.
func otrNotices(peer string, notices []string) []Event {
	var out []Event
	for _, notice := range notices {
		if peer == "" || strings.HasPrefix(notice, "OTR request from") {
			out = append(out, Event{Status: notice, StatusPeer: peer})
		} else {
			out = append(out, Event{Status: "[OTR] " + notice, StatusPeer: peer})
		}
		if strings.Contains(notice, "UNVERIFIED") && strings.Contains(notice, "peer fingerprint") {
			out = append(out, Event{Status: "[OTR] The session is encrypted but " + peer + " is not verified, so your messages are held. Check their fingerprint with them another way, then run /otr verify <their fingerprint>.", StatusPeer: peer})
		}
	}
	return out
}

// OTRSession is the state of the session with peer, for a conversation's header.
// Unlike OTRLock it describes the session, not how a line will be marked, and it
// never waits for the engine.
func (c *Client) OTRSession(peer string) (otr.Lock, bool) {
	if c.otr == nil {
		return otr.LockNone, false
	}
	return c.otr.Session(peer)
}

// OTRPlaintextRevision changes when any peer is allowed back to plaintext. It
// never waits for the engine.
func (c *Client) OTRPlaintextRevision() uint64 {
	if c.otr == nil {
		return 0
	}
	return c.otr.PlaintextRevision()
}

// OTRLock is what to show next to a line we are about to send to peer. While
// encryption is required a send only goes out encrypted and verified, so
// that's what it shows; a send that is refused is marked failed instead.
func (c *Client) OTRLock(peer string) otr.Lock {
	if c.otr == nil {
		return otr.LockNone
	}
	if required, err := c.otr.Required(peer); err == nil && required {
		if c.otr.Stopped(peer) {
			return otr.LockPlain // the user ended the session, so it goes unencrypted
		}
		return otr.LockVerified
	}
	return otr.LockNone
}

// RequiresEncryption reports whether plaintext is disallowed for this peer.
// Treat an unreadable policy as protected.
func (c *Client) RequiresEncryption(peer string) bool {
	if c.otr == nil {
		return false
	}
	required, err := c.otr.Required(peer)
	return err != nil || required
}
