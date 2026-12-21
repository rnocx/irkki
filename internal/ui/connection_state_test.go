package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func TestDisconnectKeepsConversationsUntilRegistration(t *testing.T) {
	v := featureView(t)
	v.profile.Reconnect = false
	v.addLine("#go", chatLine{Author: "alice", Text: "retained history"}, false)
	v.selectBuffer("#go")
	v.input.setTextAtEnd("unsent draft")
	serverLine(t, v, ":alex JOIN #go")
	serverLine(t, v, ":s 353 alex = #go :@alice alex")
	v.connectionLost(errors.New("SSH tunnel closed"))
	if !slices.Contains(v.channels, "#go") || v.target != "#go" {
		t.Fatal("cached conversation disappeared")
	}
	if v.ready || len(v.members) != 0 || v.roster.Has("#go") {
		t.Fatal("disconnected session retained live membership")
	}
	if !v.connectionBanner.Visible() || !strings.Contains(v.connectionBanner.Text, "SSH tunnel closed") {
		t.Fatal("connection failure missing from the main pane")
	}
	v.status.SetText("Unrelated status message")
	if !v.connectionBanner.Visible() {
		t.Fatal("status message hid the disconnect notice")
	}
	if !slices.Contains(v.bufferOrder(), "#go") {
		t.Fatal("saving offline layout would forget the conversation")
	}
	v.event(irc.Event{Message: irc.Message{Command: "001", Params: []string{"alex", "welcome back"}}})
	if v.target != "#go" || v.input.Text != "unsent draft" || len(v.history["#go"]) == 0 {
		t.Fatal("reconnection lost the conversation or draft")
	}
	if !strings.Contains(v.connectionBanner.Text, "possible gaps") {
		t.Fatal("missing history warning")
	}
}

func TestClosedEventStreamsDisconnectOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		relay bool
	}{
		{name: "IRC"},
		{name: "relay", relay: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := featureView(t)
			v.connectionContext = context.Background()
			v.selectBuffer("#go")
			generation := v.generation
			closed := func() {
				if tc.relay {
					events := make(chan relay.Event)
					close(events)
					v.pumpRelay(v.connectionContext, events, nil, &sync.Map{}, generation)
				} else {
					events := make(chan irc.Event)
					close(events)
					v.pumpIRC(events, nil, "network", generation, v.sessionID)
				}
			}
			closed()
			if v.ready || !slices.Contains(v.channels, "#go") || !strings.Contains(v.connectionBanner.Text, "stream closed") {
				t.Fatal("closed stream left the conversation online")
			}
			lines := len(v.history["Server"])
			closed()
			if len(v.history["Server"]) != lines {
				t.Fatal("old stream disconnected the session twice")
			}
		})
	}
}

func TestBackgroundDisconnectIsVisibleWithoutStealingFocus(t *testing.T) {
	s, background, active := unifiedFixture(t)
	background.connectionLost(errors.New("connection reset"))
	if s.active.view != active || active.target != "#same" {
		t.Fatal("background disconnect changed the active conversation")
	}
	if !active.connectionBanner.Visible() || !strings.Contains(active.connectionBanner.Text, "Libera") {
		t.Fatal("background disconnect was not visible in the active pane")
	}
	if !slices.ContainsFunc(s.entries(), func(row sidebarEntry) bool { return row.view == background && row.buffer == "#same" }) {
		t.Fatal("offline conversation missing")
	}
}

func TestParentFailureSuspendsDesktopChildren(t *testing.T) {
	s, parent, child := unifiedFixture(t)
	child.bouncerParent = parent
	child.profile.ParentID = parent.profile.ID
	parent.connectionLost(errors.New("SSH tunnel closed"))
	if parent.ready || child.ready || !slices.Contains(child.channels, "#same") || child.target != "#same" {
		t.Fatal("parent failure left a child conversation live")
	}
	if s.active.view != child || !child.connectionBanner.Visible() {
		t.Fatal("parent failure stole focus or hid its notice")
	}
}
