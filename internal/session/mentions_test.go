package session

import (
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

// markerRelay is a backend with a read position, as Injected is.
type markerRelay struct {
	stubRelay
	mu sync.Mutex
	at []time.Time
}

func (s *markerRelay) ReadAt(_ relay.ID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.at = append(s.at, at)
	return nil
}

func relayLine(id int, minute int, text string, tags ...string) relay.Line {
	at := time.Date(2024, 5, 1, 10, minute, 0, 0, time.UTC)
	return relay.Line{ID: relay.ID(id), Date: at.Format(time.RFC3339), Prefix: "bob", Message: text,
		Displayed: true, Tags: append([]string{"irc_privmsg", "nick_bob"}, tags...)}
}

func mentionChannel(n *Network, lastRead int, lines ...relay.Line) *core.Buffer {
	local := map[string]string{"plugin": "irc", "server": "libera", "nick": "me", "channel": "#go", "type": "channel"}
	n.relayBuffer(relay.Buffer{ID: 2, Name: "irc.libera.#go", Local: local, LastRead: relay.ID(lastRead), Lines: lines}, false)
	return n.m.Network("r1/relay/irc:libera").State.Buffer("#go")
}

func hotlist(t *testing.T, n *Network, unread, highlights int) {
	t.Helper()
	items := []map[string]any{}
	if unread+highlights > 0 {
		items = append(items, map[string]any{"buffer_id": 2, "count": []int{0, unread, 0, highlights}})
	}
	n.relayResponse(relay.Response{Type: "hotlist", Body: body(t, items)})
}

var chatter = []relay.Line{
	relayLine(1, 0, "old"),
	relayLine(2, 1, "me: hi", "notify_highlight"),
	relayLine(3, 2, "chatter"),
}

// settle gives a read marker write, which runs on its own goroutine, time to
// reach the backend.
func settle(m *Manager) {
	m.Unlock()
	time.Sleep(200 * time.Millisecond)
	m.Lock()
}

func TestWeeChatPartialReadLeavesTheHotlist(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := mentionChannel(n, 1, chatter...)
	g := m.Network("r1/relay/irc:libera")
	g.MarkHighlightsRead("#go")
	settle(m)
	if len(stub.reads) != 0 {
		t.Error("WeeChat can only clear the whole buffer, but a partial read was sent")
	}
	if b.Highlights != 0 || b.Unread != 1 {
		t.Errorf("after viewing: unread %d highlights %d", b.Unread, b.Highlights)
	}
	// Reading the whole buffer still reaches WeeChat.
	g.MarkRead("#go")
	settle(m)
	if len(stub.reads) != 1 {
		t.Errorf("full read sent %d times", len(stub.reads))
	}
}

func TestPartialReadSendsAPositionWhereSupported(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	marker := &markerRelay{}
	n.relayS.session = marker
	mentionChannel(n, 1, chatter...)
	m.Network("r1/relay/irc:libera").MarkHighlightsRead("#go")
	settle(m)
	marker.mu.Lock()
	defer marker.mu.Unlock()
	if len(marker.at) != 1 || !marker.at[0].Equal(time.Date(2024, 5, 1, 10, 1, 0, 0, time.UTC)) {
		t.Errorf("read position sent: %v, want the mention's time", marker.at)
	}
}

func TestStaleHotlistDoesNotRestoreAReadMention(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := mentionChannel(n, 1, chatter...)
	m.Network("r1/relay/irc:libera").MarkHighlightsRead("#go")
	// WeeChat was not told, so it still reports the mention and the line after.
	hotlist(t, n, 1, 1)
	if b.Highlights != 0 || b.Unread != 1 {
		t.Errorf("after the next hotlist: unread %d highlights %d", b.Unread, b.Highlights)
	}
	// A reconnect sends the buffer and the hotlist again.
	mentionChannel(n, 1, chatter...)
	hotlist(t, n, 1, 1)
	if b.Highlights != 0 || b.Unread != 1 {
		t.Errorf("after a reconnect: unread %d highlights %d", b.Unread, b.Highlights)
	}
	// A new mention still counts.
	n.relayResponse(relay.Response{Type: "line", BufferID: 2, Event: "buffer_line_added", Body: body(t, relayLine(4, 3, "me: again", "notify_highlight"))})
	hotlist(t, n, 1, 2)
	if b.Highlights != 1 {
		t.Errorf("new mention: highlights %d", b.Highlights)
	}
}

func TestReadMentionStaysReadAfterARestart(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	mentionChannel(n, 1, chatter...)
	g := m.Network("r1/relay/irc:libera")
	g.MarkHighlightsRead("#go")
	saved := g.read["#go"]

	m2, n2, _ := relayNetwork(t)
	m2.Lock()
	defer m2.Unlock()
	mentionChannel(n2, 1)
	g2 := m2.Network("r1/relay/irc:libera")
	g2.read["#go"] = saved
	b := mentionChannel(n2, 1, chatter...)
	hotlist(t, n2, 1, 1)
	if b.Highlights != 0 || b.Unread != 1 {
		t.Errorf("after a restart: unread %d highlights %d", b.Unread, b.Highlights)
	}
	// The read mention is still listed in Mentions.
	if !b.Entries[1].Highlight {
		t.Error("a read mention lost its highlight")
	}
}

func TestHotlistCountsLinesMissedInAGap(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := mentionChannel(n, 1, chatter...)
	g := m.Network("r1/relay/irc:libera")
	g.MarkRead("#go")
	// After a long absence the snapshot no longer reaches back to what was
	// held, and a mention sits in the part that was not sent.
	mentionChannel(n, -1, relayLine(200, 40, "much later"))
	hotlist(t, n, 120, 1)
	if b.Highlights != 1 {
		t.Errorf("mention in the gap was dropped: highlights %d", b.Highlights)
	}
}

func TestDismissedOlderMentionStaysDismissed(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	// The mention is older than the lines the relay sent, and nothing here was
	// ever read.
	b := mentionChannel(n, -1, relayLine(150, 30, "chatter"))
	hotlist(t, n, 120, 1)
	g := m.Network("r1/relay/irc:libera")
	g.MarkHighlightsRead("#go")
	hotlist(t, n, 120, 1)
	if b.Highlights != 0 {
		t.Errorf("the dismissed mention came back: %d", b.Highlights)
	}
	hotlist(t, n, 121, 2)
	if b.Highlights != 1 {
		t.Errorf("a newer mention: highlights %d", b.Highlights)
	}
}

func TestEditedLineStaysRead(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := mentionChannel(n, 1, chatter...)
	m.Network("r1/relay/irc:libera").MarkHighlightsRead("#go")
	n.relayResponse(relay.Response{Type: "line", BufferID: 2, Event: "buffer_line_data_changed", Body: body(t, relayLine(2, 1, "me: hi (edited)", "notify_highlight"))})
	if b.Highlights != 0 {
		t.Errorf("a changed line became unread again: %d", b.Highlights)
	}
}

func TestMentionReadElsewhereIsStillListed(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	// WeeChat's own read position is already past the mention.
	b := mentionChannel(n, 3, chatter...)
	if !b.Entries[1].Highlight || b.Highlights != 0 {
		t.Errorf("highlight %t, count %d; want a highlighted line that is read", b.Entries[1].Highlight, b.Highlights)
	}
}

// WeeChat's counts restart from zero after a full read, so the next mention
// must not be taken for the one already seen.
func TestMentionAfterAFullReadCounts(t *testing.T) {
	for name, read := range map[string]func(*Network){
		"buffer":   func(g *Network) { g.MarkRead("#go") },
		"mentions": func(g *Network) { g.MarkHighlightsRead("#go") },
	} {
		t.Run(name, func(t *testing.T) {
			m, n, _ := relayNetwork(t)
			m.Lock()
			defer m.Unlock()
			b := mentionChannel(n, 1, chatter[:2]...)
			hotlist(t, n, 0, 1)
			read(m.Network("r1/relay/irc:libera"))
			n.relayResponse(relay.Response{Type: "line", BufferID: 2, Event: "buffer_line_added", Body: body(t, relayLine(4, 3, "me: again", "notify_highlight"))})
			hotlist(t, n, 0, 1)
			if b.Highlights != 1 || b.Unread != 1 {
				t.Errorf("new mention: unread %d highlights %d", b.Unread, b.Highlights)
			}
		})
	}
}

// A live line can carry a time behind the read position (a skewed clock).
func TestHotlistKeepsALateLiveMention(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := mentionChannel(n, 1, chatter...)
	m.Network("r1/relay/irc:libera").MarkRead("#go")
	n.relayResponse(relay.Response{Type: "line", BufferID: 2, Event: "buffer_line_added", Body: body(t, relayLine(4, 1, "me: late", "notify_highlight"))})
	hotlist(t, n, 0, 1)
	if b.Highlights != 1 {
		t.Errorf("late mention: highlights %d", b.Highlights)
	}
}

func TestViewingMentionsOnDirectIRC(t *testing.T) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "i1", Name: "IRC", Address: "irc.example.invalid:6697", Nick: "me"})
	lines := []irc.Message{
		mustParse(t, "@time=2024-05-01T10:01:00.000Z;msgid=a :bob!u@h PRIVMSG #go :me: hi"),
		mustParse(t, "@time=2024-05-01T10:02:00.000Z;msgid=b :bob!u@h PRIVMSG #go :chatter"),
	}
	for _, line := range lines {
		n.State.Message(line, false)
	}
	n.MarkHighlightsRead("#go")
	at := time.Date(2024, 5, 1, 10, 1, 0, 0, time.UTC)
	if !n.read["#go"].Equal(at) {
		t.Errorf("saved position %v, want the mention's time", n.read["#go"])
	}
	// After a restart the history is replayed under the saved position.
	b := n.State.Buffer("#go")
	b.Entries, b.Lines, b.ReadAt = nil, nil, time.Time{}
	n.applySavedRead(b)
	for _, line := range lines {
		n.State.Message(line, false)
	}
	if b.Highlights != 0 || b.Unread != 1 {
		t.Errorf("after replay: unread %d highlights %d", b.Unread, b.Highlights)
	}
}

// Our own marker comes back from the server. It carries the mention's time,
// which a later line can share.
func TestEchoedMarkerLeavesATiedLineUnread(t *testing.T) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "i1", Name: "IRC", Address: "irc.example.invalid:6697", Nick: "me"})
	for _, line := range []string{
		"@time=2024-05-01T10:01:00.000Z;msgid=a :bob!u@h PRIVMSG #go :me: hi",
		"@time=2024-05-01T10:01:00.000Z;msgid=b :bob!u@h PRIVMSG #go :chatter",
	} {
		n.State.Message(mustParse(t, line), false)
	}
	n.MarkHighlightsRead("#go")
	b := n.State.Buffer("#go")
	for _, step := range []struct {
		stamp  string
		unread int
	}{
		{"2024-05-01T10:01:00.000Z", 1},
		{"2024-05-01T10:00:00.000Z", 1},
		{"2024-05-01T10:02:00.000Z", 0},
	} {
		n.remoteRead(mustParse(t, ":irc.example.invalid MARKREAD #go timestamp="+step.stamp))
		if b.Unread != step.unread {
			t.Errorf("after a marker at %s: unread %d, want %d", step.stamp, b.Unread, step.unread)
		}
	}
}

func TestWeeChatOtherClientClearedHotlist(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := mentionChannel(n, 1, chatter...)
	child := m.Network("r1/relay/irc:libera")
	hotlist(t, n, 1, 1)
	if b.Unread != 2 {
		t.Fatal(b.Unread)
	}
	hotlist(t, n, 0, 0)
	if b.Unread != 0 || b.Highlights != 0 || !child.read[child.Fold("#go")].Equal(b.Entries[2].At) {
		t.Fatal("peer read not applied", b.ReadAt, b.Unread)
	}
	if len(child.syncs) != 0 || len(stub.reads) != 0 {
		t.Fatal("peer read echoed")
	}
}
