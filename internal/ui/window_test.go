package ui

import (
	"fyne.io/fyne/v2/test"

	"github.com/rnocx/irkki/internal/irc"
	"testing"
)

func TestWindowScaffold(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := New(a)
	defer w.Close()
	if w.Title() != "Irkki IRC" || w.Content() == nil {
		t.Fatal("missing desktop scaffold")
	}
}
func TestConversationRoutingAndBoundedHistory(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	v := newView(a)
	defer v.w.Close()
	v.nick = "me"
	v.target = "#go"
	v.channels = []string{"Server", "#go"}
	v.event(irc.Event{Message: irc.Message{Prefix: "alice!u@h", Command: "PRIVMSG", Params: []string{"#GO", "hello"}}})
	if len(v.history["#go"]) != 1 || v.history["#go"][0].Author != "alice" || v.history["#go"][0].Text != "hello" {
		t.Fatal("message was not routed to channel")
	}
	v.append("Server", "server only")
	if len(v.history["#go"]) != 1 {
		t.Fatal("server response leaked into channel")
	}
	for i := 0; i < 1100; i++ {
		v.append("#go", "message")
	}
	if len(v.feed.Objects) > 1001 {
		t.Fatal("rendered transcript is unbounded")
	}
	if len(v.history["#go"]) != 1000 {
		t.Fatal("history unbounded")
	}
}

func TestMembersAndCollapsiblePanels(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	v := newView(a)
	defer v.w.Close()
	v.nick = "me"
	v.ready = true
	for _, line := range []string{":me!u@h JOIN #go", ":s 353 me = #go :@alice +bob me", ":s 366 me #go :end"} {
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		v.event(irc.Event{Message: m})
	}
	if v.nickPanel.Visible() || !v.memberButton.Visible() || v.memberButton.Text != "Members · 3" {
		t.Fatal("expected collapsed member panel and channel header count")
	}
	v.memberButton.OnTapped()
	if len(v.members) != 3 || !v.nickPanel.Visible() || v.memberTitle.Text != "Members · 3" {
		t.Fatal("missing member panel")
	}
	v.showNetworks.Action()
	v.showMembers.Action()
	if v.bufferPanel.Visible() || v.nickPanel.Visible() {
		t.Fatal("panels did not collapse")
	}
	if v.showNetworks.Checked || v.showMembers.Checked || v.showMembers.Disabled {
		t.Fatal("menu did not reflect collapsed panels")
	}
	v.showNetworks.Action()
	v.showMembers.Action()
	if !v.bufferPanel.Visible() || !v.nickPanel.Visible() {
		t.Fatal("panels did not reopen")
	}
	v.sidebar.Select(0)
	if v.nickPanel.Visible() || v.showMembers.Checked || !v.showMembers.Disabled {
		t.Fatal("member menu did not reflect server buffer")
	}
	v.sidebar.Select(1)
	if len(v.members) != 3 || !v.nickPanel.Visible() {
		t.Fatal("members lost on buffer switch")
	}
	nickWidth := v.nickWidth
	v.ensureBuffer("alice", false)
	v.selectBuffer("alice")
	if v.nickPanel.Visible() || v.nickDivider.Visible() || v.nicksCollapsed {
		t.Fatal("private chat retained nicklist or changed channel preference")
	}
	v.selectBuffer("#go")
	if !v.nickPanel.Visible() || v.nickWidth != nickWidth {
		t.Fatal("channel nicklist preference or width lost")
	}
	m, _ := irc.Parse(":op KICK #go me :bye")
	v.event(irc.Event{Message: m})
	if len(v.members) != 0 || v.roster.Has("#go") {
		t.Fatal("self kick retained members or enabled composer")
	}
	v.disconnect()
	if len(v.members) != 0 {
		t.Fatal("disconnect retained members")
	}
}
