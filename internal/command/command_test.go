package command

import (
	"os"
	"strings"
	"testing"
)

func TestRegistryIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Registry {
		if !strings.HasPrefix(s.Name, "/") || s.Name != strings.ToLower(s.Name) || strings.ContainsAny(s.Name, " \t") {
			t.Errorf("bad name %q", s.Name)
		}
		if s.Summary == "" || s.Where&Both == 0 {
			t.Errorf("%s needs a summary and a frontend", s.Name)
		}
		for _, n := range append([]string{s.Name}, s.Aliases...) {
			if seen[n] {
				t.Errorf("duplicate command or alias %s", n)
			}
			seen[n] = true
		}
	}
}

func TestHelpAndNamesFollowFrontend(t *testing.T) {
	gui, tui := Help(false), Help(true)
	if !strings.Contains(gui, "/ignore") || !strings.Contains(tui, "/ignore") {
		t.Fatal("/ignore is in both frontends")
	}
	if !strings.Contains(tui, "/notify") || !strings.Contains(gui, "/notify") {
		t.Fatal("/notify is in both frontends")
	}
	if !strings.Contains(tui, "/upload") || strings.Contains(gui, "/upload") {
		t.Fatal("/upload is TUI-only")
	}
	for _, n := range Names(false) {
		if n == "/theme" {
			t.Fatal("/theme is TUI-only")
		}
	}
	if s, ok := Lookup("/SETTINGS"); !ok || s.Name != "/settings" {
		t.Fatalf("lookup = %+v %v", s, ok)
	}
}

func TestParseAndCheck(t *testing.T) {
	inv := Parse("/MSG  mira   hello there ")
	if inv.Name != "/msg" || inv.Rest != "mira   hello there" || len(inv.Fields) != 3 {
		t.Fatalf("%+v", inv)
	}
	if inv.Normalized() != "/msg mira   hello there" {
		t.Fatal(inv.Normalized())
	}
	if p := Parse("//x"); !p.Literal || p.Name != "" {
		t.Fatalf("%+v", p)
	}
	if p := Parse("hello"); p.Name != "" || p.Literal {
		t.Fatalf("%+v", p)
	}
	join, _ := Lookup("/join")
	if err := join.Check(Parse("/join")); err == nil || err.Error() != "Usage: /join #channel [key]" {
		t.Fatalf("%v", err)
	}
	if join.Check(Parse("/join #a")) != nil || join.Check(Parse("/join #a key")) != nil || join.Check(Parse("/join #a key extra")) == nil {
		t.Fatal("join arity")
	}
	part, _ := Lookup("/part")
	if part.Check(Parse("/part")) != nil || part.Check(Parse("/part #a leaving now")) != nil {
		t.Fatal("part arity")
	}
}

// The docs/commands.md table is generated: run `UPDATE_README=1 go test
// ./internal/command` after changing the registry.
func TestCommandDocsMatchRegistry(t *testing.T) {
	path := "../../docs/commands.md"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	start := strings.Index(text, "| Command | Action")
	end := strings.Index(text, "| `//text`")
	if start < 0 || end < 0 {
		t.Fatal("docs/commands.md command table not found")
	}
	end += strings.Index(text[end:], "\n") + 1
	want := Markdown()
	if text[start:end] == want {
		return
	}
	if os.Getenv("UPDATE_README") == "1" {
		if err := os.WriteFile(path, []byte(text[:start]+want+text[end:]), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("docs/commands.md command table is stale; run UPDATE_README=1 go test ./internal/command")
}

func TestEveryCommandHasAHelpGroup(t *testing.T) {
	for _, s := range Registry {
		if s.Group() == "Other" {
			t.Errorf("%s has no help group", s.Name)
		}
	}
	text := HelpGrouped(true)
	for _, s := range For(true) {
		if !strings.Contains(text, s.Name) {
			t.Errorf("grouped help omits %s", s.Name)
		}
	}
	if d, ok := Detail("width"); !ok || !strings.Contains(d, "/width") {
		t.Fatal(d)
	}
	if _, ok := Detail("/nope"); ok {
		t.Fatal("unknown command described")
	}
}
