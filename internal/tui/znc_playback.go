package tui

import (
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// playbackKey is where a network's playback mark is kept: the same place the
// desktop client uses.
func playbackKey(p core.Profile) (profileID, networkID string) {
	if p.ParentID != "" {
		return p.ParentID, p.NetworkID
	}
	return p.ID, ""
}

func (a *app) loadPlayback(n *network, p core.Profile) {
	source := core.PlaybackSource(p)
	var saved time.Time
	if a.persist {
		if repo, err := core.DefaultRepository(); err == nil {
			id, network := playbackKey(p)
			saved = repo.LoadPlaybackMark(id, network, source)
		}
	}
	n.play.Start(source, saved)
}

// requestPlayback asks ZNC for what was said since the mark. Without it ZNC
// sends nothing to a client that negotiated znc.in/playback.
func (a *app) requestPlayback(n *network) {
	client := n.irc
	if client == nil || zncControl(n) || client.HasHistory() || !client.HasCapability("znc.in/playback") {
		return
	}
	since, token := n.play.Request()
	generation := n.generation
	go func() {
		if err := client.Playback(since, token); err != nil {
			a.post(func() {
				if generation == n.generation {
					n.state.Buffer("Server").Append("History: " + err.Error())
					a.render()
				}
			})
		}
	}()
}

func (a *app) playbackMoved(n *network) {
	n.playDirty = true
	a.saveSettings()
}

// playbackMessage follows the replay through one line. It reports true when the
// line is already on screen or only ends the replay.
func (a *app) playbackMessage(n *network, m irc.Message) bool {
	if done, moved := n.play.Done(m); done {
		// A conversation that got nothing back missed nothing.
		for _, t := range n.recovery.Targets {
			t.Waiting = false
		}
		if moved {
			a.playbackMoved(n)
		}
		return true
	}
	if m.Command != "PRIVMSG" && m.Command != "NOTICE" || len(m.Params) < 2 || n.irc == nil || !n.irc.HasCapability("znc.in/playback") {
		return false
	}
	if n.play.Saw(m) {
		a.playbackMoved(n)
	}
	// Without the batch capability a replay arrives as ordinary lines.
	target := m.Params[0]
	if n.state.Roster.Same(target, n.state.Nick) {
		target = m.Nick()
	}
	return n.play.Pending() && m.HasServerTime() && !n.closed.Has(n.state.Roster, target) && n.play.Duplicate(n.state, target, m)
}

func (a *app) savePlaybackMarks(repo core.Repository) {
	for _, n := range a.networks {
		if !n.playDirty {
			continue
		}
		n.playDirty = false
		id, network := playbackKey(n.profile)
		if err := repo.SavePlaybackMark(id, network, n.play.Mark()); err != nil {
			a.message(err.Error())
		}
	}
}
