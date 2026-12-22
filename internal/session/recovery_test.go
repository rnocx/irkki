package session

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func TestRecoveryCountsReplayedLinesAfterADrop(t *testing.T) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "r", Name: "R", Address: "x:1", Nick: "me", Reconnect: true})
	go_ := n.State.Buffer("#go")
	quiet := n.State.Buffer("#quiet")
	t0 := time.Now().Add(-time.Hour)
	go_.Add(core.Entry{Text: "<a> before the drop", At: t0})
	quiet.Add(core.Entry{Text: "<a> old", At: t0})
	n.IRC, n.Client, n.Ready = &irc.Client{}, nil, true

	n.lost(n.Gen, errors.New("ping timeout"))
	if !n.Recovery.Active || n.Recovery.Targets["#go"] == nil || n.Recovery.Targets["#quiet"] == nil {
		t.Fatalf("a drop must start tracking every buffer: %+v", n.Recovery)
	}
	if n.Recovery.Targets["#go"].Since != t0 {
		t.Errorf("mark is the newest line: %v", n.Recovery.Targets["#go"].Since)
	}
	if n.RecoverySummary() != "" {
		t.Error("nothing to report while still down")
	}

	// The server accepts us again; both buffers now wait for a replay.
	n.Recovery.Active = false
	n.Recovery.Targets["#go"].Waiting = true
	n.Recovery.Targets["#quiet"].Waiting = true
	if !strings.HasPrefix(n.RecoverySummary(), "Syncing 2 conversations") {
		t.Errorf("summary: %q", n.RecoverySummary())
	}

	msg := func(text string, ago time.Duration) irc.Message {
		mm, err := irc.Parse("@time=" + time.Now().Add(-ago).UTC().Format("2006-01-02T15:04:05.000Z") + " :bob!b@h PRIVMSG #go :" + text)
		if err != nil {
			t.Fatal(err)
		}
		return mm
	}
	n.historyBatch(&irc.HistoryBatch{Target: "#go", Kind: "chathistory", Messages: []irc.Message{
		msg("old news", 2*time.Hour), msg("missed one", 10*time.Minute), msg("missed two", 5*time.Minute),
	}})
	n.historyBatch(&irc.HistoryBatch{Target: "#quiet", Kind: "chathistory"}) // an empty replay still answers
	tg := n.Recovery.Targets["#go"]
	if tg.Waiting || tg.Count != 2 || tg.Missing {
		t.Errorf("#go: %+v", tg)
	}
	if !strings.Contains(tg.First.Text, "missed one") {
		t.Errorf("first recovered line: %q", tg.First.Text)
	}
	if q := n.Recovery.Targets["#quiet"]; q.Waiting || q.Count != 0 {
		t.Errorf("#quiet: %+v", q)
	}
	if got := n.RecoverySummary(); got != "Back online · 2 recovered across 1 buffers" {
		t.Errorf("summary: %q", got)
	}
	rec := n.Recovered()
	if len(rec) != 1 || rec[0].Name != "#go" || rec[0].Count != 2 {
		t.Errorf("recovered list: %+v", rec)
	}

	// A buffer whose replay fails, or never comes, is a possible gap.
	n.Recovery.Targets["#quiet"].Waiting = true
	n.historyFailed("#quiet")
	if !strings.Contains(n.RecoverySummary(), "possible gaps since") {
		t.Errorf("summary after a failure: %q", n.RecoverySummary())
	}
	n.DismissRecovery()
	if n.RecoverySummary() != "" || len(n.Recovered()) != 0 {
		t.Error("dismiss must clear the notice")
	}
}

func TestRecoveryWithoutHistorySupportMarksGaps(t *testing.T) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "r2", Name: "R2", Address: "x:1", Nick: "me"})
	n.State.Buffer("#go").Add(core.Entry{Text: "<a> hi", At: time.Now().Add(-time.Minute)})
	n.IRC, n.Ready = &irc.Client{}, true
	n.lost(n.Gen, errors.New("reset"))
	n.IRC = &irc.Client{} // a new client without the history capability
	n.finishRecovery(n.Gen)
	if got := n.RecoverySummary(); !strings.Contains(got, "possible gaps since") {
		t.Errorf("summary: %q", got)
	}
}
