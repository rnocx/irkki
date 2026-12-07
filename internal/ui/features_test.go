package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/irc"
	"reflect"
	"strings"
	"testing"
)

func featureView(t *testing.T) *view {
	t.Helper()
	a := test.NewApp()
	v := newView(a)
	v.w.Show()
	v.nick = "alex"
	v.ready = true
	v.ensureBuffer("#go", false)
	v.ensureBuffer("#design", false)
	t.Cleanup(func() { v.w.Close(); a.Quit() })
	return v
}
func serverLine(t *testing.T, v *view, s string) {
	t.Helper()
	m, e := irc.Parse(s)
	if e != nil {
		t.Fatal(e)
	}
	v.event(irc.Event{Message: m})
}
func TestUnreadMentionsAndPrivateMessages(t *testing.T) {
	v := featureView(t)
	v.highlightWords = []string{"release"}
	serverLine(t, v, ":mira PRIVMSG #go :alex: the release is ready")
	serverLine(t, v, ":jonas PRIVMSG #go :alexander is here")
	if v.counts.Unread("#go") != 2 || v.counts.Highlights("#go") != 1 || len(v.mentions) != 1 {
		t.Fatalf("unread=%v highlights=%v mentions=%v", v.counts.Unread("#go"), v.counts.Highlights("#go"), v.mentions)
	}
	original := v.target
	serverLine(t, v, ":mira PRIVMSG alex :hello privately")
	if v.target != original || v.counts.Unread("mira") != 1 {
		t.Fatal("private message stole focus or was not counted")
	}
	v.jumpBuffer("#go")
	if v.counts.Unread("#go") != 0 || v.divider == 0 || v.lastRead["#go"] == 0 {
		t.Fatal("opening buffer did not place divider and mark read")
	}
	ref := v.mentions[0]
	line, ok := v.findLine(ref)
	if !ok || line.Author != "mira" || !line.Highlight {
		t.Fatal("mention source lost")
	}
}
func TestDraftsAndInputHistory(t *testing.T) {
	v := featureView(t)
	v.input.Enable()
	v.input.setTextAtEnd("server draft")
	v.jumpBuffer("#go")
	v.input.setTextAtEnd("channel draft")
	v.jumpBuffer("Server")
	if v.input.Text != "server draft" {
		t.Fatal("server draft lost")
	}
	v.jumpBuffer("#go")
	if v.input.Text != "channel draft" {
		t.Fatal("channel draft lost")
	}
	v.recordInput("#go", "first")
	v.recordInput("#go", "second")
	v.recordInput("#go", "second")
	v.input.setTextAtEnd("unfinished")
	v.input.TypedKey(&fyne.KeyEvent{Name: fyne.KeyUp})
	if v.input.Text != "second" {
		t.Fatal(v.input.Text)
	}
	v.input.TypedKey(&fyne.KeyEvent{Name: fyne.KeyUp})
	if v.input.Text != "first" {
		t.Fatal(v.input.Text)
	}
	v.input.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	v.input.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	if v.input.Text != "unfinished" {
		t.Fatal("history did not restore draft")
	}
	v.jumpBuffer("#design")
	v.cycleHistory(-1)
	if v.input.Text != "" {
		t.Fatal("history leaked across buffers")
	}
}
func TestCompletionCyclesAndUnicodeCursor(t *testing.T) {
	v := featureView(t)
	v.input.Enable()
	v.members = []irc.Member{{Nick: "alice"}, {Nick: "alina"}}
	v.input.setTextAtEnd("al")
	v.input.TypedKey(&fyne.KeyEvent{Name: fyne.KeyTab})
	if v.input.Text != "alice: " {
		t.Fatal(v.input.Text)
	}
	v.input.TypedKey(&fyne.KeyEvent{Name: fyne.KeyTab})
	if v.input.Text != "alina: " {
		t.Fatal(v.input.Text)
	}
	v.input.setTextAtEnd("hi 👋 al please")
	v.input.CursorColumn = len([]rune("hi 👋 al"))
	v.completeInput()
	if v.input.Text != "hi 👋 alice please" {
		t.Fatal(v.input.Text)
	}
	v.input.setTextAtEnd("/jo")
	v.completeInput()
	if v.input.Text != "/join " {
		t.Fatal(v.input.Text)
	}
	v.input.setTextAtEnd(":fir")
	v.completeInput()
	if v.input.Text != "🔥 " {
		t.Fatal(v.input.Text)
	}
	v.input.setTextAtEnd("#des")
	v.completeInput()
	if v.input.Text != "#design " {
		t.Fatal(v.input.Text)
	}
}
func TestSearchAndTopicUpdates(t *testing.T) {
	v := featureView(t)
	v.jumpBuffer("#go")
	serverLine(t, v, ":s 332 alex #go :Go development")
	serverLine(t, v, ":mira PRIVMSG #go :the Release is ready")
	serverLine(t, v, ":jonas PRIVMSG #go :hello")
	v.search.SetText("release")
	if len(v.feed.Objects) != 1 || v.searchCount.Text != "1 messages" {
		t.Fatalf("bad search count %s", v.searchCount.Text)
	}
	if v.subtitle.Text != "Go development" {
		t.Fatal("missing channel topic")
	}
	serverLine(t, v, ":mira TOPIC #go :New topic")
	if v.subtitle.Text != "New topic" {
		t.Fatal("topic not updated")
	}
	v.search.SetText("")
	if len(v.feed.Objects) != 2 {
		t.Fatal("clearing search lost messages")
	}
}
func TestCommandParsing(t *testing.T) {
	for _, tc := range []struct{ in, name, target, text string }{{"hello", "say", "#go", "hello"}, {"//help", "say", "#go", "/help"}, {"/msg mira hello there", "msg", "mira", "hello there"}, {"/part #design bye", "part", "#design", "bye"}, {"/part taking a break", "part", "#go", "taking a break"}, {"/topic New topic", "topic", "#go", "New topic"}, {"/query mira", "query", "mira", ""}, {"/me waves", "me", "#go", "waves"}} {
		got, err := parseCommand(tc.in, "#go")
		want := inputCommand{tc.name, tc.target, tc.text}
		if err != nil || got != want {
			t.Fatalf("%q: %+v %v", tc.in, got, err)
		}
	}
	for _, s := range []string{"/unknown", "/join", "/join invalid", "/query #go", "/msg mira", "/nick a b", "/me", "/help a b", "hello\r\nQUIT"} {
		if _, err := parseCommand(s, "#go"); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
func TestHighlightBoundariesAndFuzzyMatching(t *testing.T) {
	for _, tc := range []struct {
		text, word string
		want       bool
	}{{"hey alex!", "alex", true}, {"alexander", "alex", false}, {"pre-alex", "alex", false}, {"hi, Åsa", "åsa", true}, {"ready for RELEASE", "release", true}} {
		if containsWord(tc.text, tc.word) != tc.want {
			t.Fatal(tc)
		}
	}
	short, ok := fuzzyMatch("dev", "#dev")
	long, _ := fuzzyMatch("dev", "#development")
	if !ok || short <= long {
		t.Fatal("fuzzy ranking")
	}
	if _, ok = fuzzyMatch("ved", "#dev"); ok {
		t.Fatal("out of order match")
	}
}
func TestLinksRemainInlineAndPlainText(t *testing.T) {
	segments := messageSegments("read https://example.com/docs, then reply <b>hello</b>")
	if len(segments) != 4 {
		t.Fatalf("%d segments", len(segments))
	}
	for _, s := range segments {
		if !s.Inline() {
			t.Fatal("link split paragraph")
		}
	}
	if link, ok := segments[1].(*widget.HyperlinkSegment); !ok || link.URL.String() != "https://example.com/docs" {
		t.Fatal(segments[1])
	}
	plain := ""
	for _, s := range segments {
		plain += s.Textual()
	}
	if plain != "read https://example.com/docs, then reply <b>hello</b>" {
		t.Fatal(plain)
	}
	if !reflect.DeepEqual(nickColor("Mira"), nickColor("mira")) {
		t.Fatal("nick colors inconsistent")
	}
}
func TestLocalQueryCommandAndShortcutNavigation(t *testing.T) {
	v := featureView(t)
	v.input.Enable()
	v.input.setTextAtEnd("/query mira")
	v.send(v.input.Text)
	if v.target != "mira" || v.input.Text != "" {
		t.Fatal("query failed")
	}
	v.addLine("#design", chatLine{Author: "mira", Text: "hello"}, true)
	v.nextUnread()
	if v.target != "#design" {
		t.Fatal("unread navigation failed")
	}
	v.input.setTextAtEnd("saved draft")
	v.cycleBuffer(1)
	v.cycleBuffer(-1)
	if !strings.Contains(v.input.Text, "saved draft") {
		t.Fatal("keyboard buffer switch lost draft")
	}
}

func TestOlderMessagesStayPutAndJumpToLatest(t *testing.T) {
	v := featureView(t)
	v.jumpBuffer("#go")
	for i := 0; i < 60; i++ {
		v.addLine("#go", chatLine{Author: "mira", Text: "A message that makes the transcript scroll."}, true)
	}
	v.scroll.ScrollToTop()
	offset := v.scroll.Offset.Y
	v.addLine("#go", chatLine{Author: "mira", Text: "alex: a new message while you are reading"}, true)
	if v.scroll.Offset.Y != offset || v.counts.Unread("#go") != 1 || !v.newMessages.Visible() {
		t.Fatalf("jumped or lost unread: offset=%v unread=%v", v.scroll.Offset, v.counts)
	}
	test.Tap(v.newMessages)
	if v.counts.Unread("#go") != 0 || v.newMessages.Visible() || !v.atBottom() {
		t.Fatal("jump to latest failed")
	}
}

func TestCompletionKeepsNewDraftAndFocusedShortcutsWork(t *testing.T) {
	v := featureView(t)
	v.jumpBuffer("#go")
	v.input.setTextAtEnd("sending")
	v.jumpBuffer("#design")
	v.input.setTextAtEnd("keep this draft")
	v.finishInput("#go", "sending")
	if v.input.Text != "keep this draft" || v.drafts["#go"] != "" {
		t.Fatal("completed send damaged another draft")
	}
	v.input.setTextAtEnd("new message")
	v.finishInput("#design", "old message")
	if v.input.Text != "new message" {
		t.Fatal("completed send cleared newer text")
	}
	before := v.buffersCollapsed
	v.input.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyB, Modifier: fyne.KeyModifierControl})
	if v.buffersCollapsed == before {
		t.Fatal("focused composer swallowed buffer shortcut")
	}
	v.input.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyF, Modifier: fyne.KeyModifierSuper})
	if !v.searchBar.Visible() {
		t.Fatal("focused composer swallowed search shortcut")
	}
	v.search.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyF, Modifier: fyne.KeyModifierSuper})
	if v.searchBar.Visible() {
		t.Fatal("focused search swallowed close shortcut")
	}
}
