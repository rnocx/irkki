package ui

import (
	"context"
	"encoding/json"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"testing"
	"time"
)

func TestSavedReadPositionSchedulesSynchronization(t *testing.T) {
	v := featureView(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel() // Cancel the debounce timer before it starts any background work.
	v.connectionContext = ctx
	at := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	v.client = &relayCommands{buffers: map[string]relay.Buffer{"#go": {ID: 3}}}
	v.initTimeline()
	key := v.roster.Fold("#go")
	v.timeline.readTimes[key] = at
	v.history["#go"] = []chatLine{{ID: 1, At: at, ServerTime: true, Author: "alice", Text: "already read"}}
	v.markRead("#go")
	if v.timeline.readSequence[key] != 1 {
		t.Fatal("saved position was not scheduled for this connection")
	}
	// An acknowledged position should not be sent on every scroll/refresh.
	acknowledged := v.timeline.readSync[key]
	acknowledged.Begin()
	acknowledged.Done(at, time.Now(), nil)
	v.markRead("#go")
	if v.timeline.readSequence[key] != 1 {
		t.Fatal("acknowledged position scheduled again")
	}
	// A reconnect must send the same saved position again.
	v.generation++
	v.markRead("#go")
	if v.timeline.readSequence[key] != 2 {
		t.Fatal("reconnect skipped saved position")
	}
}

func TestLateHotlistCannotRestoreReadBadge(t *testing.T) {
	v := featureView(t)
	v.profile.Backend = "injected-api"
	v.relayState = &relayState{bindings: map[relay.ID]relayBinding{3: {view: v, target: "#go"}}}
	v.addLine("#go", chatLine{Author: "mira", Text: "old message", ServerTime: true}, true)
	v.selectBuffer("#go")
	v.selectBuffer("#design")
	snapshot := func() {
		data, _ := json.Marshal([]map[string]any{{"buffer_id": 3, "count": []int{0, 0, 1, 0}}})
		v.relayResponse(relay.Response{Type: "hotlist", Body: data})
	}
	snapshot()
	snapshot()
	if v.counts.Unread("#go") != 0 {
		t.Fatal("late snapshot resurrected read badge", v.counts)
	}
	v.addLine("#go", chatLine{Author: "mira", Text: "actually new", ServerTime: true}, true)
	snapshot()
	if v.counts.Unread("#go") != 1 {
		t.Fatal("genuinely new message lost its badge", v.counts)
	}
}

func TestHistoryArrivingInVisibleChannelIsRead(t *testing.T) {
	v := featureView(t)
	v.profile.Backend = "injected-api"
	v.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}}
	v.selectBuffer("#go")
	v.relayBuffer(relay.Buffer{ID: 3, Name: "injected.net.#go", Local: map[string]string{"channel": "#go", "nick": "alex"}, Lines: []relay.Line{{ID: 1, Date: "2026-11-10T10:00:00Z", Prefix: "mira", Message: "loaded while reading", Displayed: true}}}, false)
	if v.counts.Unread("#go") != 0 || v.lastRead["#go"] == 0 {
		t.Fatal("visible history never marked read", v.counts, v.lastRead)
	}
	v.selectBuffer("#design")
	raw := json.RawMessage(`[{"buffer_id":3,"count":[0,0,1,0]}]`)
	v.relayResponse(relay.Response{Type: "hotlist", Body: raw})
	if v.counts.Unread("#go") != 0 {
		t.Fatal("read history resurrected badge after leaving")
	}
}

func TestVisibleIRCHistoryClearsUnreadAndMentions(t *testing.T) {
	v := featureView(t)
	v.selectBuffer("#go")
	v.receiveHistory(&irc.HistoryBatch{Target: "#go", Kind: "chathistory", Messages: []irc.Message{historyMessage(t, "@time=2026-11-10T10:00:00Z :mira PRIVMSG #go :alex: loaded while reading")}})
	if v.counts.Unread("#go") != 0 || v.lastRead["#go"] == 0 || v.mentionsUnseen != 0 {
		t.Fatal("visible history still unread", v.counts, v.lastRead, v.mentionsUnseen)
	}
	v.selectBuffer("#design")
	v.addLine("#go", chatLine{Author: "mira", Text: "alex: genuinely new"}, true)
	if v.mentionsUnseen != 1 {
		t.Fatal("new mention missing")
	}
	v.selectBuffer("#go")
	if v.mentionsUnseen != 0 {
		t.Fatal("read conversation retained mention badge")
	}
}
