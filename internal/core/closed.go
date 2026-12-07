package core

import "github.com/rnocx/irkki/internal/irc"

// ClosedBuffers is the set of conversations the user closed locally, keyed by
// the server's case-mapped name so "#Go" and "#go" are one entry. It persists
// as Profile.ClosedBuffers in both frontends.
type ClosedBuffers map[string]bool

func (c ClosedBuffers) Has(r *irc.Roster, name string) bool { return c[r.Fold(name)] }

// Close marks name closed and returns the set (allocating it if nil).
func (c ClosedBuffers) Close(r *irc.Roster, name string) ClosedBuffers {
	if c == nil {
		c = ClosedBuffers{}
	}
	c[r.Fold(name)] = true
	return c
}

// Reopen forgets that name was closed and reports whether it had been.
func (c ClosedBuffers) Reopen(r *irc.Roster, name string) bool {
	key := r.Fold(name)
	was := c[key]
	delete(c, key)
	return was
}

// Swallows reports whether a server message belongs to a conversation the user
// closed, so it must not reopen or fill that buffer. Only messages addressed to
// a conversation can be swallowed. A numeric reply (the MOTD, the welcome) or a
// message sent to our own nick has our nick, or "*" before registration, as its
// first parameter. That is never a buffer, even if one by that name was closed
// by mistake, and treating it as one hides every server line.
func (c ClosedBuffers) Swallows(r *irc.Roster, ownNick string, m irc.Message) bool {
	if len(m.Params) == 0 || isNumeric(m.Command) {
		return false
	}
	target := m.Params[0]
	if target == "*" || r.Same(target, ownNick) {
		return false
	}
	return c.Has(r, target)
}

func isNumeric(command string) bool {
	if len(command) != 3 {
		return false
	}
	for _, r := range command {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
