package tui

// A channel closed on a relay comes back when it is joined again.

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func TestRelayJoinReopensAClosedChannel(t *testing.T) {
	a, _ := scriptFixture(t, nil)
	sent := make(chan string, 4)
	n := &network{profile: core.Profile{ID: "r", Name: "Relay", Backend: "injected-api"}, state: core.NewState("me"),
		status: "connected", relay: &targetSession{lines: sent}, ids: map[relay.ID]string{}, remote: map[string]relay.ID{},
		closed: core.ClosedBuffers{}, groups: map[string]relay.Group{}}
	a.networks = append(a.networks, n)
	buffer := func(id relay.ID, name, channel, kind string, extra ...string) relay.Buffer {
		local := map[string]string{"server": "libera", "channel": channel, "type": kind}
		if len(extra) > 0 {
			local[extra[0]] = "1"
		}
		return relay.Buffer{ID: id, Name: name, Local: local}
	}
	status := buffer(1, "injected.1.@status", "@status", "server")
	blcknd := buffer(2, "injected.1.#blcknd", "#blcknd", "channel")
	a.relayBuffer(n, status)
	closeIt := func() {
		n.closed = n.closed.Close(n.state.Roster, blcknd.Name)
		a.relayBuffer(n, blcknd)
	}
	isClosed := func() bool { return n.closed.Has(n.state.Roster, blcknd.Name) }
	wait := func() {
		t.Helper()
		select {
		case <-sent:
		case <-time.After(2 * time.Second):
			t.Fatal("nothing was sent")
		}
	}

	closeIt()
	a.selected = selection{n, status.Name}
	a.dispatch("/join #BLCKND")
	if isClosed() {
		t.Error("/join left the channel closed")
	}
	wait()

	closeIt()
	scriptHost{a}.Join("Relay", "#blcknd", "")
	for len(a.scriptUI) > 0 {
		(<-a.scriptUI)()
	}
	if isClosed() {
		t.Error("a script's join left the channel closed")
	}
	wait()

	event := func(b relay.Buffer, name string) relay.Response {
		body, _ := json.Marshal(b)
		return relay.Response{Type: "buffer", Event: name, BufferID: b.ID, Body: body}
	}
	closeIt()
	a.relayEvent(n, event(buffer(2, blcknd.Name, "#blcknd", "channel", "joined"), "nicklist_updated"))
	if isClosed() {
		t.Error("our own join left the channel closed")
	}
	closeIt()
	a.relayEvent(n, event(buffer(2, blcknd.Name, "#blcknd", "channel", "left"), "buffer_closed"))
	if isClosed() {
		t.Error("leaving for good kept the closed mark")
	}
}

// heldSession answers Input only once release is closed, so that the event for
// a part can be delivered first.
type heldSession struct {
	targetSession
	release chan struct{}
}

func (s *heldSession) Input(relay.ID, string) error { <-s.release; return nil }

func TestRelayLeaveConfirmedBeforeTheCloseKeepsNoMark(t *testing.T) {
	a, n := workflowFixture(t)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(110, 32)
	a.ui.SetScreen(screen)
	s := &heldSession{release: make(chan struct{})}
	n.profile.Backend, n.relay, n.status = "injected-api", s, "connected"
	n.ids, n.remote, n.groups = map[relay.ID]string{}, map[string]relay.ID{}, map[string]relay.Group{}
	channel := relay.Buffer{ID: 2, Name: "injected.1.#blcknd", Local: map[string]string{"server": "libera", "channel": "#blcknd", "type": "channel"}}
	a.relayBuffer(n, channel)
	a.selected = selection{n, channel.Name}
	go a.ui.Run()
	defer a.ui.Stop()
	a.ui.QueueUpdate(a.closeBuffer)
	a.ui.QueueUpdate(func() {
		left := channel
		left.Local = map[string]string{"server": "libera", "channel": "#blcknd", "type": "channel", "left": "1"}
		body, _ := json.Marshal(left)
		a.relayEvent(n, relay.Response{Type: "buffer", Event: "buffer_closed", BufferID: left.ID, Body: body})
		a.selected = selection{n, channel.Name} // remove() moves it when it runs
	})
	close(s.release)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var done, marked bool
		a.ui.QueueUpdate(func() {
			done = a.selected.name == "Server"
			marked = n.closed.Has(n.state.Roster, channel.Name)
		})
		if done {
			if marked {
				t.Fatal("the channel was marked closed after the server confirmed the leave")
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the close never finished")
		}
	}
}
