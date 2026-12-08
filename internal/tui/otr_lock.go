package tui

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/appearance"
)

// lockGlyph is the mark shown beside a nick whose message was, or wasn't,
// encrypted, with a trailing space. Each state differs in shape as well as
// colour: a key, a key with a question mark, a bang.
func (a *app) lockGlyph(lock otr.Lock) string {
	var glyph string
	var slot int
	switch lock {
	case otr.LockVerified:
		glyph, slot = "\u26bf", 2
	case otr.LockUnverified:
		glyph, slot = "\u26bf?", 3
	case otr.LockPlain:
		glyph, slot = "!", 1
	default:
		return ""
	}
	return "[" + tc(appearance.Readable(a.palette.ANSI[slot], a.palette)).String() + "::BUILDSR]" + glyph + "[-:-:BUILDSR] "
}

// relayLock reads the padlock off a relay line. Only Injected sends it: its
// client decrypts, so it knows. A WeeChat line can't claim one.
func relayLock(n *network, line relay.Line) otr.Lock {
	if !core.IsInjectedBackend(n.profile.Backend) {
		return otr.LockNone
	}
	return otr.LockFromLineTags(line.Tags)
}

// outgoingLock is the lock for a line we're about to send. Only direct
// connections know it up front; Injected lines get theirs with the echo.
func outgoingLock(client any, target string) otr.Lock {
	if c, ok := client.(interface{ OTRLock(string) otr.Lock }); ok && target != "" && !strings.ContainsAny(target[:1], "#&!+") {
		return c.OTRLock(target)
	}
	return otr.LockNone
}
