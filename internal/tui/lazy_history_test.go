package tui

import (
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

type fetchSession struct {
	completionSession
	fetched chan relay.ID
}

func (s *fetchSession) Fetch(id relay.ID, _ int) (relay.Response, error) {
	s.fetched <- id
	return relay.Response{}, nil
}

// Injected lists private conversations without their history. Opening one must
// ask for it rather than wait for the background queue.
func TestOpeningAListedInjectedConversationAsksForItsHistory(t *testing.T) {
	a, n := workflowFixture(t)
	s := &fetchSession{fetched: make(chan relay.ID, 4)}
	n.profile.Backend = "injected-api"
	n.relay = s
	n.status = "connected"
	n.remote = map[string]relay.ID{"injected.libera.alice": 7}
	n.state.Buffer("injected.libera.alice")
	a.selectBuffer(selection{n, "injected.libera.alice"})
	select {
	case id := <-s.fetched:
		if id != 7 {
			t.Fatalf("fetched buffer %v", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no history was asked for")
	}
}
