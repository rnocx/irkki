package core

import (
	"fmt"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

// echoSkew is how far apart our clock and the server's may put a line we sent.
const echoSkew = time.Minute

// Replay tracks ZNC playback for one network, for both frontends: from when to
// ask, whether the replay that was asked for has all arrived, and which of its
// lines are already on screen. It survives reconnects.
type Replay struct {
	source string
	// mark is the newest server time known to have nothing missing before it.
	// newest also covers lines seen while a replay is still arriving.
	mark, newest time.Time
	// token names the PING that follows the request; empty once answered.
	token  string
	synced bool
	seq    int
	// rest is what is left of a long line we sent, by the id of the local copy
	// its first part was matched with.
	rest map[string]string
	// matched holds the replayed lines that were folded into a local copy:
	// their text is not in the buffer on its own if the line was split.
	matched map[string]bool
}

// PlaybackSource names the server and login a mark belongs to.
func PlaybackSource(p Profile) string {
	return strings.Join([]string{p.Address, p.SASLUser, p.NetworkID}, " ")
}

// Start prepares for a new session with the server and login named by source.
// saved is the mark kept on disk for it, or zero.
func (r *Replay) Start(source string, saved time.Time) {
	r.token, r.synced = "", false
	if r.source != source {
		*r = Replay{source: source, seq: r.seq}
	}
	if saved.After(r.mark) {
		r.mark, r.newest = saved, saved
	}
}

// Request returns the time to ask the replay from, zero for everything, and
// the token of the PING to send after the request.
func (r *Replay) Request() (since time.Time, token string) {
	r.seq++
	r.token, r.synced = fmt.Sprintf("irkki-playback-%d", r.seq), false
	return r.mark, r.token
}

// Pending reports whether a replay was asked for and has not all arrived.
func (r *Replay) Pending() bool { return r.token != "" }

// Mark is what to save for the next run.
func (r *Replay) Mark() PlaybackMark { return PlaybackMark{Source: r.source, Since: r.mark} }

// Saw notes the time of a chat line, live or replayed. It reports whether the
// mark moved.
func (r *Replay) Saw(m irc.Message) bool {
	if !m.HasServerTime() {
		return false
	}
	if at := m.Time(time.Time{}); at.After(r.newest) {
		r.newest = at
	}
	return r.advance()
}

// Done handles the PONG that ends a replay. done reports whether the line was
// that PONG, moved whether the mark moved.
func (r *Replay) Done(m irc.Message) (done, moved bool) {
	if m.Command != "PONG" || r.token == "" || len(m.Params) == 0 || m.Params[len(m.Params)-1] != r.token {
		return false, false
	}
	r.token, r.synced = "", true
	return true, r.advance()
}

// advance moves the mark up once the replay is complete. Before that, a newer
// line must not hide older ones still on their way.
func (r *Replay) advance() bool {
	if !r.synced || !r.newest.After(r.mark) {
		return false
	}
	r.mark = r.newest
	return true
}

// Duplicate reports whether a replayed chat line is already in the buffer, so
// it must not be filed again. Lines with a msgid already held are refused by
// the buffer itself; this covers lines without one, and our own lines that
// were shown when they were sent because the server does not echo them. Such a
// local copy has no id until it is matched here.
func (r *Replay) Duplicate(s *State, target string, m irc.Message) bool {
	if len(m.Params) < 2 || !m.HasServerTime() {
		return false
	}
	b := s.Buffer(target)
	at := m.Time(time.Time{})
	text, body, action := ChatLine(m.Nick(), m.Params[1])
	if m.Tags["msgid"] == "" && b.Holds(at, text) {
		return true
	}
	if !s.Roster.Same(m.Nick(), s.Nick) {
		return false
	}
	seen := s.Roster.Fold(target) + " " + at.UTC().Format(time.RFC3339Nano) + " " + text
	if r.matched[seen] {
		return true
	}
	id := m.Tags["msgid"]
	if id == "" {
		id = "local:" + at.UTC().Format(time.RFC3339Nano) + ":" + text
	}
	head := "<" + s.Nick + "> "
	if action {
		head = "* " + s.Nick + " "
	}
	// The closest line without an id that reads the same, sent about then.
	best, gap, tail := -1, echoSkew+1, ""
	for i := len(b.Entries) - 1; i >= 0; i-- {
		e := b.Entries[i]
		d := e.At.Sub(at).Abs()
		// "pending:" marks a line the terminal client is showing for us.
		if e.ID != "" && !strings.HasPrefix(e.ID, "pending:") {
			// A later part of a long line already matched.
			if left, ok := r.rest[e.ID]; ok && d <= echoSkew && strings.HasPrefix(left, body) {
				if left = left[len(body):]; left == "" {
					delete(r.rest, e.ID)
				} else {
					r.rest[e.ID] = left
				}
				r.remember(seen)
				return true
			}
			continue
		}
		if d >= gap {
			continue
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
		if r.rest == nil {
			r.rest = map[string]string{}
		}
		r.rest[id] = tail
	}
	r.remember(seen)
	highlight := b.Entries[best].Highlight
	b.Adopt(best, id, at)
	if s.OnLine != nil {
		s.OnLine(target, m.Tags["msgid"], at, m.Nick(), body, highlight, action)
	}
	return true
}

func (r *Replay) remember(line string) {
	if r.matched == nil {
		r.matched = map[string]bool{}
	}
	r.matched[line] = true
}
