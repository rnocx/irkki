package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

func TestLockShowsBesideTheNick(t *testing.T) {
	a, _ := workflowFixture(t)
	a.persist = false
	for lock, glyph := range map[otr.Lock]string{otr.LockVerified: "⚿", otr.LockUnverified: "⚿?", otr.LockPlain: "!"} {
		for _, color := range []bool{false, true} {
			a.visual.ColorChat = color
			got := a.chatTextLocked("<alex> hi", lock)
			if !strings.Contains(got, glyph) || !strings.Contains(got, "hi") {
				t.Errorf("%s (color %t): %q", lock, color, got)
			}
		}
	}
	a.visual.ColorChat = false
	if got := a.chatTextLocked("<alex> hi", otr.LockNone); got != a.chatText("<alex> hi") || strings.Contains(got, "⚿") {
		t.Fatalf("an ordinary line changed: %q", got)
	}
}

func TestOnlyInjectedLinesShowALockInTheTerminal(t *testing.T) {
	line := relay.Line{Tags: []string{otr.LockLineTag(otr.LockVerified)}}
	n := &network{}
	if got := relayLock(n, line); got != otr.LockNone {
		t.Fatalf("a non-Injected line showed %q", got)
	}
	n.profile.Backend = "injected-api"
	if got := relayLock(n, line); got != otr.LockVerified {
		t.Fatalf("an Injected line showed %q", got)
	}
}
