package help

import (
	"slices"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/keybind"
	"github.com/rnocx/irkki/internal/script"
)

func view(terminal bool) *View {
	v := &View{}
	v.SetItems(Items(terminal, []script.CommandInfo{{Name: "/away", Usage: "[why]", Summary: "set an away\a reply", Script: "away"}}, keybind.DefaultsForOS(terminal, "linux")))
	return v
}

func TestEveryCommandAndShortcutIsListed(t *testing.T) {
	for _, terminal := range []bool{true, false} {
		v := view(terminal)
		for _, s := range command.For(terminal) {
			if !v.Open(s.Name) {
				t.Errorf("terminal=%v: %s is missing", terminal, s.Name)
			}
		}
		var names []string
		for _, i := range v.items {
			if i.Section == Keys {
				names = append(append(names, i.Name), i.Keys...)
			}
		}
		for action, keys := range keybind.DefaultsForOS(terminal, "linux") {
			if !strings.HasPrefix(action, "buffer_") && !slices.Contains(names, keys[0]) {
				t.Errorf("terminal=%v: no shortcut listed for %s", terminal, action)
			}
		}
		if s := v.Sections(); s[0] != All || s[len(s)-1] != Keys || !slices.Contains(s, Scripts) {
			t.Fatalf("sections = %v", s)
		}
	}
}

func TestFilterCountsAndPicksTheNamedCommand(t *testing.T) {
	v := view(true)
	v.SetQuery("ban")
	if i, _ := v.Selected(); i.Name != "/ban" {
		t.Fatalf("selected %q", i.Name)
	}
	if v.Count("Moderation") < 3 || v.Count("Buffers") != 0 || v.Count(All) != len(v.Matches()) {
		t.Fatalf("counts are off: %d %d %d", v.Count("Moderation"), v.Count("Buffers"), v.Count(All))
	}
	v.SetSection("Buffers")
	if _, ok := v.Selected(); ok || v.Input() != "" {
		t.Fatal("an empty section still has a selection")
	}
	v.StepSection(-1)
	if v.Section() != "Channels" {
		t.Fatalf("section = %s", v.Section())
	}
	v.SetSection(All)
	v.StepSection(-1)
	if v.Section() != Keys {
		t.Fatalf("section = %s", v.Section())
	}
}

func TestInputKeepsTypedArguments(t *testing.T) {
	v := view(true)
	for query, want := range map[string]string{
		"/join": "/join ", "/join #go key": "/join #go key", "reconnect": "/reconnect", "//": "//", "away": "/away ", "/nope": "",
	} {
		v.Open("")
		v.SetQuery(query)
		if got := v.Input(); got != want {
			t.Errorf("%q gives %q, want %q", query, got, want)
		}
	}
	v.Open("")
	v.SetSection(Keys)
	if v.Input() != "" {
		t.Fatal("a shortcut has nothing to type")
	}
}

func TestOpenAndReload(t *testing.T) {
	v := view(true)
	v.SetQuery("zzz")
	if v.Open("nope") || v.Query() != "zzz" {
		t.Fatal("an unknown command changed the view")
	}
	if !v.Open("away") {
		t.Fatal("script command not found")
	}
	i, _ := v.Selected()
	if i.Sentence() != "Set an away reply." || !strings.Contains(i.Notes(), "script away") {
		t.Fatalf("%q %q", i.Sentence(), i.Notes())
	}
	v.SetSection(Scripts)
	v.SetItems(Items(true, nil, nil)) // the script was unloaded
	if v.Section() != All {
		t.Fatalf("section = %s", v.Section())
	}
	v.Open("")
	v.Move(1 << 20)
	if _, ok := v.Selected(); !ok {
		t.Fatal("selection ran off the end")
	}
}
