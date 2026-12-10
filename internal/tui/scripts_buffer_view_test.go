package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestScriptsBufferShowsAScriptsCode(t *testing.T) {
	var body strings.Builder
	body.WriteString("-- first line\n")
	for i := 2; i < 120; i++ {
		fmt.Fprintf(&body, "local v%d = %d\t-- [red]tag[/red]\n", i, i)
	}
	body.WriteString("print('\x1b[31mred\x1b[0m end')\n")
	a, _ := scriptFixture(t, map[string]string{"alpha.lua": body.String()})
	a.chat.SetRect(0, 0, 100, 30)
	press := func(k tcell.Key, r rune) bool {
		handled := a.scriptsKey(tcell.NewEventKey(k, r, 0))
		drainScriptJobs(a)
		return handled
	}
	a.scriptCommand("/script")
	if !press(tcell.KeyRune, 'v') {
		t.Fatal("v was not handled in the list")
	}
	if a.scriptCode == nil {
		t.Fatal("v did not open the code")
	}
	text := a.chat.GetText(true)
	if !strings.Contains(text, "alpha") || !strings.Contains(text, "-- first line") || !strings.Contains(text, "[red]tag[/red]") {
		t.Fatalf("code view:\n%s", text)
	}
	if strings.Contains(text, "print(") {
		t.Fatal("the whole script was drawn, not a window of it")
	}
	if !strings.Contains(text, "lines 1-") {
		t.Errorf("no position line:\n%s", text)
	}
	// Scrolling reaches the end, and the escape sequence is gone.
	press(tcell.KeyEnd, 0)
	text = a.chat.GetText(true)
	if !strings.Contains(text, "print('red end')") || strings.Contains(text, "\x1b") {
		t.Fatalf("end of code:\n%s", text)
	}
	press(tcell.KeyHome, 0)
	if a.scriptCodeTop != 0 || !strings.Contains(a.chat.GetText(true), "-- first line") {
		t.Fatal("Home did not go back to the top")
	}
	// Typing still goes to the composer, Esc goes back to the list.
	a.input.SetText("hello")
	if press(tcell.KeyEnd, 0) {
		t.Error("a key acted while typing")
	}
	a.input.SetText("")
	press(tcell.KeyEscape, 0)
	if a.scriptCode != nil || !strings.Contains(a.chat.GetText(true), "flag") {
		t.Fatalf("Esc did not return to the list:\n%s", a.chat.GetText(true))
	}
}

func TestScriptViewCommandOpensTheBufferAndReportsErrors(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"alpha.lua": "x = 1\n"})
	a.scriptCommand("/script view alpha")
	drainScriptJobs(a)
	if !isScripts(a.selected) || a.scriptCode == nil || a.scriptCode.Name != "alpha" {
		t.Fatalf("view did not open the code: selected %v, code %+v", a.selected, a.scriptCode)
	}
	a.scriptCode = nil
	a.scriptCommand("/script view missing")
	drainScriptJobs(a)
	if a.scriptCode != nil {
		t.Fatal("an unknown script showed code")
	}
}
