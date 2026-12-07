package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/injected"
)

func TestInjectedImportOffersBrowserHandoff(t *testing.T) {
	a, _ := workflowFixture(t)
	var got []injected.ImportedSession
	a.importInjected(func(s injected.ImportedSession) { got = append(got, s) })
	form := a.frontForm()
	if form == nil || form.GetButtonIndex("Signed-in browser") < 0 || form.GetButtonIndex("Desktop app") < 0 {
		t.Fatal("import choice missing")
	}
	pressButton(form, "Signed-in browser")
	form = a.frontForm()
	snippet := form.GetFormItemByLabel("Snippet")
	if snippet == nil || !strings.Contains(a.status.GetText(true), "Waiting") {
		t.Fatal("handoff dialog did not start")
	}
	pressButton(form, "Cancel")
	if a.pages.HasPage("dialog") || len(got) != 1 || got[0].Token != "" {
		t.Fatalf("cancel did not close cleanly: %v", got)
	}
}
