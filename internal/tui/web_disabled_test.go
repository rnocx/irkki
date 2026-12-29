//go:build noweb

package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/completion"
)

func TestNoWeb(t *testing.T) {
	if strings.Contains(command.HelpGrouped(true), "/web") || slices.Contains(completion.Commands, "/web") {
		t.Fatal("disabled web command advertised")
	}
	a, n := scriptFixture(t, nil)
	for _, backend := range []string{"irc", "weechat", "injected-api"} {
		n.profile.Backend = backend
		for _, cmd := range []string{"/web start", "/irkki web status", "/IRKKI /WEB PASSWORD never-save-this"} {
			a.input.SetText(cmd)
			a.input.done(tcell.KeyEnter)
			if !strings.Contains(a.statusBase, "disabled") || strings.Contains(a.statusBase, "never-save-this") ||
				len(a.view(a.selected).Inputs) != 0 || len(a.scriptIn) != 0 || len(a.scriptOut) != 0 || a.pages.HasPage("dialog") {
				t.Fatalf("%s: disabled command escaped local handler", backend)
			}
		}
	}
}
