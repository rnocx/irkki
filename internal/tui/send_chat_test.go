package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

func TestLongChatRequiresReviewBeforeCreatingPendingLines(t *testing.T) {
	for _, action := range []bool{false, true} {
		a, n := workflowFixture(t)
		n.irc = &irc.Client{}
		n.status = "connected"
		n.state.Buffer("#go")
		a.selected = selection{n, "#go"}
		body := strings.Repeat("🙂", 250)
		a.sendIRCChat(n, "#go", body, action, false)
		if !a.pages.HasPage("dialog") || len(n.pending) != 0 || len(n.state.Buffer("#go").Entries) != 0 {
			t.Fatal("long message sent before review")
		}
		pressButton(a.frontForm(), "Cancel")
		want := body
		if action {
			want = "/me " + body
		}
		if a.input.GetText() != want {
			t.Fatal("cancel lost the draft")
		}
		a.sendIRCChat(n, "#go", body, action, false)
		n.generation++
		pressButton(a.frontForm(), "Send")
		if len(n.pending) != 0 || !strings.Contains(a.statusBase, "destination changed") {
			t.Fatal("stale confirmation sent to another session")
		}
	}
}
