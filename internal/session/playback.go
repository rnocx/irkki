package session

import (
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// playbackState is the ZNC playback of one network and the saving of its mark.
type playbackState struct {
	core.Replay
	armed, dirty bool
}

// loadPlayback prepares the mark for the server and login in p.
func (n *Network) loadPlayback(p core.Profile) {
	source := core.PlaybackSource(p)
	var saved time.Time
	if n.m.Persist {
		if repo, err := core.DefaultRepository(); err == nil {
			id, network := n.saveKey()
			saved = repo.LoadPlaybackMark(id, network, source)
		}
	}
	n.play.Start(source, saved)
}

// requestPlayback asks ZNC for what was said since the mark.
func (n *Network) requestPlayback(c *irc.Client) {
	since, token := n.play.Request()
	gen := n.Gen
	go func() {
		if err := c.Playback(since, token); err != nil {
			n.m.Update(func() {
				if n.Gen == gen {
					n.Notice("Server", "History: "+err.Error())
				}
			})
		}
	}()
}

// sawServerTime notes the time of a chat line, live or replayed.
func (n *Network) sawServerTime(m irc.Message) {
	if n.IRC != nil && n.IRC.HasCapability("znc.in/playback") && n.play.Saw(m) {
		n.savePlaybackLater()
	}
}

// playbackDone handles the PONG that ends a replay. It reports whether the
// line was that PONG.
func (n *Network) playbackDone(m irc.Message) bool {
	done, moved := n.play.Done(m)
	if !done {
		return false
	}
	// A conversation that got nothing back missed nothing.
	for _, t := range n.Recovery.Targets {
		t.Waiting = false
	}
	if moved {
		n.savePlaybackLater()
	}
	return true
}

func (n *Network) savePlaybackLater() {
	s := &n.play
	s.dirty = true
	if !n.m.Persist || s.armed {
		return
	}
	s.armed = true
	n.m.After(time.Second, func() {
		n.play.armed = false
		n.savePlayback()
	})
}

// savePlayback writes the mark now. Caller holds the lock.
func (n *Network) savePlayback() {
	s := &n.play
	if !n.m.Persist || !s.dirty {
		return
	}
	s.dirty = false
	repo, err := core.DefaultRepository()
	if err != nil {
		return
	}
	id, network := n.saveKey()
	if err := repo.SavePlaybackMark(id, network, s.Mark()); err != nil {
		n.Notice("Server", "The playback position was not saved: "+err.Error())
	}
}
