package session

import (
	"fmt"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// echoSkew is how far apart our clock and the server's may put a line we sent.
const echoSkew = time.Minute

// playbackState tracks ZNC playback for one network: from when to ask, and
// whether the replay that was asked for has all arrived. It survives
// reconnects.
type playbackState struct {
	source string
	// mark is the newest server time known to have nothing missing before it.
	// newest also covers lines seen while a replay is still arriving.
	mark, newest time.Time
	// token names the PING that follows the request; empty once answered.
	token  string
	synced bool
	seq    int
	armed  bool
	dirty  bool
	// rest is what is left of a long line we sent, by the id of the local copy
	// its first part was matched with.
	rest map[string]string
	// matched holds the replayed lines that were folded into a local copy:
	// their text is not in the buffer on its own if the line was split.
	matched map[string]bool
}

// loadPlayback prepares the mark for the server and login in p.
func (n *Network) loadPlayback(p core.Profile) {
	source := strings.Join([]string{p.Address, p.SASLUser, p.NetworkID}, " ")
	s := &n.play
	s.token, s.synced = "", false
	if s.source != source {
		*s = playbackState{source: source, seq: s.seq}
	}
	if !n.m.Persist {
		return
	}
	if repo, err := core.DefaultRepository(); err == nil {
		id, network := n.saveKey()
		if at := repo.LoadPlaybackMark(id, network, source); at.After(s.mark) {
			s.mark, s.newest = at, at
		}
	}
}

// requestPlayback asks ZNC for what was said since the mark.
func (n *Network) requestPlayback(c *irc.Client) {
	s := &n.play
	s.seq++
	s.token, s.synced = fmt.Sprintf("irkki-playback-%d", s.seq), false
	since, token, gen := s.mark, s.token, n.Gen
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
	if n.IRC == nil || !n.IRC.HasCapability("znc.in/playback") || !m.HasServerTime() {
		return
	}
	s := &n.play
	if at := m.Time(time.Time{}); at.After(s.newest) {
		s.newest = at
	}
	n.advancePlayback()
}

// playbackDone handles the PONG that ends a replay. It reports whether the
// line was that PONG.
func (n *Network) playbackDone(m irc.Message) bool {
	s := &n.play
	if m.Command != "PONG" || s.token == "" || len(m.Params) == 0 || m.Params[len(m.Params)-1] != s.token {
		return false
	}
	s.token, s.synced = "", true
	// A conversation that got nothing back missed nothing.
	for _, t := range n.Recovery.Targets {
		t.Waiting = false
	}
	n.advancePlayback()
	return true
}

// advancePlayback moves the mark up once the replay is complete. Before that,
// a newer line must not hide older ones still on their way.
func (n *Network) advancePlayback() {
	s := &n.play
	if !s.synced || !s.newest.After(s.mark) {
		return
	}
	s.mark, s.dirty = s.newest, true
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
	if err := repo.SavePlaybackMark(id, network, core.PlaybackMark{Source: s.source, Since: s.mark}); err != nil {
		n.Notice("Server", "The playback position was not saved: "+err.Error())
	}
}

// replayed reports whether a replayed chat line is already in the buffer, so
// it must not be filed again. Lines with a msgid already held are refused by
// the buffer itself; this covers lines without one, and our own lines that
// were shown when they were sent because the server does not echo them.
func (n *Network) replayed(target string, m irc.Message) bool {
	if !m.HasServerTime() {
		return false
	}
	b := n.State.Buffer(target)
	at := m.Time(time.Time{})
	text, body, action := core.ChatLine(m.Nick(), m.Params[1])
	if m.Tags["msgid"] == "" && b.Holds(at, text) {
		return true
	}
	if !n.State.Roster.Same(m.Nick(), n.State.Nick) {
		return false
	}
	seen := n.Fold(target) + " " + at.UTC().Format(time.RFC3339Nano) + " " + text
	if n.play.matched[seen] {
		return true
	}
	id := m.Tags["msgid"]
	if id == "" {
		id = "local:" + at.UTC().Format(time.RFC3339Nano) + ":" + text
	}
	// The closest line without an id that reads the same, sent about then.
	best, gap, tail := -1, echoSkew+1, ""
	for i := len(b.Entries) - 1; i >= 0; i-- {
		e := b.Entries[i]
		d := e.At.Sub(at).Abs()
		if e.ID != "" {
			// A later part of a long line already matched.
			if left, ok := n.play.rest[e.ID]; ok && d <= echoSkew && strings.HasPrefix(left, body) {
				if left = left[len(body):]; left == "" {
					delete(n.play.rest, e.ID)
				} else {
					n.play.rest[e.ID] = left
				}
				n.matched(seen)
				return true
			}
			continue
		}
		if d >= gap {
			continue
		}
		head := "<" + n.State.Nick + "> "
		if action {
			head = "* " + n.State.Nick + " "
		}
		mine, ok := strings.CutPrefix(e.Text, head)
		// The server gets a long line in parts, or cuts it.
		if ok && irc.EchoMatches(mine, body) {
			best, gap, tail = i, d, ""
			if len(body) >= 200 && strings.HasPrefix(mine, body) {
				tail = mine[len(body):]
			}
		}
	}
	if best < 0 {
		return false
	}
	if tail != "" {
		if n.play.rest == nil {
			n.play.rest = map[string]string{}
		}
		n.play.rest[id] = tail
	}
	n.matched(seen)
	highlight := b.Entries[best].Highlight
	b.Adopt(best, id, at)
	if n.State.OnLine != nil {
		n.State.OnLine(target, m.Tags["msgid"], at, m.Nick(), body, highlight, action)
	}
	return true
}

func (n *Network) matched(line string) {
	if n.play.matched == nil {
		n.play.matched = map[string]bool{}
	}
	n.play.matched[line] = true
}
