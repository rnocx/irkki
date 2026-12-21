package session

import (
	"fmt"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func TestManagerScrollbackAppliesToExistingAndNewNetworks(t *testing.T) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "a", Name: "A", Address: "x:1", Nick: "me"})
	if n.State.Limit() != core.DefaultScrollback {
		t.Fatalf("unset limit = %d", n.State.Limit())
	}
	m.SetScrollback(300)
	b := n.State.Buffer("#go")
	for i := 0; i < 500; i++ {
		msg, _ := irc.Parse(fmt.Sprintf("@time=%s :kai!k@h PRIVMSG #go :line %d", time.Unix(1_700_000_000+int64(i), 0).UTC().Format("2006-01-02T15:04:05.000Z"), i))
		n.handleIRC(n.Gen, irc.Event{Message: msg})
	}
	if len(b.Entries) != 300 {
		t.Fatalf("entries = %d, want 300", len(b.Entries))
	}
	m.SetScrollback(100)
	if len(b.Entries) != 100 || b.Unread > 100 {
		t.Fatalf("after lowering: entries=%d unread=%d", len(b.Entries), b.Unread)
	}
	if got := m.Add(core.Profile{ID: "b", Name: "B", Address: "x:2", Nick: "me"}).State.Limit(); got != 100 {
		t.Fatalf("new network limit = %d", got)
	}
}

func TestHistoryPagingFollowsTheLimit(t *testing.T) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	m.SetScrollback(2000)
	n := m.Add(core.Profile{ID: "a", Name: "A", Address: "x:1", Nick: "me"})
	n.Ready = true
	// CanLoadOlder needs a client; the limit part is what is checked here, so
	// compare against the same rule it uses.
	b := n.State.Buffer("#go")
	for i := 0; i < 1500; i++ {
		b.Add(core.Entry{Text: fmt.Sprint(i), At: time.Unix(1_700_000_000+int64(i), 0)})
	}
	if len(b.Entries) >= n.State.Limit() {
		t.Fatalf("1500 lines should still be below the 2000 limit, limit=%d", n.State.Limit())
	}
	m.SetScrollback(1000)
	if len(b.Entries) != 1000 || len(b.Entries) < n.State.Limit() {
		t.Fatalf("entries=%d limit=%d", len(b.Entries), n.State.Limit())
	}
}
