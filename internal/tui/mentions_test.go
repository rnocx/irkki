package tui

import (
	"github.com/rivo/tview"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func TestMentionsWindowRespectsToggleAndHighmon(t *testing.T) {
	a, n := workflowFixture(t)
	if !a.mentionsWindowFor() {
		t.Fatal("window should be on by default")
	}
	n.state.Buffer("#go").Add(core.Entry{Text: "<bob> hi me", Highlight: true})
	a.selectBuffer(a.mentionsSelection())
	if got := a.chat.GetText(true); !strings.Contains(got, "[Network / #go] <bob> hi me") {
		t.Fatal("mention missing from window", got)
	}
	if n.state.Buffer("x"); len(n.state.Buffers) > 0 && n.state.Roster.Same(n.state.Buffers[len(n.state.Buffers)-1].Name, mentionsName) {
		t.Fatal("virtual window became a real buffer")
	}
	a.visual.HideMentions = true
	if a.mentionsWindowFor() {
		t.Fatal("toggle ignored")
	}
	a.visual.HideMentions = false
	n.state.Buffer("highmon")
	if a.mentionsWindowFor() {
		t.Fatal("window shown despite a highmon buffer")
	}
}

func TestMentionsUseVisibleRelayNetworkName(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "injected-api"
	n.profile.Name = "Injected"
	n.metadata = map[string]relay.Buffer{}
	n.state.Buffer("injected.s1.#go").Add(core.Entry{Text: "hi irkki", Highlight: true})
	n.metadata["injected.s1.#go"] = relay.Buffer{Local: map[string]string{
		"server": "Libera Chat", "server_id": "s1", "channel": "#go", "type": "channel",
	}}
	a.selectBuffer(a.mentionsSelection())
	if got := a.chat.GetText(true); !strings.Contains(got, "[Injected / Libera Chat / #go]") {
		t.Fatalf("mention used internal network id instead of visible name: %s", got)
	}
}

func TestSwitcherIsABrowsableListWithMentionsFirst(t *testing.T) {
	a, n := workflowFixture(t)
	a.selected = selection{n, "Server"}
	n.state.Buffer("#quiet")
	n.state.Buffer("#busy").Add(core.Entry{Text: "<bob> hi", Highlight: true, Unread: true})
	a.switcher()
	if !a.pages.HasPage("dialog") {
		t.Fatal("switcher did not open")
	}
	list, ok := a.ui.GetFocus().(*tview.List)
	if !ok {
		t.Fatal("switcher is not a list")
	}
	main, secondary := list.GetItemText(0)
	if !strings.Contains(main, "Mentions") || !strings.Contains(secondary, "unread") {
		t.Fatal("mentions should come first", main, secondary)
	}
}
