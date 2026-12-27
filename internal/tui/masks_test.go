package tui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/relay"
)

func TestMasksTerminal(t *testing.T) {
	a, n := workflowFixture(t)
	stub := inputRelay{sent: make(chan string, 8)}
	n.profile.Backend = "injected-api"
	n.status, n.relay = "connected", stub
	n.ids = map[relay.ID]string{1: "one", 2: "two", 3: "one.#go"}
	n.remote = map[string]relay.ID{"one.#go": 3}
	for id, name := range n.ids {
		server, kind := "first", "server"
		if id == 2 {
			server = "second"
		}
		if id == 3 {
			kind = "channel"
		}
		n.rememberMetadata(relay.Buffer{Name: name, ID: id, Local: map[string]string{"server_id": server, "type": kind, "channel": "#go"}})
	}
	a.selected = selection{n, "one.#go"}
	a.send("/masks")
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-stub.sent:
			if got != want {
				t.Fatal(got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("missing", want)
		}
	}
	expect("/mode #go +b")
	line := func(id relay.ID, num, text string) {
		body, _ := json.Marshal(relay.Line{Message: num + " #go " + text, Tags: []string{"irc_" + num}})
		a.relayEvent(n, relay.Response{Type: "line", BufferID: id, Body: body, Event: "buffer_line_added"})
	}
	line(2, "368", "end")
	if !n.masks.Loading {
		t.Fatal("other network terminated list")
	}
	line(1, "367", "*!*@bad op 1700000000")
	line(1, "368", "end")
	f := a.frontForm()
	f.GetFormItemByLabel("Entries ").(*tview.DropDown).SetCurrentOption(1)
	pressButton(f, "Remove")
	expect("/mode #go -b *!*@bad")
	expect("/mode #go +b")
	pressButton(f, "Close")
}

func TestInjectedTerminalDetailsScopedToServer(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "injected-api"
	n.ids = map[relay.ID]string{1: "one", 2: "two", 3: "one.#go", 4: "two.#go"}
	for id, name := range n.ids {
		server, kind := "first", "server"
		if id%2 == 0 {
			server = "second"
		}
		if id > 2 {
			kind = "channel"
		}
		n.rememberMetadata(relay.Buffer{Name: name, ID: id, Local: map[string]string{"server_id": server, "server": server, "type": kind, "channel": "#go"}})
	}
	a.relayEvent(n, relay.Response{Type: "injected-error", BufferID: 1, Body: json.RawMessage(`{"Target":"#go","Message":"denied"}`)})
	if !strings.Contains(a.statusBase, "denied") || len(n.state.Buffer("one.#go").Entries) != 1 || len(n.state.Buffer("two.#go").Entries) != 0 {
		t.Fatal("misrouted error", a.statusBase)
	}
	a.relayEvent(n, relay.Response{Type: "injected-whois", BufferID: 2, Body: json.RawMessage(`{"Nick":"bob","Info":{"RealName":"Bob"}}`)})
	if n.whois["second"] == nil || n.whois["first"] != nil {
		t.Fatal("misrouted WHOIS")
	}
	if info, ok := n.whois["second"].Info("bob"); !ok || info.RealName != "Bob" {
		t.Fatal(info)
	}
}
