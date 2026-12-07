package ui

import (
	"fmt"
	"fyne.io/fyne/v2/test"
	"github.com/rnocx/irkki/internal/core"
	"os"
	"runtime/pprof"
	"testing"
	"time"
)

// Opt-in, synthetic profile of lines arriving in a full, visible buffer. It
// never connects or reads user profiles. Each case is a way the feed can get
// rebuilt on every line.
func TestLiveTrafficProfile(t *testing.T) {
	path := os.Getenv("IRKKI_PROFILE_LIVE")
	if path == "" {
		t.Skip("set IRKKI_PROFILE_LIVE to collect a live-traffic profile")
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := pprof.StartCPUProfile(f); err != nil {
		t.Fatal(err)
	}
	defer pprof.StopCPUProfile()
	cases := []struct {
		name  string
		setup func(v *view)
		line  func(i int) chatLine
	}{
		{"plain chat", func(*view) {}, func(i int) chatLine {
			return chatLine{Author: "alice", Text: fmt.Sprintf("Live message %d, https://example.com/%d", i, i)}
		}},
		{"new-messages divider", func(v *view) { v.divider = v.history["#busy"][500].ID }, func(i int) chatLine {
			return chatLine{Author: "alice", Text: fmt.Sprintf("Live message %d", i)}
		}},
		{"hidden joins and quits", func(v *view) { v.hideEvents = true }, func(i int) chatLine {
			return chatLine{Kind: core.EventJoin, Text: fmt.Sprintf("user%d joined", i)}
		}},
	}
	for _, c := range cases {
		a := test.NewApp()
		s := newWorkspace(a)
		s.w.Show()
		v := s.networks[0].view
		v.ready = true
		v.profile = connectionProfile{ID: "synthetic", Name: "Local"}
		v.nick = "me"
		v.ensureBuffer("#busy", false)
		for i := 0; i < historyLimit; i++ {
			v.history["#busy"] = append(v.history["#busy"], chatLine{ID: uint64(i + 1), Author: []string{"alice", "bob", "carol"}[i%3], Text: fmt.Sprintf("Earlier message %d with enough text to be a realistic chat line", i), At: time.Date(2026, 11, 10, 12, i/60, i%60, 0, time.UTC)})
		}
		v.nextID = historyLimit
		v.selectBuffer("#busy")
		c.setup(v)
		const lines = 200
		started := time.Now()
		for i := 0; i < lines; i++ {
			line := c.line(i)
			line.At = time.Now()
			v.addLine("#busy", line, line.Kind == core.EventNone)
		}
		t.Logf("%-24s %d lines: %s per line", c.name, lines, time.Since(started)/lines)
		s.w.Close()
		a.Quit()
	}
}
