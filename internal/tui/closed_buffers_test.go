package tui

import (
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"testing"
)

func TestClosedSojuBufferSettingsPersistPerNetwork(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, n := workflowFixture(t)
	parent := &network{profile: core.Profile{ID: "soju", Bouncer: "soju"}, state: core.NewState("me")}
	n.profile.ParentID, n.profile.NetworkID = "soju", "1"
	a.networks = []*network{parent, n}
	a.profiles = []core.Profile{parent.profile}
	n.state.Buffer("#closed")
	a.selected = selection{n, "#closed"}
	a.persist = true
	defer func() {
		if a.saveTimer != nil {
			a.saveTimer.Stop()
		}
		a.persist = false
	}()
	a.closeBuffer()
	a.saveSettingsNow()
	profiles, err := core.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || !profiles[0].NetworkSettings["1"].Closed["#closed"] || profiles[0].NetworkSettings["2"].Closed["#closed"] {
		t.Fatal("closed buffer not saved per network", profiles)
	}
	// A replayed JOIN, message, or read marker must not create the closed tab.
	for _, raw := range []string{":me JOIN #closed", ":alice PRIVMSG #closed :replay", ":s MARKREAD #closed timestamp=2026-11-10T10:00:00Z"} {
		m, _ := irc.Parse(raw)
		a.ircMessage(n, m)
	}
	for _, b := range n.state.Buffers {
		if b.Name == "#closed" {
			t.Fatal("replay recreated closed buffer")
		}
	}
	a.reopenClosedBuffer(n, "#CLOSED")
	a.saveSettingsNow()
	profiles, err = core.LoadProfiles()
	if err != nil || profiles[0].NetworkSettings["1"].Closed["#closed"] {
		t.Fatal("explicit reopen was not saved", err)
	}
}

func TestMixedPlaybackDoesNotReopenClosedConversations(t *testing.T) {
	a, n := workflowFixture(t)
	n.closed["#closed"] = true
	n.closed["alice"] = true
	batch := &irc.HistoryBatch{Kind: "znc.in/playback"}
	for _, raw := range []string{
		"@time=2026-11-10T10:00:00Z;msgid=1 :bob PRIVMSG #closed :closed channel",
		"@time=2026-11-10T10:00:01Z;msgid=2 :bob PRIVMSG #open :open channel",
		"@time=2026-11-10T10:00:02Z;msgid=3 :alice PRIVMSG me :closed private chat",
	} {
		m, _ := irc.Parse(raw)
		batch.Messages = append(batch.Messages, m)
	}
	a.historyBatch(n, batch)
	for _, b := range n.state.Buffers {
		if b.Name == "#closed" || b.Name == "alice" {
			t.Fatal("mixed playback restored closed buffer", b.Name)
		}
	}
	if len(n.state.Buffer("#open").Entries) != 1 {
		t.Fatal("closed target suppressed unrelated history")
	}
}
