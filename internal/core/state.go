package core

import (
	"fmt"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"sort"
	"strings"
	"time"
)

// Buffer retains bounded plain transcript lines independently of either frontend.
type Buffer struct {
	Entries    []Entry
	ReadAt     time.Time
	Highlights int
	Name       string
	Lines      []string
	// Dropped counts the entries trimmed off the front so far. A frontend that
	// keeps a position as an index into Entries subtracts what changed.
	Dropped int
	Unread  int
	Topic   string
	// Backend-reported unread/mention counts that no loaded entry accounts for
	// (a hotlist can cover lines older than the retained history).
	extraUnread, extraHighlights   int
	remoteUnread, remoteHighlights int
	remoteKnown                    bool
	// The last highlight count the backend reported, and how many of those the
	// reader has already seen. gapEnd is where history resumes after a hole.
	hotHighlights, seenHighlights int
	gapEnd                        time.Time
	owner                         *State
	// ids counts the entries per id so Add can reject a duplicate without
	// scanning; idsN is len(Entries) when it was last in step.
	ids  map[string]int32
	idsN int
}

// DefaultScrollback is how many entries a buffer keeps unless the frontend
// sets State.Scrollback. The terminal client always uses it.
const DefaultScrollback = 1000

// Scrollback limits for a frontend that lets the user choose.
const (
	MinScrollback = 100
	MaxScrollback = 100000
)

// ClampScrollback returns n limited to MinScrollback..MaxScrollback, or
// DefaultScrollback for zero (unset).
func ClampScrollback(n int) int {
	if n == 0 {
		return DefaultScrollback
	}
	return min(max(n, MinScrollback), MaxScrollback)
}

type State struct {
	// Scrollback is the most entries each buffer keeps; zero means
	// DefaultScrollback. Change it with SetScrollback so buffers are trimmed.
	Scrollback     int
	Nick           string
	Roster         *irc.Roster
	Buffers        []*Buffer
	HighlightWords []string
	// OnAlert, when set, is called for each new unread mention or private
	// message as it is added to a buffer.
	OnAlert func(buffer string, e Entry)
	// OnLine, when set, sees every chat line that State.Message files, live or
	// replayed. It feeds the on-disk log.
	OnLine func(buffer, msgID string, at time.Time, author, text string, highlight, action bool)
}

func NewState(nick string) *State {
	s := &State{Nick: nick, Roster: irc.NewRoster()}
	s.Buffer("Server")
	return s
}

// Limit is the most entries a buffer of this state keeps.
func (s *State) Limit() int {
	if s == nil || s.Scrollback <= 0 {
		return DefaultScrollback
	}
	return s.Scrollback
}

// SetScrollback changes the per-buffer limit and trims every buffer that now
// holds more, dropping the oldest entries.
func (s *State) SetScrollback(n int) {
	s.Scrollback = n
	for _, b := range s.Buffers {
		b.trim()
	}
}

func (s *State) Buffer(name string) *Buffer {
	for _, b := range s.Buffers {
		if s.Roster.Same(b.Name, name) {
			return b
		}
	}
	b := &Buffer{Name: name, owner: s}
	s.Buffers = append(s.Buffers, b)
	return b
}

type Entry struct {
	// RelayCursor is a local, in-memory scrollback anchor. It never contains an upstream message ID.
	RelayCursor       uint64 `json:"-"`
	ID, Text          string
	At                time.Time
	Unread, Highlight bool
	Kind              EventKind
	Lock              otr.Lock // the padlock shown beside the nick
	MOTD              bool     // preserve literal row boundaries and whitespace in server banners
	Upstream          bool     // came from the IRC server, so relay guests may read it in a server buffer
	Personal          bool     // a person wrote it, so it goes only to guests who get private chats
	Author            string   // the sender of a received line, empty for our own and where unknown
	// Live marks a line that just arrived (not replayed history). Its server
	// timestamp may trail a read marker set from a skewed clock or a local echo,
	// which must not turn a brand-new message into an already-read one.
	Live          bool
	Playback      bool // Restored history, even when a bouncer marks it unread.
	SuppressAlert bool // replayed or explicitly muted by the relay
}

func (b *Buffer) Append(line string) { b.Add(Entry{Text: line, At: time.Now(), Unread: true}) }
func (b *Buffer) Add(e Entry) bool {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	// A line without an id is never a duplicate, and the others are looked up
	// in an index: scanning a 100,000-line buffer for every received line cost
	// more than the rest of the ingest.
	if e.ID != "" && b.hasID(e.ID) {
		return false
	}
	wanted := e.Unread
	if !e.At.After(b.ReadAt) && !e.Live {
		e.Unread = false
	}
	if DebugOn() {
		Debugf("add %s id=%s at=%s readAt=%s live=%t unread:%t->%t hl=%t kind=%d len=%d", b.Name, e.ID, debugTime(e.At), debugTime(b.ReadAt), e.Live, wanted, e.Unread, e.Highlight, e.Kind, len(e.Text))
	}
	inOrder := len(b.Entries) == 0 || !e.At.Before(b.Entries[len(b.Entries)-1].At)
	b.Entries = append(b.Entries, e)
	if b.idsN == len(b.Entries)-1 && b.ids != nil {
		b.noteID(e.ID, 1)
		b.idsN++
	}
	if !inOrder {
		b.rebuild()
		b.alert(e)
		return true
	}
	b.Lines = append(b.Lines, e.Text)
	if e.Unread {
		b.Unread++
		if e.Highlight {
			b.Highlights++
		}
	}
	b.trim()
	b.alert(e)
	return true
}

// trim drops the oldest entries beyond the state's limit and keeps the unread
// and highlight counts in step. It copies when the buffer shrinks a lot, so
// lowering the limit gives the memory back.
func (b *Buffer) trim() {
	limit := b.owner.Limit()
	drop := len(b.Entries) - limit
	if drop <= 0 {
		return
	}
	b.Dropped += drop
	synced := b.ids != nil && b.idsN == len(b.Entries)
	for _, old := range b.Entries[:drop] {
		if synced {
			b.noteID(old.ID, -1)
		}
		if old.Unread {
			b.Unread--
			if old.Highlight {
				b.Highlights--
			}
		}
	}
	if synced {
		b.idsN -= drop
	}
	if drop > limit {
		b.Entries = append([]Entry(nil), b.Entries[drop:]...)
		b.Lines = append([]string(nil), b.Lines[drop:]...)
		return
	}
	b.Entries = b.Entries[drop:]
	b.Lines = b.Lines[drop:]
}

func (b *Buffer) alert(e Entry) {
	if b.owner != nil && b.owner.OnAlert != nil && !e.SuppressAlert && e.Unread && e.Highlight {
		b.owner.OnAlert(b.Name, e)
	}
}

// Replace swaps a live optimistic entry for its authoritative backend entry.
// It keeps the entry in transcript order and rebuilds unread counters.
func (b *Buffer) Replace(id string, e Entry) bool {
	for i := range b.Entries {
		if b.Entries[i].ID != id {
			continue
		}
		if e.At.IsZero() {
			e.At = time.Now()
		}
		b.Entries[i] = e
		b.rebuild()
		return true
	}
	return false
}
func (b *Buffer) rebuild() {
	sort.SliceStable(b.Entries, func(i, j int) bool { return b.Entries[i].At.Before(b.Entries[j].At) })
	if limit := b.owner.Limit(); len(b.Entries) > limit {
		b.Dropped += len(b.Entries) - limit
		b.Entries = b.Entries[len(b.Entries)-limit:]
	}
	b.Lines = b.Lines[:0]
	for _, e := range b.Entries {
		b.Lines = append(b.Lines, e.Text)
	}
	b.ids = nil // the order or the ids changed; the index is rebuilt on demand
	b.recount()
}

// hasID reports whether an entry with this id is in the buffer. The index is
// built on first use and again whenever the entries were changed behind its
// back (code outside this file clears Entries directly), which shows as a
// different length.
func (b *Buffer) hasID(id string) bool {
	if b.ids == nil || b.idsN != len(b.Entries) {
		b.ids = make(map[string]int32, len(b.Entries))
		for _, e := range b.Entries {
			if e.ID != "" {
				b.ids[e.ID]++
			}
		}
		b.idsN = len(b.Entries)
	}
	return b.ids[id] > 0
}

func (b *Buffer) noteID(id string, delta int32) {
	if id == "" {
		return
	}
	if b.ids[id]+delta <= 0 {
		delete(b.ids, id)
		return
	}
	b.ids[id] += delta
}

func (b *Buffer) recount() {
	b.Unread = 0
	b.Highlights = 0
	for _, e := range b.Entries {
		if e.Unread {
			b.Unread++
			if e.Highlight {
				b.Highlights++
			}
		}
	}
	b.Unread += b.extraUnread
	b.Highlights += b.extraHighlights
}

// SetCounts applies a backend hotlist: the buffer then reports exactly these
// totals, and later lines add to them instead of replacing them.
func (b *Buffer) SetCounts(unread, highlights int) {
	if DebugOn() {
		defer func() {
			Debugf("setCounts %s want=%d/%d by %s now: %s", b.Name, unread, highlights, DebugCaller(2), b.Describe())
		}()
	}
	b.extraUnread, b.extraHighlights = 0, 0
	b.recount()
	// The backend says fewer are unread than we hold: the oldest are read.
	for i := 0; i < len(b.Entries) && b.Unread > unread; i++ {
		if b.Entries[i].Unread {
			b.Entries[i].Unread = false
			b.Unread--
			if b.Entries[i].Highlight {
				b.Highlights--
			}
		}
	}
	b.extraUnread = max(0, unread-b.Unread)
	b.extraHighlights = max(0, highlights-b.Highlights)
	b.Unread += b.extraUnread
	b.Highlights += b.extraHighlights
}

// SetHotlist applies the counts a backend reports, less what was already read
// here. A backend is not always told how far the reader got (WeeChat can only
// clear a whole buffer), so its totals can still include read lines.
func (b *Buffer) SetHotlist(unread, highlights int) {
	b.hotHighlights = highlights
	b.seenHighlights = min(b.seenHighlights, highlights)
	// When the loaded history reaches back to the read position, only the
	// lines after it, and any still marked unread, can be unread.
	if len(b.Entries) > 0 && !b.ReadAt.IsZero() && !b.Entries[0].At.After(b.ReadAt) && !b.gapEnd.After(b.ReadAt) {
		lines, mentions := 0, 0
		for _, e := range b.Entries {
			if e.Kind == EventNone && (e.Unread || e.At.After(b.ReadAt)) {
				lines++
				if e.Highlight {
					mentions++
				}
			}
		}
		unread, highlights = min(unread, lines), min(highlights, mentions)
	} else {
		// Otherwise all that is known is how many mentions were dismissed.
		unread = max(0, unread-b.seenHighlights)
		highlights -= b.seenHighlights
	}
	b.SetCounts(unread, highlights)
}

// Gap records that lines before at may be missing from the loaded history.
func (b *Buffer) Gap(at time.Time) { b.gapEnd = at }

func (b *Buffer) MarkRead(at time.Time) {
	if DebugOn() {
		Debugf("markRead %s at=%s by %s before: %s", b.Name, debugTime(at), DebugCaller(1), b.Describe())
	}
	if at.After(b.ReadAt) {
		b.ReadAt = at
	}
	if len(b.Entries) == 0 || !at.Before(b.Entries[len(b.Entries)-1].At) {
		b.extraUnread, b.extraHighlights = 0, 0
		// The backend starts counting again from zero.
		b.hotHighlights, b.seenHighlights = 0, 0
	}
	for i := range b.Entries {
		if !b.Entries[i].At.After(b.ReadAt) {
			b.Entries[i].Unread = false
		}
	}
	b.recount()
}

// MarkHighlightsRead marks the buffer read up to its newest highlighted line
// and drops any backend-reported highlight count the loaded lines do not
// account for. A frontend that lists every highlight in one place calls it once
// the reader has seen them there. Lines after the newest highlight stay
// unread. It returns the new read position and whether anything changed.
func (b *Buffer) MarkHighlightsRead() (time.Time, bool) {
	if b.Highlights == 0 {
		return b.ReadAt, false
	}
	if DebugOn() {
		Debugf("markHighlightsRead %s by %s before: %s", b.Name, DebugCaller(1), b.Describe())
	}
	last := len(b.Entries) - 1
	for last >= 0 && !b.Entries[last].Highlight {
		last--
	}
	if last >= 0 {
		if at := b.Entries[last].At; at.After(b.ReadAt) {
			b.ReadAt = at
		}
		// Go by position. A line after the mention can carry the
		// same timestamp and still be unseen.
		for i := range b.Entries[:last+1] {
			b.Entries[i].Unread = false
		}
		if last == len(b.Entries)-1 {
			b.extraUnread, b.hotHighlights, b.seenHighlights = 0, 0, 0
		}
	}
	// The reader has seen every highlight, so the unaccounted ones go even when
	// later lines stay unread.
	b.extraHighlights = 0
	b.recount()
	if b.Unread == 0 {
		b.hotHighlights = 0
	}
	b.seenHighlights = b.hotHighlights
	return b.ReadAt, true
}

// ChatLine is how a chat line reads in a buffer: the entry text, the bare body
// and whether it is a /me action.
func ChatLine(nick, message string) (text, body string, action bool) {
	if rest, ok := strings.CutPrefix(message, "\x01ACTION "); ok {
		body = strings.TrimSuffix(rest, "\x01")
		return "* " + nick + " " + body, body, true
	}
	return "<" + nick + "> " + message, message, false
}

// Holds reports whether the buffer has a line with this text at exactly this
// time. Entries are kept in time order, so this is a binary search.
func (b *Buffer) Holds(at time.Time, text string) bool {
	i := sort.Search(len(b.Entries), func(i int) bool { return !b.Entries[i].At.Before(at) })
	for ; i < len(b.Entries) && b.Entries[i].At.Equal(at); i++ {
		if b.Entries[i].Text == text {
			return true
		}
	}
	return false
}

// Adopt gives the server's id and time to a line that was shown locally when
// it was sent, so later copies of it are recognized.
func (b *Buffer) Adopt(i int, id string, at time.Time) {
	e := b.Entries[i]
	e.ID, e.At = id, at
	b.Entries[i] = e
	b.rebuild()
}

func (s *State) Message(m irc.Message, history bool) {
	s.addMessage(m, history, history)
}

// PlaybackMessage keeps unread bouncer playback distinct from live chat.
func (s *State) PlaybackMessage(m irc.Message, unread bool) {
	s.addMessage(m, !unread, true)
}

func (s *State) addMessage(m irc.Message, history, playback bool) {
	if len(m.Params) < 2 {
		return
	}
	target := m.Params[0]
	if s.Roster.Same(target, s.Nick) {
		target = m.Nick()
	}
	// Notices from the server itself (no user@host), such as "*** Looking up your
	// hostname", belong in Server. Without this they open a buffer named "*" or
	// after the server.
	if m.Command == "NOTICE" && !strings.Contains(m.Prefix, "!") {
		target = "Server"
	}
	at := m.Time(time.Now())
	if at.IsZero() {
		at = time.Now()
	}
	id := m.Tags["msgid"]
	if id == "" && m.HasServerTime() {
		id = fmt.Sprintf("%s:%s:%s", at.UTC().Format(time.RFC3339Nano), m.Prefix, strings.Join(m.Params, "|"))
	}
	// Our own lines, echoed back by the server, never carry an author and never
	// go to a server buffer that guests read: services get passwords.
	own := s.Roster.Same(m.Nick(), s.Nick)
	author := m.Nick()
	if own {
		author = ""
	}
	// Server names have a dot, which a nick can't.
	personal := !strings.Contains(m.Nick(), ".") && m.Nick() != "" && !serviceName(m.Nick())
	if strings.HasPrefix(m.Params[1], "\x01") && !strings.HasPrefix(m.Params[1], "\x01ACTION ") {
		kind := "request"
		if m.Command == "NOTICE" {
			kind = "reply"
		}
		s.Buffer("Server").Add(Entry{Text: m.Nick() + " CTCP " + kind + ": " + strings.Trim(m.Params[1], "\x01"), At: at, Author: author, Upstream: !own, Personal: personal})
		return
	}
	text, body, action := ChatLine(m.Nick(), m.Params[1])
	highlight := !own && (s.Roster.Same(target, m.Nick()) || IsHighlight(s.Roster, s.Nick, m.Nick(), m.Params[1], s.HighlightWords))
	if s.OnLine != nil && target != "Server" {
		s.OnLine(target, m.Tags["msgid"], at, m.Nick(), body, highlight, action)
	}
	// A person's message can only reach Server by using that name, so require a
	// sender without a user@host.
	upstream := target == "Server" && !strings.Contains(m.Prefix, "!") && !own
	// A bouncer can replay our own notice, sent under an earlier nick, without a
	// mask. A person's notice has to be addressed to us.
	if personal && !s.Roster.Same(m.Params[0], s.Nick) && m.Params[0] != "*" {
		upstream = false
	}
	s.Buffer(target).Add(Entry{ID: id, Text: text, At: at, Author: author, Upstream: upstream, Personal: upstream && personal, Playback: playback, Unread: !history && !own, Highlight: highlight, Lock: otr.ParseLock(m.Tags[otr.LockTag])})
}
func HighestPrefix(prefix string) string {
	for _, mode := range "~&@%+" {
		if strings.ContainsRune(prefix, mode) {
			return string(mode)
		}
	}
	if prefix != "" {
		return prefix[:1]
	}
	return ""
}
func (s *State) Apply(m irc.Message) {
	if m.Command == "001" && len(m.Params) > 0 {
		s.Nick = m.Params[0]
	}
	// A QUIT removes the user from the roster, so note where they were first.
	var quitIn []string
	if m.Command == "QUIT" {
		for _, b := range s.Buffers {
			for _, mem := range s.Roster.Members(b.Name) {
				if s.Roster.Same(mem.Nick, m.Nick()) {
					quitIn = append(quitIn, b.Name)
					break
				}
			}
		}
	}
	s.Roster.Apply(m, s.Nick)
	if m.Command == "QUIT" {
		for _, name := range quitIn {
			s.Buffer(name).Add(Entry{Text: "* " + m.Nick() + " quit", At: time.Now(), Unread: true, Kind: EventQuit})
		}
		return
	}
	if target, topic, ok := TopicChange(m); ok {
		s.Buffer(target).Topic = topic
	}
	if m.Command == "730" || m.Command == "731" {
		if len(m.Params) > 1 {
			for _, mask := range strings.Split(m.Params[1], ",") {
				nick, _, _ := strings.Cut(mask, "!")
				for _, b := range s.Buffers {
					if s.Roster.Same(b.Name, nick) {
						state := "offline"
						if m.Command == "730" {
							state = "online"
						}
						b.Add(Entry{Text: nick + " is " + state})
					}
				}
			}
		}
		return
	}
	if m.Command == "NICK" && s.Roster.Same(m.Nick(), s.Nick) && len(m.Params) > 0 {
		s.Nick = m.Params[0]
	}
	if m.Command == "JOIN" && s.Roster.Same(m.Nick(), s.Nick) && len(m.Params) > 0 {
		s.Buffer(m.Params[0])
	}
	if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(m.Params) > 1 {
		s.Message(m, false)
		return
	}
	if target, text, ok := StandardReply(m); ok {
		// A failure in a channel is worth seeing there. A note can wait.
		s.Buffer(target).Add(Entry{Text: text, At: time.Now(), Unread: target != "Server" && m.Command != "NOTE", Upstream: target == "Server"})
		return
	}
	if m.Command == "PING" || m.Command == "PONG" || m.Command == "CAP" || m.Command == "AUTHENTICATE" {
		return
	}
	if m.Command == "JOIN" || m.Command == "PART" || m.Command == "MODE" || m.Command == "TOPIC" {
		if m.Command == "MODE" {
			if target, text, ok := ModeText(m); ok {
				s.Buffer(target).Add(Entry{Text: "* " + text, At: time.Now(), Unread: true, Kind: EventMode})
				return
			}
		}
		if (m.Command == "JOIN" || m.Command == "PART") && len(m.Params) > 0 {
			kind, verb := EventJoin, "joined"
			if m.Command == "PART" {
				kind, verb = EventPart, "left"
			}
			for _, ch := range strings.Split(m.Params[0], ",") {
				s.Buffer(ch).Add(Entry{Text: "* " + m.Nick() + " " + verb + " " + ch, At: time.Now(), Unread: true, Kind: kind})
			}
			return
		}
		if len(m.Params) > 0 {
			s.Buffer(m.Params[0]).Append("* " + m.Nick() + " " + m.Command + " " + strings.Join(m.Params, " "))
		}
		return
	}
	if m.Command == "372" && len(m.Params) >= 2 {
		s.Buffer("Server").Add(Entry{Text: strings.TrimPrefix(m.Params[len(m.Params)-1], "- "), MOTD: true, Unread: true, Upstream: true})
		return
	}
	s.Buffer("Server").Add(Entry{Text: m.Command + " " + strings.Join(m.Params, " "), At: time.Now(), Unread: true, Upstream: upstreamReply(m)})
}

// ReplaceRemoteWindow installs an authoritative window without replaying
// alert callbacks or adding duplicate entries on reconnect.
func (b *Buffer) ReplaceRemoteWindow(entries []Entry) {
	b.Entries = entries
	b.rebuild()
}
