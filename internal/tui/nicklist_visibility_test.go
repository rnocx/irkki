package tui

import (
	"github.com/rnocx/irkki/internal/relay"
	"github.com/gdamore/tcell/v2"
	"testing"
)

func TestNicklistFollowsBufferTypeAndPreservesPreference(t *testing.T) {
	a, n := workflowFixture(t)
	visible := func() bool {
		for i := 0; i < a.layout.GetItemCount(); i++ {
			if a.layout.GetItem(i) == a.nicks {
				return true
			}
		}
		return false
	}
	for _, backend := range []string{"", "weechat", "injected-api"} {
		n.profile.Backend = backend
		n.metadata = map[string]relay.Buffer{
			"opaque.channel": {Local: map[string]string{"type": "channel"}},
			"opaque.private": {Local: map[string]string{"type": "private"}},
		}
		for _, channel := range []string{"#go", "opaque.channel"} {
			n.state.Buffer(channel)
			n.state.Buffer("alice")
			n.state.Buffer("opaque.private")
			a.showNicks = true
			a.selectBuffer(selection{n, channel})
			if !visible() {
				t.Fatal(backend, "channel nicklist hidden")
			}
			width := a.widths[1]
			for _, private := range []string{"alice", "opaque.private", "Server"} {
				a.selectBuffer(selection{n, private})
				if visible() || !a.showNicks {
					t.Fatal(backend, "nicklist visible outside channel or preference lost")
				}
				a.ui.GetInputCapture()(tcell.NewEventKey(tcell.KeyCtrlU, 0, 0))
				if !a.showNicks {
					t.Fatal("private chat toggled channel preference")
				}
			}
			a.selectBuffer(selection{n, channel})
			if !visible() || a.widths[1] != width {
				t.Fatal("channel nicklist did not restore")
			}
			a.showNicks = false
			a.relayout()
			a.selectBuffer(selection{n, "alice"})
			a.selectBuffer(selection{n, channel})
			if visible() {
				t.Fatal("manually collapsed nicklist reopened")
			}
		}
	}
}
