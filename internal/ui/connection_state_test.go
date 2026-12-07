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

func TestDisconnectRemovesConversationsUntilRegistration(t *testing.T) {
	v := featureView(t)
	v.profile.Reconnect = false
	v.addLine("#go", chatLine{Author: "alice", Text: "retained history"}, false)
	v.selectBuffer("#go")
	v.input.setTextAtEnd("unsent draft")
	serverLine(t, v, ":alex JOIN #go")
	serverLine(t, v, ":s 353 alex = #go :@alice alex")
	v.connectionLost(errors.New("SSH tunnel closed"))
	if len(v.channels) != 1 || v.channels[0] != "Server" || v.target != "Server" {
		t.Fatal("disconnected conversations remain visible")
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
	if v.connectionBanner.Visible() {
		t.Fatal("successful registration did not clear the notice")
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
			if v.ready || len(v.channels) != 1 || !strings.Contains(v.connectionBanner.Text, "stream closed") {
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
	for _, row := range s.entries() {
		if row.view == background && row.buffer != "Server" {
			t.Fatal("disconnected network still lists conversations")
		}
	}
}

func TestParentFailureSuspendsDesktopChildren(t *testing.T) {
	s, parent, child := unifiedFixture(t)
	child.bouncerParent = parent
	child.profile.ParentID = parent.profile.ID
	parent.connectionLost(errors.New("SSH tunnel closed"))
	if parent.ready || child.ready || len(child.channels) != 1 || child.target != "Server" {
		t.Fatal("parent failure left a child conversation live")
	}
	if s.active.view != child || !child.connectionBanner.Visible() {
		t.Fatal("parent failure stole focus or hid its notice")
	}
}
