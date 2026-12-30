package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relayapi"
)

func TestDisconnectRemovesConversationsAndLiveState(t *testing.T) {
	a, n := workflowFixture(t)
	n.ctx, n.cancel = context.WithCancel(a.ctx)
	n.status = "connected"
	n.state.Buffer("#go").Append("retained history")
	n.state.Buffer("alice")
	n.state.Roster.Apply(irc.Message{Prefix: "me", Command: "JOIN", Params: []string{"#go"}}, "me")
	n.state.Roster.Apply(irc.Message{Command: "353", Params: []string{"me", "=", "#go", "@alice me"}}, "me")
	a.selectBuffer(selection{n, "#go"})
	a.input.SetText("unsent draft")
	n.typingTracker().Set("#go", "alice", "active", a.clock())
	a.lost(n, n.generation, errors.New("SSH tunnel closed"))
	if len(n.state.Buffers) != 1 || n.state.Buffers[0].Name != "Server" || a.selected.name != "Server" {
		t.Fatal("disconnected conversations remain visible")
	}
	if n.state.Roster.Has("#go") || len(n.state.Roster.Members("#go")) != 0 || a.typingLine(a.clock()) != "" {
		t.Fatal("disconnected session retained live state")
	}
	if !strings.Contains(a.connectionBanner.GetText(true), "SSH tunnel closed") {
		t.Fatal("connection failure missing from the main window")
	}
	a.message("Unrelated status message")
	if !strings.Contains(a.connectionBanner.GetText(true), "SSH tunnel closed") {
		t.Fatal("status message hid the connection failure")
	}
	a.ircMessage(n, irc.Message{Command: "001", Params: []string{"me", "welcome"}})
	a.render()
	if a.selected.name != "#go" || a.input.GetText() != "unsent draft" || a.connectionBannerRows != 0 {
		t.Fatal("reconnection did not restore the draft or clear the failure notice")
	}
	if !strings.Contains(strings.Join(n.state.Buffer("#go").Lines, "\n"), "retained history") {
		t.Fatal("reconnection lost conversation history")
	}
}

func TestDisconnectNoticeVisibleWithoutSidebars(t *testing.T) {
	for _, tc := range []struct {
		name    string
		classic bool
	}{
		{name: "normal"},
		{name: "classic", classic: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, n := workflowFixture(t)
			a.showBuffers = false
			a.visual.ClassicLayout = tc.classic
			n.status = "retry in 2s"
			n.connectionError = "connection reset"
			a.relayout()
			a.render()
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(60, 20)
			a.pages.SetRect(0, 0, 60, 20)
			a.pages.Draw(screen)
			var top strings.Builder
			for x := 0; x < 60; x++ {
				r, _, _, _ := screen.GetContent(x, 0)
				top.WriteRune(r)
			}
			if !strings.Contains(top.String(), "Disconnected") || !strings.Contains(top.String(), "retry in 2s") {
				t.Fatal("disconnect notice was hidden", top.String())
			}
		})
	}
}

func TestParentFailureSuspendsChildren(t *testing.T) {
	a, parent := workflowFixture(t)
	parent.ctx, parent.cancel = context.WithCancel(a.ctx)
	child := &network{profile: core.Profile{ID: "child", ParentID: parent.profile.ID}, state: core.NewState("me"), status: "connected"}
	child.ctx, child.cancel = context.WithCancel(parent.ctx)
	child.state.Buffer("#go")
	a.networks = append(a.networks, child)
	a.selectBuffer(selection{child, "#go"})
	a.lost(parent, parent.generation, errors.New("bouncer connection lost"))
	if child.ctx.Err() == nil || child.status != "waiting for bouncer" || len(child.state.Buffers) != 1 || a.selected.name != "Server" {
		t.Fatal("parent failure left a child conversation live")
	}
}

func TestJoinKeysAreRememberedPerChannelForRejoin(t *testing.T) {
	a := &app{}
	n := &network{state: core.NewState("me")}
	a.rememberJoinKeys(n, "#Secret,#open,#two", "k1,,k3")
	if n.joinKey("#secret") != "k1" || n.joinKey("#OPEN") != "" || n.joinKey("#two") != "k3" || n.joinKey("#none") != "" {
		t.Errorf("keys = %v", n.joinKeys)
	}
}

func TestRelaySnapshotStopsRetry(t *testing.T) {
	a, n := workflowFixture(t)
	n.ctx, n.cancel = context.WithCancel(a.ctx)
	defer n.cancel()
	n.profile.Backend = "irkki"
	n.profile.Reconnect = true
	a.lost(n, n.generation, relayapi.ErrSnapshotTooLarge)
	if n.retry.Attempts != 0 || n.status != "reconnect stopped" || !strings.Contains(n.connectionError, "-channel") {
		t.Fatal(n.status, n.connectionError)
	}
}
