package irc

import (
	"sort"
	"strings"
)

var supportedCaps = []string{"message-tags", "server-time", "multi-prefix", "away-notify", "account-notify", "account-tag", "extended-join", "userhost-in-names", "chghost", "invite-notify", "echo-message", "standard-replies", "batch", "draft/chathistory", "chathistory", "draft/read-marker", "soju.im/read", "znc.in/self-message", "znc.in/playback", "soju.im/bouncer-networks", "soju.im/bouncer-networks-notify", "draft/bouncer-networks", "draft/bouncer-networks-notify"}

type capState struct {
	offered       map[string]string
	enabled       map[string]bool
	pending       map[string]bool
	listed, ended bool
}

func newCapState() *capState {
	return &capState{offered: map[string]string{}, enabled: map[string]bool{}, pending: map[string]bool{}}
}
func (c *Client) HasCapability(name string) bool {
	c.capMu.RLock()
	defer c.capMu.RUnlock()
	return c.caps != nil && c.caps.enabled[name]
}
func (c *Client) Capabilities() []string {
	c.capMu.RLock()
	defer c.capMu.RUnlock()
	var caps []string
	if c.caps != nil {
		for name, on := range c.caps.enabled {
			if on {
				caps = append(caps, name)
			}
		}
	}
	sort.Strings(caps)
	return caps
}
func (c *Client) finishCaps() error {
	c.capMu.Lock()
	defer c.capMu.Unlock()
	return c.finishCapsLocked()
}
func (c *Client) finishCapsLocked() error {
	if c.caps == nil {
		return c.write("CAP END")
	}
	s := c.caps
	if s.ended || !s.listed || len(s.pending) > 0 || (c.auth != nil && !c.auth.done) {
		return nil
	}
	if c.config.BindNetwork != "" {
		if !s.enabled["soju.im/bouncer-networks"] && !s.enabled["draft/bouncer-networks"] {
			return &AuthError{Reason: "bouncer does not support binding this network"}
		}
		if err := c.write("BOUNCER BIND " + c.config.BindNetwork); err != nil {
			return err
		}
	}
	s.ended = true
	return c.write("CAP END")
}
func (c *Client) capMessage(m Message) (bool, error) {
	if m.Command != "CAP" && m.Command != "421" && m.Command != "001" {
		return false, nil
	}
	c.capMu.Lock()
	defer c.capMu.Unlock()
	if c.caps == nil {
		if c.auth == nil {
			return false, nil
		}
		c.caps = newCapState()
	}
	s := c.caps
	required := c.auth != nil && !c.auth.done
	fail := func(reason string) (bool, error) { return true, &AuthError{Reason: reason} }
	if m.Command == "001" { // Older servers can complete registration without CAP.
		if required {
			return fail("server completed registration without required SASL authentication")
		}
		s.ended = true
		return false, nil
	}
	if m.Command == "421" {
		if len(m.Params) < 2 || !strings.EqualFold(m.Params[1], "CAP") {
			return false, nil
		}
		if required {
			return fail("server does not support capability negotiation")
		}
		s.ended = true
		s.pending = map[string]bool{}
		return true, nil
	}
	if len(m.Params) < 3 {
		return true, nil
	}
	sub := strings.ToUpper(m.Params[1])
	caps := strings.Fields(m.Params[len(m.Params)-1])
	request := func(names []string) error {
		if len(names) == 0 {
			return c.finishCapsLocked()
		}
		for _, name := range names {
			s.pending[name] = true
		}
		return c.write("CAP REQ :" + strings.Join(names, " "))
	}
	switch sub {
	case "LS", "NEW":
		for _, raw := range caps {
			name, value, _ := strings.Cut(raw, "=")
			s.offered[name] = value
		}
		if sub == "LS" && len(m.Params) > 3 && m.Params[2] == "*" {
			return true, nil
		}
		if sub == "LS" {
			if s.listed {
				return true, nil
			}
			s.listed = true
			s.enabled["cap-notify"] = true // Implicit in CAP 302.
		}
		newNames := map[string]bool{}
		for _, raw := range caps {
			name, _, _ := strings.Cut(raw, "=")
			newNames[name] = true
		}
		var names []string
		for _, name := range supportedCaps {
			if strings.Contains(name, "bouncer-networks") {
				if c.config.Bouncer != "soju" && (c.config.Bouncer != "" || strings.Contains(c.config.SASLUser, "/")) {
					continue
				}
				base := "soju.im/bouncer-networks"
				if _, ok := s.offered["draft/bouncer-networks"]; ok {
					base = "draft/bouncer-networks"
				}
				if name != base && name != base+"-notify" {
					continue
				}
				if strings.HasSuffix(name, "-notify") && c.config.BindNetwork != "" {
					continue
				}
			}
			if name == "chathistory" {
				if _, ok := s.offered["draft/chathistory"]; ok {
					continue
				}
			}
			if name == "soju.im/read" {
				if _, ok := s.offered["draft/read-marker"]; ok {
					continue
				}
			}
			if name == "chathistory" || name == "draft/chathistory" || name == "znc.in/playback" {
				if _, ok := s.offered["batch"]; !ok {
					continue
				}
				if _, ok := s.offered["server-time"]; !ok {
					continue
				}
				if _, ok := s.offered["message-tags"]; !ok && name != "znc.in/playback" {
					continue
				}
			}

			if sub == "NEW" && !newNames[name] {
				continue
			}
			if _, ok := s.offered[name]; ok && !s.enabled[name] && !s.pending[name] {
				names = append(names, name)
			}
		}
		if required && sub == "LS" {
			value, ok := s.offered["sasl"]
			plain := value == ""
			for _, mechanism := range strings.Split(value, ",") {
				plain = plain || mechanism == "PLAIN"
			}
			if !ok || !plain {
				return fail("server does not offer SASL PLAIN")
			}
			names = append(names, "sasl")
		}
		return true, request(names)
	case "ACK", "NAK":
		for _, raw := range caps {
			name, _, _ := strings.Cut(strings.TrimPrefix(raw, "-"), "=")
			if !s.pending[name] {
				continue
			}
			delete(s.pending, name)
			enabled := sub == "ACK" && !strings.HasPrefix(raw, "-")
			if enabled {
				s.enabled[name] = true
			} else {
				delete(s.enabled, name)
			}
			if name == "sasl" && required {
				if !enabled {
					return fail("server rejected SASL capability")
				}
				if !c.auth.requested {
					c.auth.requested = true
					if err := c.write("AUTHENTICATE PLAIN"); err != nil {
						return true, err
					}
				}
			}
		}
		return true, c.finishCapsLocked()
	case "DEL":
		for _, raw := range caps {
			name, _, _ := strings.Cut(raw, "=")
			delete(s.offered, name)
			delete(s.enabled, name)
			delete(s.pending, name)
			if name == "sasl" && required {
				return fail("server removed SASL during authentication")
			}
		}
		return true, c.finishCapsLocked()
	}
	return true, nil
}

func (c *Client) AdvertisedCapabilities() []string {
	c.capMu.RLock()
	defer c.capMu.RUnlock()
	var names []string
	if c.caps != nil {
		for name := range c.caps.offered {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}
