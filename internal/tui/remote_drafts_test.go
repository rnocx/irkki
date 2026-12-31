package tui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

// draftsBeside shows the Irkki window, which lists the host's networks beside
// this computer's and makes that window their home.
var draftsBeside bool

func draftGuest(t *testing.T, classic bool) (*app, *network) {
	t.Helper()
	a, n := workflowFixture(t)
	a.visual.HideIrkki = !draftsBeside
	a.setClassic(classic)
	n.profile.Backend = "irkki"
	n.status = "connected"
	n.ids, n.remote, n.groups = map[relay.ID]string{}, map[string]relay.ID{}, map[string]relay.Group{}
	return a, n
}

func hostChannel(id uint64, server, name string) relayapi.Buffer {
	return relayapi.Buffer{ID: id, Network: 1, Target: id, Server: server, Name: name, Nick: "me"}
}

func window(t *testing.T, a *app, n *network, epoch string, buffers ...relayapi.Buffer) {
	t.Helper()
	body, err := json.Marshal(relayapi.State{Epoch: epoch, Buffers: buffers})
	if err != nil {
		t.Fatal(err)
	}
	a.irkkiState(n, body)
}

func named(t *testing.T, n *network, server, channel string) string {
	t.Helper()
	for name := range n.remote {
		if n.bufferLabel(name) == channel && n.metadata[name].Local["server"] == server {
			return name
		}
	}
	t.Fatalf("no buffer %s / %s", server, channel)
	return ""
}

func TestGuestDraftSurvivesListenerRestart(t *testing.T) {
	a, n := draftGuest(t, false)
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#c"))
	a.selectBuffer(selection{n, named(t, n, "Libera", "#c")})
	a.input.SetText("other draft")
	a.selectBuffer(selection{n, named(t, n, "Libera", "#go")})
	a.input.SetText("half written")

	window(t, a, n, "two", hostChannel(7, "Libera", "#go"), hostChannel(8, "Libera", "#c"))

	goName := named(t, n, "Libera", "#go")
	if a.selected != (selection{n, goName}) || a.input.GetText() != "half written" {
		t.Fatalf("selected %q input %q", a.selected.name, a.input.GetText())
	}
	if !a.view(a.selected).heldDraft {
		t.Fatal("a draft in a new binding must ask before sending")
	}
	if got := a.view(selection{n, named(t, n, "Libera", "#c")}).Draft; got != "other draft" {
		t.Fatalf("background draft %q", got)
	}
}

func TestGuestDraftWaitsForItsChannel(t *testing.T) {
	a, n := draftGuest(t, false)
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	a.selectBuffer(selection{n, named(t, n, "Libera", "#go")})
	a.input.SetText("half written")

	window(t, a, n, "one")
	if a.selected != a.remoteHome(n) || a.input.GetText() != "" {
		t.Fatalf("selected %q input %q", a.selected.name, a.input.GetText())
	}
	window(t, a, n, "one")
	window(t, a, n, "one", hostChannel(9, "Libera", "#GO"))

	if a.selected == a.remoteHome(n) || a.input.GetText() != "half written" {
		t.Fatalf("selected %q input %q", a.selected.name, a.input.GetText())
	}
}

func TestGuestDraftLeavesABusyUserAlone(t *testing.T) {
	for _, step := range []string{"typed", "moved", "late"} {
		a, n := draftGuest(t, false)
		window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#c"))
		a.selectBuffer(selection{n, named(t, n, "Libera", "#go")})
		a.input.SetText("half written")
		window(t, a, n, "one", hostChannel(2, "Libera", "#c"))
		switch step {
		case "typed":
			a.input.SetText("/join #x")
		case "moved":
			a.selectBuffer(selection{n, named(t, n, "Libera", "#c")})
		case "late":
			for key, d := range n.kept {
				d.at = time.Now().Add(-returnWindow)
				n.kept[key] = d
			}
		}
		before, input := a.selected, a.input.GetText()
		window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#c"))
		if a.selected != before || a.input.GetText() != input {
			t.Fatalf("%s: moved to %q with %q", step, a.selected.name, a.input.GetText())
		}
		if got := a.view(selection{n, named(t, n, "Libera", "#go")}).Draft; got != "half written" {
			t.Fatalf("%s: draft %q", step, got)
		}
	}
}

func TestGuestDraftIsNotPlacedByAmbiguousName(t *testing.T) {
	for _, after := range [][]relayapi.Buffer{
		{hostChannel(5, "Libera", "#go"), hostChannel(6, "Libera", "#go")},
		{hostChannel(5, "Libera", "#go")},
	} {
		a, n := draftGuest(t, false)
		window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#go"))
		a.selectBuffer(selection{n, n.ids[hostChannel(1, "", "").Binding()]})
		a.input.SetText("secret plans")
		window(t, a, n, "two", after...)
		if a.selected != a.remoteHome(n) || a.input.GetText() != "secret plans" {
			t.Fatalf("not parked on Server: %q in %q", a.input.GetText(), a.selected.name)
		}
		for name := range n.remote {
			if got := a.view(selection{n, name}).Draft; got != "" {
				t.Fatalf("placed %q in %q", got, name)
			}
		}
	}
}

func TestGuestLabelsAndDraftAcrossReconnect(t *testing.T) {
	for _, classic := range []bool{true, false} {
		a, n := draftGuest(t, classic)
		window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
		old := named(t, n, "Libera", "#go")
		a.selectBuffer(selection{n, old})
		a.input.SetText("half written")
		if classic {
			n.recovery.Begin(time.Now())
		}
		n.status = "disconnected"
		a.suspendConnectionBuffers(n)
		if got := n.bufferLabel(old); got != "#go" {
			t.Fatalf("classic=%v: label %q while reconnecting", classic, got)
		}
		n.status = "connected"
		a.restoreConnectionBuffers(n)
		window(t, a, n, "two", hostChannel(4, "Libera", "#go"))
		if a.selected != (selection{n, named(t, n, "Libera", "#go")}) || a.input.GetText() != "half written" {
			t.Fatalf("classic=%v: selected %q input %q", classic, a.selected.name, a.input.GetText())
		}
		if len(n.shown) != len(n.metadata) {
			t.Fatalf("classic=%v: %d labels for %d buffers", classic, len(n.shown), len(n.metadata))
		}
	}
}

func TestGuestSaysWhyItCannotSend(t *testing.T) {
	a, n := draftGuest(t, true)
	channel := hostChannel(1, "Libera", "#go")
	channel.Target = 0
	status := relayapi.Buffer{ID: 2, Network: 1, Server: "Libera", Status: true, Topic: "retry in 8s"}
	window(t, a, n, "one", channel, status)
	name := named(t, n, "Libera", "#go")
	if got, want := n.unwritable(name), "Libera is offline on the host (reconnecting) · draft kept"; got != want {
		t.Fatalf("got %q", got)
	}
	status.Topic = ""
	window(t, a, n, "one", channel, status)
	if got := n.unwritable(name); !strings.HasPrefix(got, "Can't send here") {
		t.Fatalf("got %q", got)
	}
}

func TestGuestIgnoreIsHonest(t *testing.T) {
	a, n := draftGuest(t, false)
	if !a.ignoreCommand("/ignore ann") || len(a.visual.IgnoreRules) != 0 {
		t.Fatalf("rules %v", a.visual.IgnoreRules)
	}
	a.visual.IgnoreRules = []string{"bob"}
	a.ignoreCommand("/unignore bob")
	if len(a.visual.IgnoreRules) != 0 {
		t.Fatalf("rules %v", a.visual.IgnoreRules)
	}
	n.profile.Backend = ""
	a.ignoreCommand("/ignore ann")
	if len(a.visual.IgnoreRules) != 1 {
		t.Fatalf("rules %v", a.visual.IgnoreRules)
	}
}

func TestGuestOfflineDraftStillAsks(t *testing.T) {
	a, n := draftGuest(t, true)
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	name := named(t, n, "Libera", "#go")
	a.selectBuffer(selection{n, name})
	a.input.SetText("written offline")
	a.view(a.selected).heldDraft = true
	window(t, a, n, "one")
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	if a.input.GetText() != "written offline" || !a.view(a.selected).heldDraft {
		t.Fatalf("input %q held %v", a.input.GetText(), a.view(a.selected).heldDraft)
	}
}

func TestGuestDraftStaysWithItsOwnNetwork(t *testing.T) {
	a, n := draftGuest(t, false)
	first, second := hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#go")
	second.Network = 2
	window(t, a, n, "one", first)
	a.selectBuffer(selection{n, n.ids[first.Binding()]})
	a.input.SetText("for the first")
	window(t, a, n, "one")
	window(t, a, n, "one", second)
	if a.input.GetText() != "" || a.view(selection{n, n.ids[second.Binding()]}).Draft != "" {
		t.Fatalf("draft followed to another network: %q", a.input.GetText())
	}
	a.selectBuffer(selection{n, n.ids[second.Binding()]})
	a.input.SetText("for the second")
	window(t, a, n, "one", first)
	if got := a.view(selection{n, n.ids[first.Binding()]}).Draft; got != "for the first" {
		t.Fatalf("first draft %q", got)
	}
	window(t, a, n, "one", first, second)
	if got := a.view(selection{n, n.ids[second.Binding()]}).Draft; got != "for the second" {
		t.Fatalf("second draft %q", got)
	}
}

func TestGuestRestoredCommandNeedsASecondEnter(t *testing.T) {
	a, n := draftGuest(t, false)
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	a.selectBuffer(selection{n, named(t, n, "Libera", "#go")})
	a.input.SetText("/msg NickServ identify pw")
	window(t, a, n, "two", hostChannel(2, "Libera", "#go"))
	if !a.holdOfflineDraft(a.input.GetText()) {
		t.Fatal("ran on the first Enter")
	}
	if a.holdOfflineDraft(a.input.GetText()) {
		t.Fatal("never runs")
	}
}

func TestGuestIsNotTakenBackToAChannelItLeft(t *testing.T) {
	a, n := draftGuest(t, false)
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	a.selectBuffer(selection{n, named(t, n, "Libera", "#go")})
	a.noteLeaving("/part")
	window(t, a, n, "one")
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	if a.selected != a.remoteHome(n) {
		t.Fatalf("moved to %q", a.selected.name)
	}
}

func TestGuestDropsAnAmbiguousCommand(t *testing.T) {
	a, n := draftGuest(t, false)
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#go"))
	a.selectBuffer(selection{n, n.ids[hostChannel(1, "", "").Binding()]})
	a.input.SetText("/msg NickServ identify pw")
	window(t, a, n, "two", hostChannel(5, "Libera", "#go"))
	if a.input.GetText() != "" || a.view(selection{n, "Server"}).Draft != "" || len(n.kept) != 0 {
		t.Fatalf("command kept: %q %v", a.input.GetText(), n.kept)
	}
}

func TestGuestRestoredCommandStaysGuardedAfterAFlap(t *testing.T) {
	a, n := draftGuest(t, false)
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	a.selectBuffer(selection{n, named(t, n, "Libera", "#go")})
	a.input.SetText("/msg NickServ identify pw")
	window(t, a, n, "two", hostChannel(2, "Libera", "#go"))
	window(t, a, n, "two")
	window(t, a, n, "two", hostChannel(2, "Libera", "#go"))
	if !a.holdOfflineDraft(a.input.GetText()) {
		t.Fatal("ran on the first Enter")
	}
}

func TestGuestSplitSurvivesRestart(t *testing.T) {
	for _, classic := range []bool{true, false} {
		a, n := draftGuest(t, classic)
		window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#c"))
		a.selectBuffer(selection{n, named(t, n, "Libera", "#go")})
		a.splitSelection = selection{n, named(t, n, "Libera", "#c")}
		window(t, a, n, "two", hostChannel(3, "Libera", "#go"), hostChannel(4, "Libera", "#c"))
		if a.selected.name != named(t, n, "Libera", "#go") || a.splitSelection.name != named(t, n, "Libera", "#c") {
			t.Fatalf("classic=%v: %q split %q", classic, a.selected.name, a.splitSelection.name)
		}
	}
}

func TestGuestDraftsBesideLocalNetworks(t *testing.T) {
	draftsBeside = true
	t.Cleanup(func() { draftsBeside = false })
	for name, test := range map[string]func(*testing.T){
		"restart": TestGuestDraftSurvivesListenerRestart, "waits": TestGuestDraftWaitsForItsChannel,
		"busy": TestGuestDraftLeavesABusyUserAlone, "ambiguous": TestGuestDraftIsNotPlacedByAmbiguousName,
		"reconnect": TestGuestLabelsAndDraftAcrossReconnect, "cannot send": TestGuestSaysWhyItCannotSend,
		"offline": TestGuestOfflineDraftStillAsks, "own network": TestGuestDraftStaysWithItsOwnNetwork,
		"command": TestGuestRestoredCommandNeedsASecondEnter, "left": TestGuestIsNotTakenBackToAChannelItLeft,
		"ambiguous command": TestGuestDropsAnAmbiguousCommand, "flap": TestGuestRestoredCommandStaysGuardedAfterAFlap,
		"split": TestGuestSplitSurvivesRestart,
	} {
		t.Run(name, test)
	}
}
