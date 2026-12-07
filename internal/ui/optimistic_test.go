package ui

import (
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"strings"
	"testing"
	"time"
)

func TestReconcileRelayPendingFIFOAndAction(t *testing.T) {
	v := &view{
		nick:   "me",
		roster: irc.NewRoster(),
		pendingEchoes: map[string][]pendingEcho{
			"#go": {
				{target: "#go", text: "same", lineID: 1, created: time.Now()},
				{target: "#go", text: "same", lineID: 2, created: time.Now()},
			},
		},
		history: map[string][]chatLine{"#go": {
			{ID: 1, Author: "me", Text: "same"},
			{ID: 2, Author: "me", Text: "same"},
		}},
	}
	line := relay.Line{ID: 42, Prefix: "me", Message: "same", Displayed: true}
	if !v.reconcileRelayPending("#go", line, chatLine{Author: "me", Text: "same", MessageID: "relay:42"}) {
		t.Fatal("relay echo was not matched")
	}
	if len(v.pendingEchoes["#go"]) != 1 || v.pendingEchoes["#go"][0].lineID != 2 {
		t.Fatal("relay duplicate messages were not matched FIFO")
	}
	if v.history["#go"][0].MessageID != "relay:42" || v.history["#go"][0].ID != 1 {
		t.Fatal("authoritative relay identity did not replace the first local line")
	}

	v.pendingEchoes["#go"] = []pendingEcho{{target: "#go", text: "waves", action: true, lineID: 2}}
	if !v.reconcileRelayPending("#go", relay.Line{Prefix: "*", Message: "me waves", Tags: []string{"self_msg"}}, chatLine{Author: "*", Text: "me waves", Action: true}) {
		t.Fatal("relay action echo was not matched")
	}
}

func TestServerEchoReplacesTheLineShownOnSend(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	v.nick = "me"
	v.addPendingChat("#go", []string{"hello"}, false)
	m, err := irc.Parse("@msgid=abc;time=2026-01-01T00:00:00.000Z :me!u@h PRIVMSG #go :hello")
	if err != nil {
		t.Fatal(err)
	}
	v.handleEvent(irc.Event{Message: m})
	lines := v.history["#go"]
	if len(lines) != 1 || lines[0].MessageID != "abc" || !lines[0].ServerTime {
		t.Fatalf("history = %+v, want one line with the server's details", lines)
	}
	if len(v.pendingEchoes["#go"]) != 0 {
		t.Errorf("pending = %v", v.pendingEchoes["#go"])
	}
	// The same words sent from another client are a new line.
	m2, _ := irc.Parse("@msgid=def :me!u@h PRIVMSG #go :hello")
	v.handleEvent(irc.Event{Message: m2})
	if len(v.history["#go"]) != 2 {
		t.Errorf("a second message was swallowed: %d lines", len(v.history["#go"]))
	}
}

func TestRelayEchoSettlesTheLineInTheChildView(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	v.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	v.relayBuffer(relay.Buffer{ID: 5, Name: "irc.libera.#go", Local: map[string]string{"type": "channel", "channel": "#go", "nick": "me", "server": "libera", "plugin": "irc"}}, false)
	group := v.relayState.bindings[5].view
	if group == v {
		t.Fatal("expected a per-network child view")
	}
	group.addPendingChat("#go", []string{"hello"}, false)
	v.relayResponse(relayLine(t, 5, "me", "hello", 0, "irc_privmsg", "nick_me"))
	count := 0
	for _, l := range group.history["#go"] {
		if l.Text == "hello" {
			count++
		}
	}
	if count != 1 || len(group.pendingEchoes["#go"]) != 0 {
		t.Errorf("%d copies of the line, pending %v", count, group.pendingEchoes["#go"])
	}
}

func TestServerEchoStillSettlesALineTheServerTrimmedOrCut(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	v.nick = "me"
	long := strings.Repeat("x", 230)
	v.addPendingChat("#go", []string{"hello  "}, false)
	v.addPendingChat("#go", []string{long + " tail"}, false)
	for _, text := range []string{"hello", long} {
		m, err := irc.Parse(":me!u@h PRIVMSG #go :" + text)
		if err != nil {
			t.Fatal(err)
		}
		v.handleEvent(irc.Event{Message: m})
	}
	if got := len(v.history["#go"]); got != 2 {
		t.Errorf("%d lines, want 2: the echo of a trimmed or cut message was shown as a new line", got)
	}
	if len(v.pendingEchoes["#go"]) != 0 {
		t.Errorf("pending = %v", v.pendingEchoes["#go"])
	}
}
