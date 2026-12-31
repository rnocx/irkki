//go:build !noweb

package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

type closer struct {
	inputLog
	can  bool
	sent chan string
}

func (c *closer) Supports(string) bool { return c.can }
func (c *closer) Input(_ relay.ID, text string) error {
	c.sent <- text
	return nil
}

func TestHostCloseKeepsTheUsersPlace(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "weechat"
	const gone, here = "irc.net.#go", "irc.net.#c"
	for _, name := range []string{gone, here} {
		n.state.Buffer(name)
	}
	a.selectBuffer(selection{n, gone})
	a.input.SetText("half written")
	a.selectBuffer(selection{n, here})
	a.input.SetText("typing now")

	done := false
	a.closeConversation(n, gone, false, func(err error) { done = err == nil })

	if !done || !n.closed.Has(n.state.Roster, gone) {
		t.Fatal("not closed", done, n.closed)
	}
	if a.selected != (selection{n, here}) || a.input.GetText() != "typing now" {
		t.Fatalf("moved to %q with %q", a.selected.name, a.input.GetText())
	}
	if got := a.view(selection{n, gone}).Draft; got != "half written" {
		t.Fatalf("draft %q", got)
	}
}

func TestGuestCloseAsksTheHost(t *testing.T) {
	a, n := draftGuest(t, false)
	c := &closer{sent: make(chan string, 2), can: true}
	n.relay = c
	status := hostChannel(9, "Libera", "")
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"), status)
	name := named(t, n, "Libera", "#go")
	a.selectBuffer(selection{n, name})

	a.closeBuffer()

	if got := <-c.sent; got != "/close" {
		t.Fatalf("sent %q", got)
	}
	// Only the host's next window drops it.
	if _, ok := n.remote[name]; !ok || n.profile.Backend != "irkki" {
		t.Fatal("removed before the host agreed")
	}
	if n.closed.Has(n.state.Roster, name) || n.closed.Has(n.state.Roster, "#go") {
		t.Fatal("the guest marked it closed itself", core.ClosedBuffers(n.closed))
	}

	c.can = false
	a.closeBuffer()
	select {
	case got := <-c.sent:
		t.Fatal("sent to a host that can't close", got)
	default:
	}
}

func TestGuestCloseLeavesDialogsAndSplitAlone(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "weechat"
	const gone, here = "irc.net.#go", "irc.net.#c"
	for _, name := range []string{gone, here} {
		n.state.Buffer(name)
	}
	a.selectBuffer(selection{n, gone})
	a.input.SetText("half written")
	a.splitSelection = selection{n, here}
	form := tview.NewForm().AddInputField("Name", "", 0, nil, nil)
	a.modal("Dialog", form)
	focus := a.ui.GetFocus()

	a.closeConversation(n, gone, true, func(error) {})

	if a.ui.GetFocus() != focus {
		t.Fatal("a guest moved the host's focus")
	}
	if a.selected.name == gone || a.view(selection{n, gone}).Draft != "half written" || a.input.GetText() != "" {
		t.Fatal(a.selected.name, a.input.GetText())
	}
}

// A WeeChat host keeps the buffer's binding, which is what /join reopens by.
func TestJoinReopensAClosedWeeChatChannel(t *testing.T) {
	a, n := workflowFixture(t)
	r := &webRelay{allowed: true, sent: make(chan string, 10)}
	n.profile.Backend, n.relay, n.status = "weechat", r, "connected"
	n.remote, n.ids = map[string]relay.ID{}, map[relay.ID]string{}
	for i, channel := range []string{"#go", "#two"} {
		name, id := "irc.network."+channel, relay.ID(8+i)
		n.remote[name], n.ids[id] = id, name
		n.rememberMetadata(relay.Buffer{Name: name, ID: id, Local: map[string]string{"type": "channel", "plugin": "irc", "server": "network", "nick": "me", "channel": channel}})
		n.state.Buffer(name)
		n.state.Roster.ReplaceMembers(name, []irc.Member{{Nick: "me"}})
	}
	const gone = "irc.network.#go"
	done := false
	a.closeConversation(n, gone, true, func(err error) { done = err == nil })
	if !done || !n.closed.Has(n.state.Roster, gone) {
		t.Fatal("not closed")
	}
	a.reopenRelayChannels(n, "irc.network.#two", "#go")
	if n.closed.Has(n.state.Roster, gone) || n.remote[gone] != 8 {
		t.Fatal("still closed", n.closed, n.remote)
	}
}

func TestPrivateMessageReopensAClosedWeeChatChat(t *testing.T) {
	a, n := workflowFixture(t)
	r := &webRelay{allowed: true, sent: make(chan string, 10)}
	n.profile.Backend, n.relay, n.status = "weechat", r, "connected"
	const name, id = "irc.network.ann", relay.ID(8)
	n.remote, n.ids = map[string]relay.ID{name: id}, map[relay.ID]string{id: name}
	n.rememberMetadata(relay.Buffer{Name: name, ID: id, Local: map[string]string{"type": "private", "plugin": "irc", "server": "network", "nick": "me", "channel": "ann"}})
	n.state.Buffer(name)
	a.closeConversation(n, name, true, func(error) {})
	line := func(event string, tags ...string) {
		body, err := json.Marshal(relay.Line{Displayed: true, Prefix: "ann", Message: "hello", Tags: tags})
		if err != nil {
			t.Fatal(err)
		}
		a.relayEvent(n, relay.Response{Type: "line", Event: event, BufferID: id, Body: body})
	}

	// Our own lines and lines that raise no private notification leave it closed.
	line("buffer_line_added", "irc_privmsg", "self_msg", "notify_private")
	line("buffer_line_added", "irc_privmsg", "notify_none")
	if !n.closed.Has(n.state.Roster, name) {
		t.Fatal("reopened by the wrong line")
	}
	line("buffer_line_added", "irc_privmsg", "notify_private", "nick_ann")
	if n.closed.Has(n.state.Roster, name) {
		t.Fatal("still closed")
	}
	b := n.state.Buffer(name)
	if len(b.Entries) == 0 || !strings.Contains(b.Entries[len(b.Entries)-1].Text, "hello") {
		t.Fatal("message lost", b.Entries)
	}
}
