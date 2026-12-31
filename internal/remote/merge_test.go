package remote

import (
	"slices"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// A source whose clock is wrong keeps its own order.
func TestMergeWindowsKeepsEachOrder(t *testing.T) {
	now := time.Now()
	line := func(text string, at time.Duration) core.Entry { return core.Entry{Text: text, At: now.Add(at)} }
	var got []string
	for _, l := range MergeWindows([]Source{
		{Entries: []core.Entry{line("mine", 0)}},
		{Tag: "work", Entries: []core.Entry{line("first", time.Hour), line("second", -time.Hour)}},
	}) {
		got = append(got, l.Tag+" "+l.Text)
	}
	if !slices.Equal(got, []string{" mine", "work first", "work second"}) {
		t.Fatal(got)
	}
}
