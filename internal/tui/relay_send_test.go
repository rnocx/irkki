//go:build !noweb

package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

type inputLog struct {
	relay.Session
	lines []string
}

func (l *inputLog) Input(_ relay.ID, text string) error {
	l.lines = append(l.lines, text)
	return nil
}

func TestRelayChatKeepsSlashesAsText(t *testing.T) {
	// The second piece starts with a command.
	text := strings.Repeat("a", 398) + " /quit " + strings.Repeat("é", 300)
	for _, action := range []bool{false, true} {
		log := &inputLog{}
		n := &network{relay: log, profile: core.Profile{Backend: "injected-api"}}
		send, err := relayChat(n, webbridge.Send{Text: text, Action: action})
		if err != nil {
			t.Fatal(err)
		}
		if err := send(1); err != nil {
			t.Fatal(err)
		}
		want := "//quit"
		if action {
			want = "/me /quit"
		}
		if len(log.lines) != 3 || !strings.HasPrefix(log.lines[1], want) {
			t.Fatalf("action %v: %q", action, log.lines)
		}
		for _, line := range log.lines {
			if !action && strings.HasPrefix(line, "/") && !strings.HasPrefix(line, "//") {
				t.Fatalf("command in %q", line)
			}
		}
	}
}

func TestRelayChatConfirmation(t *testing.T) {
	long := strings.Repeat("a ", 700)
	if _, err := relayChat(&network{profile: core.Profile{Backend: "injected-api"}}, webbridge.Send{Text: strings.Repeat("a", 4000), Confirmed: true}); !errors.Is(err, webbridge.ErrText) {
		t.Fatal("too many Injected parts", err)
	}
	for _, backend := range []string{"injected-api", "weechat"} {
		log := &inputLog{}
		n := &network{relay: log, profile: core.Profile{Backend: backend}}
		if _, err := relayChat(n, webbridge.Send{Text: long}); !errors.Is(err, webbridge.ErrConfirm) {
			t.Fatal(backend, err)
		}
		send, err := relayChat(n, webbridge.Send{Text: long, Confirmed: true})
		if err != nil || send(1) != nil {
			t.Fatal(backend, err)
		}
		// WeeChat splits long input itself.
		if want := map[string]int{"injected-api": 4, "weechat": 1}[backend]; len(log.lines) != want {
			t.Fatal(backend, len(log.lines))
		}
	}
}

func TestSplitText(t *testing.T) {
	if got := splitText("hello there you", 10); !slices.Equal(got, []string{"hello", "there you"}) {
		t.Fatalf("%q", got)
	}
	if got := splitText("ééééé", 3); !slices.Equal(got, []string{"é", "é", "é", "é", "é"}) {
		t.Fatalf("%q", got)
	}
}

func TestOwnNickLinesStayHome(t *testing.T) {
	n := &network{profile: core.Profile{ID: "p"}}
	var used usedNicks
	used.note(n, "libera", "OldMe[x]")
	if !used.has(n, "libera", "oldme{x}") {
		t.Fatal("IRC case folding")
	}
	used.note(n, "libera", "OldMe")
	entries := []core.Entry{{Text: "replay", Personal: true, Author: "oldme"}, {Text: "ann", Personal: true, Author: "ann"}, {Text: "server"}}
	got := used.withoutOwn(n, "libera", entries)
	if len(got) != 2 || got[0].Text != "ann" || entries[0].Text != "replay" {
		t.Fatal(got)
	}
	if used.has(n, "oftc", "oldme") {
		t.Fatal("nick crossed servers")
	}
	for _, nick := range []string{"NickServ", "Q", "x"} {
		if !secretChat(nick) {
			t.Fatal(nick)
		}
	}
	if secretChat("ann") {
		t.Fatal("ann")
	}
}

// One long line is typed text. Only what would take many messages, or several
// lines, is held for review.
func TestPasteOfOneLongLineGoesIntoTheInput(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	n := &network{profile: core.Profile{Name: "One"}, state: core.NewState("me"), irc: &irc.Client{}}
	n.state.Buffer("#go")
	a.networks = []*network{n}
	a.selected = selection{n, "#go"}
	line := strings.Repeat("word ", 50)
	a.pasteText(line)
	if a.pages.HasPage("dialog") || a.input.GetText() != line {
		t.Fatal("a 250 byte line was held for review")
	}
	a.input.SetText("")
	a.pasteText("one\ntwo")
	if !a.pages.HasPage("dialog") {
		t.Fatal("two lines went straight in")
	}
}
