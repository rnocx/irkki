package session

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func TestMoveCountsFromZeroAfterServer(t *testing.T) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "mv", Name: "Mv", Address: "x:1", Nick: "me"})
	for _, b := range []string{"#a", "#b", "#c", "#d"} {
		n.State.Buffer(b)
	}
	order := func() string { return strings.Join(n.Buffers(), " ") }
	if order() != "Server #a #b #c #d" {
		t.Fatalf("start: %s", order())
	}
	for _, c := range []struct {
		buffer string
		pos    int
		want   string
	}{
		{"#c", 0, "Server #c #a #b #d"},
		{"#c", 1, "Server #a #c #b #d"},
		{"#a", 3, "Server #c #b #d #a"},
		{"#a", 9, "Server #c #b #d #a"},
		{"#d", 1, "Server #c #d #b #a"},
	} {
		n.Move(c.buffer, c.pos)
		if order() != c.want {
			t.Errorf("Move(%s, %d) = %s, want %s", c.buffer, c.pos, order(), c.want)
		}
	}
}
