package irc

import (
	"errors"
	"strings"
)

// Typing states of the IRCv3 +typing client tag.
const (
	TypingActive = "active"
	TypingPaused = "paused"
	TypingDone   = "done"
)

// TypingOf reads a typing notification from a TAGMSG. target is where it was
// addressed (a channel, or our own nick for a private conversation) and nick is
// who is typing. The older +draft/typing tag is accepted too.
func TypingOf(m Message) (target, nick, state string, ok bool) {
	if m.Command != "TAGMSG" || len(m.Params) == 0 {
		return
	}
	state = m.Tags["+typing"]
	if state == "" {
		state = m.Tags["+draft/typing"]
	}
	switch state {
	case TypingActive, TypingPaused, TypingDone:
		return m.Params[0], m.Nick(), state, true
	}
	return "", "", "", false
}

// TypingSupported reports whether the server will carry client-only tags.
func (c *Client) TypingSupported() bool { return c.HasCapability("message-tags") }

// Typing tells target's members that we are (or are no longer) typing. It does
// nothing and returns nil when the server hasn't agreed to message-tags.
func (c *Client) Typing(target, state string) error {
	if !token(target) {
		return errors.New("invalid target")
	}
	switch state {
	case TypingActive, TypingPaused, TypingDone:
	default:
		return errors.New("invalid typing state")
	}
	if strings.EqualFold(target, "Server") || !c.TypingSupported() {
		return nil
	}
	if c.otr != nil {
		required, err := c.otr.Required(target)
		if err != nil {
			return err
		}
		if required {
			return nil
		}
	}
	return c.write("@+typing=" + state + " TAGMSG " + target)
}
