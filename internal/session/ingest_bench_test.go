package session

import (
	"fmt"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func benchIngest(b *testing.B, scrollback int) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	m.SetScrollback(scrollback)
	n := m.Add(core.Profile{ID: "a", Name: "A", Address: "x:1", Nick: "me"})
	feed := func(i int) {
		msg, _ := irc.Parse(fmt.Sprintf("@time=%s :kai!k@h PRIVMSG #go :line number %d with some words", time.Unix(1_700_000_000+int64(i), 0).UTC().Format("2006-01-02T15:04:05.000Z"), i))
		n.handleIRC(n.Gen, irc.Event{Message: msg})
	}
	for i := 0; i < scrollback; i++ {
		feed(i)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		feed(scrollback + i)
	}
}

func BenchmarkIngest1k(b *testing.B)  { benchIngest(b, 1000) }
func BenchmarkIngest50k(b *testing.B) { benchIngest(b, 50000) }
