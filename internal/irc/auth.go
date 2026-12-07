package irc

import (
	"encoding/base64"
	"errors"
	"strings"
)

// AuthError stops reconnect loops on rejected or unavailable authentication.
type AuthError struct{ Reason string }

func (e *AuthError) Error() string { return e.Reason }
func (c *Client) authMessage(m Message) (bool, error) {
	if c.auth == nil || c.auth.done {
		return false, nil
	}
	s := c.auth
	fail := func(reason string) (bool, error) { return true, &AuthError{reason} }
	switch m.Command {
	case "AUTHENTICATE":
		if !s.requested || s.sent || len(m.Params) != 1 || m.Params[0] != "+" {
			return fail("unexpected SASL challenge")
		}
		s.sent = true
		encoded := base64.StdEncoding.EncodeToString([]byte("\x00" + s.user + "\x00" + s.password))
		s.password = ""
		for len(encoded) >= 400 {
			if err := c.write("AUTHENTICATE " + encoded[:400]); err != nil {
				return true, err
			}
			encoded = encoded[400:]
		}
		if encoded == "" {
			encoded = "+"
		}
		return true, c.write("AUTHENTICATE " + encoded)
	case "903":
		if !s.sent {
			return fail("unexpected SASL success before authentication")
		}
		s.done = true
		return true, c.finishCaps()
	case "904", "905", "906", "907", "908":
		return fail("SASL authentication failed; check username and password")
	case "001":
		return fail("server completed registration without required SASL authentication")
	case "421":
		if len(m.Params) > 1 && m.Params[1] == "CAP" {
			return fail("server does not support capability negotiation")
		}
	}
	return false, nil
}

type authState struct {
	user, password                   string
	available, requested, done, sent bool
}

func validateAuth(cfg Config) error {
	if len(cfg.SASLUser) > 1024 || len(cfg.SASLPassword) > 4096 {
		return errors.New("SASL credentials are too long")
	}
	if cfg.SASLUser != "" || cfg.SASLPassword != "" {
		if cfg.SASLUser == "" || cfg.SASLPassword == "" || strings.ContainsRune(cfg.SASLUser, '\x00') || strings.ContainsRune(cfg.SASLPassword, '\x00') {
			return errors.New("SASL username and password are both required and cannot contain NUL")
		}
	}
	return nil
}
