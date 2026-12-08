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
func (c *Client) otrBudget(target string) int {
	c.capMu.RLock()
	nick := c.nick
	c.capMu.RUnlock()
	prefix := 1 + max(64, len(nick)) + 1 + max(32, len(c.config.User)) + 1 + 253 + 1
	return 510 - prefix - len("PRIVMSG "+target+" :")
}
func (c *Client) writeOTR(peer, text string) error {
	if !otr.Peer(peer) || !strings.HasPrefix(text, "?OTR") || len(text) > c.otrBudget(peer) {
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
	return c.write("PRIVMSG " + peer + " :" + text)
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
	return c.otr.Control(operation, peer, fingerprint, c.otrBudget(peer), c.writeOTR)
}
func (c *Client) sendOTR(target, text string, action bool, parts []string) (handled, echo bool, err error) {
	if c.otr == nil {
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
	_, err = c.otr.Send(target, payload, c.otrBudget(target), c.writeOTR, func() error {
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
	protocol := strings.HasPrefix(text, "?OTR")
	if self && protocol {
		return m, nil, true
	} // ciphertext echoes never replace local plaintext echoes
	if !toUs || self {
		return m, nil, false
	}
	if protocol {
		// Replayed AKE must not change a live session. Batch history bypasses this
		// path entirely; old unbatched bouncer backlog is also never negotiated.
		if stamp, err := time.Parse(time.RFC3339Nano, m.Tags["time"]); err == nil && time.Since(stamp) > time.Minute {
			m.Params[1] = "[OTR history: ciphertext cannot be replayed]"
			return m, nil, false
		}
		plain, notices, err := c.otr.Receive(m.Nick(), text, c.otrBudget(m.Nick()), c.writeOTR)
		if err != nil {
			return m, []string{"OTR: " + err.Error()}, true
		}
		if plain == "" {
			return m, notices, true
		}
		label := "[OTR] "
		for _, notice := range notices {
			if strings.Contains(notice, "UNVERIFIED OTR fingerprint") {
				label = "[OTR UNVERIFIED] "
			}
		}
		// Keep the CTCP ACTION framing for the existing IRC parser.
		if strings.HasPrefix(plain, "\x01ACTION ") && strings.HasSuffix(plain, "\x01") {
			m.Params[1] = "\x01ACTION " + label + strings.TrimSuffix(strings.TrimPrefix(plain, "\x01ACTION "), "\x01") + "\x01"
		} else if strings.ContainsRune(plain, '\x01') {
			return m, []string{"OTR: unsupported encrypted CTCP was discarded"}, true
		} else {
			m.Params[1] = label + plain
		}
		return m, notices, false
	}
	required, err := c.otr.Required(m.Nick())
	if err != nil {
		return m, []string{"OTR: " + err.Error()}, true
	}
	if required {
		m.Params[1] = "[UNENCRYPTED] " + text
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
