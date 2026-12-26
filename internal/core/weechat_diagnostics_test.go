package core

import (
	"github.com/rnocx/irkki/internal/relay"
	"strings"
	"testing"
)

func TestWeeChatDiagnostics(t *testing.T) {
	b := &Buffer{Name: "private-channel"}
	b.SetCounts(2, 1)
	s := NetworkSnapshot{Nick: "private-nick", Log: []string{"private-log"}}
	s.ApplyWeeChat(&relay.Client{}, []*Buffer{b}, 3, true)
	for _, view := range []string{s.Overview(), s.Report()} {
		for _, part := range []string{"1 gaps", "3 history loads", "Local only", "Waiting for snapshot"} {
			if !strings.Contains(view, part) {
				t.Errorf("missing %q in %s", part, view)
			}
		}
	}
	if strings.Contains(s.Report(), "private-") {
		t.Fatal("diagnostics exposed private state")
	}
}
