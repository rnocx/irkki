package otr

import "strings"

// Lock is what a frontend shows next to a nickname: whether that message
// travelled encrypted. The transports attach it to the line as data, so no
// label has to be glued onto the text.
type Lock string

const (
	LockNone       Lock = ""           // nothing to show: an ordinary conversation
	LockVerified   Lock = "verified"   // encrypted, and the peer's fingerprint is verified
	LockUnverified Lock = "unverified" // encrypted, but the fingerprint hasn't been compared yet
	LockPlain      Lock = "plain"      // arrived unencrypted in a conversation that requires encryption
)

// LockTag is the IRC message tag direct connections carry it in. Relay lines
// carry it as the tag LockLineTag(l).
const LockTag = "irkki/otr"

// ParseLock reads a tag value, ignoring anything it doesn't know.
func ParseLock(s string) Lock {
	switch l := Lock(s); l {
	case LockVerified, LockUnverified, LockPlain:
		return l
	}
	return LockNone
}

// LockLineTag is how a relay line records its lock.
func LockLineTag(l Lock) string { return "irkki_otr_" + string(l) }

// LockFromLineTags finds the lock among a relay line's tags.
func LockFromLineTags(tags []string) Lock {
	for _, t := range tags {
		if s, ok := strings.CutPrefix(t, "irkki_otr_"); ok {
			if l := ParseLock(s); l != LockNone {
				return l
			}
		}
	}
	return LockNone
}

// Trust reports whether the session with peer is encrypted and verified. It
// asks the engine rather than remembering, so it can't go stale.
func (a *Account) Trust(peer string) Lock {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.driverFor(peer) == nil {
		return LockNone
	}
	_, notices, err := a.dispatch("status", peer, "", 80, func(string, string) error { return nil })
	if err != nil {
		return LockNone
	}
	for _, n := range notices {
		if l := lockIn(n); l != LockNone {
			return l
		}
	}
	return LockNone
}

// lockIn reads the session state out of an engine's status notice.
func lockIn(notice string) Lock {
	switch {
	case strings.Contains(notice, "UNVERIFIED"):
		return LockUnverified
	case strings.Contains(notice, ": verified;"):
		return LockVerified
	}
	return LockNone
}
