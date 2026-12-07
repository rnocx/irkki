package ui

import (
	"testing"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func hasBuffer(v *view, target string) bool {
	for _, ch := range v.visibleBuffers() {
		if ch == target {
			return true
		}
	}
	return false
}
func TestCloseRemovesOfflineBufferWithoutChangingAnotherNetwork(t *testing.T) {
	s, one, two := unifiedFixture(t)
	one.disconnect()
	active := s.active
	one.closeBuffer("#same")
	if hasBuffer(one, "#same") || !hasBuffer(two, "#same") || s.active != active {
		t.Fatal("close removed wrong network buffer or stole focus")
	}
	one.receiveHistory(&irc.HistoryBatch{Target: "#same", Kind: "chathistory", Messages: []irc.Message{historyMessage(t, "@time=2026-11-09T10:00:00Z :mira PRIVMSG #same :late history")}})
	if hasBuffer(one, "#same") {
		t.Fatal("late history reopened closed buffer")
	}
	one.ensureBuffer("#same", true)
	if !hasBuffer(one, "#same") {
		t.Fatal("explicit reopen blocked")
	}
}
func TestClosingOfflineNetworksKeepsApplicationAndSavedProfile(t *testing.T) {
	s, one, two := unifiedFixture(t)
	one.storeProfile(one.profile)
	one.disconnect()
	s.closeNetwork(one)
	if len(s.networks) != 1 || s.active.view != two {
		t.Fatal("wrong network closed")
	}
	if s.app.Preferences().String("connections") == "" {
		t.Fatal("closing deleted saved profile")
	}
	two.disconnect()
	s.closeNetwork(two)
	if len(s.networks) != 1 || s.active.view.profile.ID != "" || s.w.Content() == nil {
		t.Fatal("last close left a broken window")
	}
	s.setUnified(false)
	s.setUnified(true)
	s.w.Canvas().Capture()
}
func TestClosingDisconnectedRelayGroupDoesNotStopParentReconnect(t *testing.T) {
	s, parent, child := unifiedFixture(t)
	parent.ready = false
	child.ready = false
	child.relayOwner = parent
	child.bouncerParent = parent
	parent.relayState = &relayState{groups: map[string]*view{"irc:oftc": child}, bindings: map[relay.ID]relayBinding{10: {view: child, target: "#same"}}}
	gen := parent.generation
	s.closeNetwork(child)
	if parent.generation != gen || len(s.networks) != 1 || len(parent.relayState.bindings) != 0 || !s.dismissed[child.profile.ID] {
		t.Fatal("closing offline relay group changed its parent or kept stale bindings")
	}
}

func TestClosedSojuBuffersSurviveRestartAndReplay(t *testing.T) {
	v := featureView(t)
	v.profile = connectionProfile{ID: "soju/soju/1", Bouncer: "soju", NetworkID: "1", Nick: "alex"}
	v.closeLocalBuffer("#go")
	restored := newView(v.app)
	t.Cleanup(restored.w.Close)
	restored.profile, restored.nick = v.profile, "alex"
	restored.loadBufferState()
	serverLine(t, restored, ":alex!me@host JOIN #GO")
	serverLine(t, restored, ":s CHATHISTORY TARGETS #go timestamp=2026-11-10T10:00:00Z")
	restored.receiveHistory(&irc.HistoryBatch{Target: "#go", Kind: "chathistory", Messages: []irc.Message{historyMessage(t, "@time=2026-11-10T10:00:00Z :mira PRIVMSG #go :old")}})
	serverLine(t, restored, ":mira!u@host PRIVMSG #go :restored channel traffic")
	if hasBuffer(restored, "#go") || hasBuffer(restored, "#GO") || !restored.closedBuffers[restored.roster.Fold("#go")] {
		t.Fatal("soju replay reopened saved closed channel", restored.channels)
	}
	// Reopening is explicit, and is itself persisted.
	restored.ensureBuffer("#go", false)
	again := newView(v.app)
	t.Cleanup(again.w.Close)
	again.profile = v.profile
	again.loadBufferState()
	if !hasBuffer(again, "#go") || again.closedBuffers[again.roster.Fold("#go")] {
		t.Fatal("explicit reopen was not saved")
	}
	other := newView(v.app)
	t.Cleanup(other.w.Close)
	other.profile = connectionProfile{ID: "soju/soju/2", Bouncer: "soju", NetworkID: "2"}
	other.nick = "alex"
	other.loadBufferState()
	serverLine(t, other, ":alex!me@host JOIN #go")
	if !hasBuffer(other, "#go") {
		t.Fatal("close leaked across soju networks")
	}
}
