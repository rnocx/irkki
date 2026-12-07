package tui

import (
	"encoding/json"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"strings"
	"testing"
	"time"
)

func TestComposerMidLineCyclingPreservesSuffixAndUnicode(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "alice"}, {Nick: "alina"}})
	n.state.Buffer("#go")
	a.selectBuffer(selection{n, "#go"})
	a.input.setCompletion("hi 👋 al please", 7)
	a.complete()
	if got := a.input.GetText(); got != "hi 👋 alice please" {
		t.Fatal(got)
	}
	a.complete()
	if got := a.input.GetText(); got != "hi 👋 alina please" {
		t.Fatal(got)
	}
	a.completeDirection(true)
	if got := a.input.GetText(); got != "hi 👋 alice please" {
		t.Fatal(got)
	}
	a.input.setCompletion(":peng", 5)
	a.complete()
	if got := a.input.GetText(); got != "🐧 " {
		t.Fatal(got)
	}
	// Native cursor edits and bracketed paste must still operate on the composer.
	a.input.InputHandler()(tcell.NewEventKey(tcell.KeyLeft, 0, 0), func(tview.Primitive) {})
}

type completionRequest struct {
	Path string
	Body any
}
type completionSession struct {
	requests chan completionRequest
	replies  chan relay.Response
}

func (s *completionSession) Close() error                 { return nil }
func (s *completionSession) Run(chan<- relay.Event)       {}
func (s *completionSession) Input(relay.ID, string) error { return nil }
func (s *completionSession) Read(relay.ID) error          { return nil }
func (s *completionSession) Fetch(relay.ID, int) (relay.Response, error) {
	return relay.Response{}, nil
}
func (s *completionSession) Request(path string, body any) (relay.Response, error) {
	s.requests <- completionRequest{path, body}
	return <-s.replies, nil
}
func TestRemoteCompletionIsScopedAndDiscardsEditedDraft(t *testing.T) {
	a, n := workflowFixture(t)
	s := &completionSession{requests: make(chan completionRequest, 2), replies: make(chan relay.Response, 2)}
	n.profile.Backend = "weechat"
	n.relay = s
	n.status = "connected"
	n.remote = map[string]relay.ID{"#go": 7}
	n.state.Buffer("#go")
	a.selected = selection{n, "#go"}
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() { a.input.setCompletion("/set wee after", 8); a.complete() })
	var request completionRequest
	select {
	case request = <-s.requests:
	case <-time.After(3 * time.Second):
		t.Fatal("completion request not sent")
	}
	if request.Path != "POST /api/completion" {
		t.Fatal(request.Path)
	}
	body := request.Body.(map[string]any)
	if body["buffer_id"] != relay.ID(7) || body["position"] != 8 {
		t.Fatal(body)
	}
	raw, _ := json.Marshal(map[string]any{"position_replace": 5, "add_space": true, "list": []string{"weechat.color.chat", "weechat.color.nick"}})
	s.replies <- relay.Response{Code: 200, Body: raw}
	waitSim(t, a, func() bool { return a.input.GetText() == "/set weechat.color.chat after" })
	a.ui.QueueUpdateDraw(func() { a.complete() })
	waitSim(t, a, func() bool { return a.input.GetText() == "/set weechat.color.nick after" })
	a.ui.QueueUpdateDraw(func() { a.input.setCompletion("/set wee", 8); a.complete(); a.input.SetText("new draft") })
	select {
	case <-s.requests:
	case <-time.After(3 * time.Second):
		t.Fatal("second completion request not sent")
	}
	s.replies <- relay.Response{Code: 200, Body: raw}
	waitSim(t, a, func() bool { return !a.completionBusy })
	a.ui.QueueUpdateDraw(func() {
		if a.input.GetText() != "new draft" {
			t.Error("late reply overwrote draft")
		}
	})
}
func TestCustomShortcutReplacesDefaultWithoutStealingTyping(t *testing.T) {
	a, _ := workflowFixture(t)
	a.keys["buffers"] = []string{"Alt+K"}
	if err := a.keys.Validate(true); err != nil {
		t.Fatal(err)
	}
	capture := a.ui.GetInputCapture()
	before := a.showBuffers
	capture(tcell.NewEventKey(tcell.KeyCtrlB, 0, 0))
	if a.showBuffers != before {
		t.Fatal("old shortcut still active")
	}
	capture(tcell.NewEventKey(tcell.KeyRune, 'k', tcell.ModAlt))
	if a.showBuffers == before {
		t.Fatal("custom shortcut inactive")
	}
	capture(tcell.NewEventKey(tcell.KeyRune, 'k', 0))
	if a.showBuffers == before {
		t.Fatal("plain text activated shortcut")
	}
}

func TestNicknameActionsDefaultsToUserInformation(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "alice"}})
	a.selected = selection{n, "#go"}
	a.nickActions()
	form := a.frontForm()
	choice := form.GetFormItemByLabel("Action ").(*tview.DropDown)
	_, action := choice.GetCurrentOption()
	if action != "User info" {
		t.Fatal("unexpected default action", action)
	}
	pressButton(form, "Run")
	if a.frontForm().GetFormItemByLabel("User ") == nil {
		t.Fatal("default action did not open user information")
	}
}

func TestNicknameActionsGroupCTCPAndModerationAndKeepMessageAndWhoisApart(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "alice"}})
	a.selected = selection{n, "#go"}
	a.nickActions()
	form := a.frontForm()
	options := func(label string) []string {
		d := form.GetFormItemByLabel(label).(*tview.DropDown)
		out := []string{}
		for i := 0; i < d.GetOptionCount(); i++ {
			d.SetCurrentOption(i)
			_, text := d.GetCurrentOption()
			out = append(out, text)
		}
		return out
	}
	if got := strings.Join(options("Action "), ","); got != "Message,Whois,User info,CTCP,Moderation" {
		t.Fatalf("actions = %s", got)
	}
	action := form.GetFormItemByLabel("Action ").(*tview.DropDown)
	action.SetCurrentOption(4)
	if got := strings.Join(options("Command "), ","); got != "Op,Deop,Voice,Devoice,Kick,Ban,Kick + ban,Unban" {
		t.Errorf("moderation commands = %s", got)
	}
	action.SetCurrentOption(3)
	if got := strings.Join(options("Command "), ","); got != "Version,Ping,Time" {
		t.Errorf("CTCP commands = %s", got)
	}
	action.SetCurrentOption(1)
	if got := strings.Join(options("Command "), ","); got != "-" {
		t.Errorf("Whois has no sub-commands: %s", got)
	}
	// Outside a channel there is nothing to moderate.
	a.dismiss()
	n.state.Buffer("bob")
	n.state.Roster.ReplaceMembers("bob", []irc.Member{{Nick: "bob"}})
	a.selected = selection{n, "bob"}
	a.nickActions()
	form = a.frontForm()
	if got := strings.Join(options("Action "), ","); strings.Contains(got, "Moderation") {
		t.Errorf("a private chat offers moderation: %s", got)
	}
}

func TestNicknameActionsBanOffersFiveMaskStyles(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "alice"}})
	a.selected = selection{n, "#go"}
	a.nickActions()
	form := a.frontForm()
	form.GetFormItemByLabel("Action ").(*tview.DropDown).SetCurrentOption(4)
	command := form.GetFormItemByLabel("Command ").(*tview.DropDown)
	mask := form.GetFormItemByLabel("Mask ").(*tview.DropDown)
	if _, text := mask.GetCurrentOption(); text != "-" {
		t.Errorf("Op needs no mask, got %q", text)
	}
	command.SetCurrentOption(6)
	if got := mask.GetOptionCount(); got != 5 {
		t.Errorf("Kick + ban offers %d mask styles, want 5", got)
	}
	command.SetCurrentOption(0)
	if got := mask.GetOptionCount(); got != 1 {
		t.Errorf("Op should drop the mask styles again, got %d", got)
	}
}

func TestBareTopicShowsTheTopicLocallyWithoutSendingAnything(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go").Topic = "Go talk"
	a.selected = selection{n, "#go"}
	a.send("/topic")
	entries := n.state.Buffer("#go").Entries
	if len(entries) == 0 || !strings.Contains(entries[len(entries)-1].Text, "Topic for #go: Go talk") {
		t.Fatalf("entries = %+v", entries)
	}
	n.state.Buffer("#quiet")
	a.selected = selection{n, "#quiet"}
	a.send("/topic")
	entries = n.state.Buffer("#quiet").Entries
	if len(entries) == 0 || !strings.Contains(entries[len(entries)-1].Text, "No topic set for #quiet") {
		t.Fatalf("entries = %+v", entries)
	}
	// A relay buffer keeps its topic in the title.
	n.metadata = map[string]relay.Buffer{"#relay": {Title: "From the relay"}}
	n.state.Buffer("#relay")
	a.selected = selection{n, "#relay"}
	a.send("/topic")
	entries = n.state.Buffer("#relay").Entries
	if len(entries) == 0 || !strings.Contains(entries[len(entries)-1].Text, "From the relay") {
		t.Fatalf("relay entries = %+v", entries)
	}
}

func TestTopicAnswerFromTheServerIsEchoedOnlyWhenAsked(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	a.selected = selection{n, "#go"}
	reply := func(topic string) irc.Message {
		m, err := irc.Parse(":srv 332 me #go :" + topic)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	// A topic that arrives on join is not an answer to anything.
	a.answerTopicQuery(n, reply("on join"))
	if len(n.state.Buffer("#go").Entries) != 0 {
		t.Fatal("an unrequested topic was echoed")
	}
	n.topicAsked = map[string]time.Time{n.state.Roster.Fold("#go"): time.Now()}
	n.state.Apply(reply("fresh topic"))
	a.answerTopicQuery(n, reply("fresh topic"))
	entries := n.state.Buffer("#go").Entries
	if len(entries) != 1 || !strings.Contains(entries[0].Text, "Topic for #go: fresh topic") {
		t.Fatalf("entries = %+v", entries)
	}
	if len(n.topicAsked) != 0 {
		t.Error("the request should be settled")
	}
	a.answerTopicQuery(n, reply("again"))
	if len(n.state.Buffer("#go").Entries) != 1 {
		t.Error("a second reply was echoed")
	}
}

func TestMentionsRaiseAnAlertOnlyWhenEnabled(t *testing.T) {
	a, n := workflowFixture(t)
	var got []string
	n.state.OnAlert = func(buffer string, e core.Entry) { got = append(got, buffer+"|"+e.Text) }
	b := n.state.Buffer("#go")
	b.Add(core.Entry{Text: "<bob> hey me", Unread: true, Highlight: true, Live: true})
	b.Add(core.Entry{Text: "<bob> chatter", Unread: true, Live: true})
	b.Add(core.Entry{Text: "<bob> old me", Unread: false, Highlight: true})
	if len(got) != 1 || got[0] != "#go|<bob> hey me" {
		t.Fatalf("hook calls = %v", got)
	}
	// alert itself: off does nothing, and a burst is rate limited.
	calls := 0
	a.visual.Notify = "off"
	a.alert(n, "#go", core.Entry{Text: "x"})
	if !n.lastAlert.IsZero() {
		t.Fatal("alerted while off")
	}
	a.visual.Notify = "bell"
	_ = calls
	a.alert(n, "#go", core.Entry{Text: "x"})
	first := n.lastAlert
	a.alert(n, "#go", core.Entry{Text: "y"})
	if first.IsZero() || !n.lastAlert.Equal(first) {
		t.Fatal("second alert inside the gap was not dropped")
	}
}

func TestNotifyCommandSetsMode(t *testing.T) {
	a, _ := workflowFixture(t)
	if !a.notifyCommand("/notify terminal") || a.visual.Notify != "terminal" {
		t.Fatalf("mode = %q", a.visual.Notify)
	}
	if !a.notifyCommand("/notify off") || a.visual.Notify != "off" {
		t.Fatalf("mode = %q", a.visual.Notify)
	}
	if a.notifyCommand("/notifyx") {
		t.Fatal("matched a different command")
	}
}

func TestIgnoreHidesMessagesAndScriptsCanEditTheList(t *testing.T) {
	a, n := workflowFixture(t)
	if !a.ignoreCommand("/ignore Troll") || !a.ignoreCommand("/ignore *!*@bad.example") {
		t.Fatal("command not handled")
	}
	if a.editIgnore("a b", false) == "" {
		t.Error("accepted a rule with a space")
	}
	say := func(prefix, text string) {
		m, err := irc.Parse(":" + prefix + " PRIVMSG #go :" + text)
		if err != nil {
			t.Fatal(err)
		}
		a.ircMessage(n, m)
	}
	say("troll!u@h", "buy now")
	say("bob!u@bad.example", "also spam")
	say("friend!u@h", "hello")
	var texts []string
	for _, e := range n.state.Buffer("#go").Entries {
		texts = append(texts, e.Text)
	}
	if len(texts) != 1 || !strings.Contains(texts[0], "hello") {
		t.Fatalf("entries = %v", texts)
	}
	if msg := a.editIgnore("Troll", true); msg != "" {
		t.Fatal(msg)
	}
	if len(a.visual.IgnoreRules) != 1 {
		t.Fatalf("rules = %v", a.visual.IgnoreRules)
	}
	if a.ignoreCommand("/ignoreall") {
		t.Fatal("matched a different command")
	}
}

func TestMuteAndHideEventsPerBuffer(t *testing.T) {
	a, n := workflowFixture(t)
	a.persist = false
	n.state.Buffer("#go")
	n.state.Buffer("#other")
	a.selected = selection{n, "#go"}
	b := n.state.Buffer("#go")
	b.Add(core.Entry{Text: "<bob> hi me", Unread: true, Highlight: true, Live: true})
	b.Add(core.Entry{Text: "<bob> chatter", Unread: true, Live: true})
	a.selected = selection{n, "#other"}
	if u, h := a.badgeCounts(n, b); u != 2 || h != 1 {
		t.Fatalf("unmuted counts = %d,%d", u, h)
	}
	if !a.bufferFlagCommand("/mute") || !n.profile.BufferFlag(n.state.Roster, "#other", core.FlagMute) {
		// /mute acts on the buffer on screen, which is #other here
		t.Fatal("mute did not apply to the selected buffer")
	}
	a.setBufferFlag(n, "#go", core.FlagMute, true)
	if u, h := a.badgeCounts(n, b); u != 1 || h != 1 {
		t.Fatalf("muted counts = %d,%d: only the mention should count", u, h)
	}
	alerts := 0
	n.state.OnAlert = func(string, core.Entry) { alerts++ }
	a.visual.Notify = "bell"
	a.alert(n, "#go", core.Entry{Text: "x"})
	if !n.lastAlert.IsZero() || alerts != 0 {
		t.Fatal("alerted for a muted buffer")
	}
	a.selected = selection{n, "#go"}
	a.bufferFlagCommand("/mute off")
	if n.profile.BufferFlag(n.state.Roster, "#GO", core.FlagMute) {
		t.Fatal("mute not cleared")
	}
	if a.eventsHidden(a.selected) {
		t.Fatal("events hidden by default")
	}
	a.bufferFlagCommand("/hideevents")
	if !a.eventsHidden(a.selected) || a.eventsHidden(selection{n, "#other"}) {
		t.Fatal("hide events should apply to this buffer only")
	}
	a.bufferFlagCommand("/hideevents maybe")
	if !a.eventsHidden(a.selected) {
		t.Fatal("a bad argument changed the setting")
	}
	a.selected = selection{n, "Server"}
	if !a.bufferFlagCommand("/mute") || n.profile.BufferFlag(n.state.Roster, "Server", core.FlagMute) {
		t.Fatal("Server must not be mutable")
	}
}

func TestNickStyleModesAndMutedMarkerInTheTerminal(t *testing.T) {
	a, n := workflowFixture(t)
	a.persist = false
	n.state.Buffer("#go")
	a.visual.ColorChat = false
	if got := a.chatText("<alex> hi"); !strings.Contains(got, "<alex> hi") {
		t.Fatalf("default changed: %q", got)
	}
	n.state.Roster.Apply(irc.Message{Command: "005", Params: []string{"me", "PREFIX=(qaohv)~&@%+"}}, "me")
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "alex", Prefix: "@"}})
	a.nickCtx = selection{n, "#go"}
	a.visual.ShowModes = true
	if got := a.chatText("<alex> hi"); !strings.Contains(got, "<@alex> hi") {
		t.Fatalf("modes: %q", got)
	}
	a.visual.NickPrefix, a.visual.NickSuffix = "[", "]"
	if got := a.nickFull("alex", false); got != "[@alex]" {
		t.Fatalf("styled: %q", got)
	}
	n.profile.SetBufferFlag(n.state.Roster, "#go", core.FlagMute, true)
	node := a.bufferNode(n, n.state.Buffer("#go"))
	if !strings.Contains(node.GetText(), "muted") {
		t.Fatalf("label %q", node.GetText())
	}
}
