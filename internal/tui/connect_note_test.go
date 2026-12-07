package tui

import "testing"

func TestConnectingNoteBecomesConnected(t *testing.T) {
	a, n := workflowFixture(t)
	a.statusKeys = "Ctrl+N connect"
	a.networkMessage(connectingText(n.profile.Name))
	a.ircMessage(n, tagmsg(t, ":irc.example 001 me :Welcome"))
	if got := a.status.GetText(true); got != "Connected to Network | Ctrl+N connect" {
		t.Fatalf("status %q", got)
	}
	a.message("Something else")
	a.ircMessage(n, tagmsg(t, ":irc.example 001 me :Welcome"))
	if got := a.status.GetText(true); got != "Something else" {
		t.Fatalf("a later message must survive, got %q", got)
	}
}

func TestSwitchingNetworkShowsItsStatus(t *testing.T) {
	a, n, m := jumpFixture(t)
	a.statusKeys = "Ctrl+N connect"
	n.status, m.status = "connected", "disconnected"
	a.selected = selection{m, "Server"}
	a.selectBuffer(selection{n, "#a"})
	if got := a.status.GetText(true); got != "Connected to Network | Ctrl+N connect" {
		t.Fatalf("status %q", got)
	}
	a.message("a note")
	a.selectBuffer(selection{n, "#b"})
	if got := a.status.GetText(true); got != "a note" {
		t.Fatalf("same-network switch must keep the note, got %q", got)
	}
	a.selectBuffer(selection{m, "#c"})
	if got := a.status.GetText(true); got != "disconnected · Other | Ctrl+N connect" {
		t.Fatalf("status %q", got)
	}
	a.selectBuffer(selection{m, "Server"})
	a.selectBuffer(selection{n, "Server"})
	if got := a.status.GetText(true); got != "Connected to Network | Ctrl+N connect" {
		t.Fatalf("status %q", got)
	}
}

func TestTabAfterTopicFillsTheCurrentTopic(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#a").Topic = "Release day"
	a.selectBuffer(selection{n, "#a"})
	a.input.SetText("/topic ")
	a.input.Select(len("/topic "), len("/topic "))
	a.complete()
	if got := a.input.GetText(); got != "/topic Release day" {
		t.Fatalf("input %q", got)
	}
	// A second Tab must leave what is now in the box alone.
	a.complete()
	if got := a.input.GetText(); got != "/topic Release day" {
		t.Fatalf("second Tab changed it to %q", got)
	}

	a.selectBuffer(selection{n, "Server"})
	a.input.SetText("/topic ")
	a.input.Select(len("/topic "), len("/topic "))
	a.complete()
	if got := a.input.GetText(); got != "/topic " {
		t.Fatalf("no channel selected, got %q", got)
	}
}
