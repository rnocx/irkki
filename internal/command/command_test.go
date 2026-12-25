package command

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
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
	for _, n := range []string{"/connect", "/disconnect", "/theme", "/vault"} {
		if !strings.Contains(gui, n) {
			t.Fatal(n + " is in both frontends")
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

// The desktop client's /help and completion come from the registry, so the
// commands its switch handles have to be the ones flagged GUI. The source is
// read here because that package only builds with cgo and without the ci tag.
func TestDesktopSwitchMatchesRegistry(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "../gioui/commands.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var handled []string
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "runCommand" {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			c, ok := n.(*ast.CaseClause)
			if !ok {
				return true
			}
			for _, e := range c.List {
				if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if name, _ := strconv.Unquote(lit.Value); strings.HasPrefix(name, "/") {
						handled = append(handled, name)
					}
				}
			}
			return true
		})
	}
	listed := Names(false)
	for _, name := range handled {
		// /away stays out so that scripts can register it.
		if name != "/away" && !slices.Contains(listed, name) {
			t.Errorf("the desktop client handles %s, which is not flagged GUI", name)
		}
	}
	for _, name := range listed {
		if !slices.Contains(handled, name) {
			t.Errorf("%s is flagged GUI, but the desktop client has no case for it", name)
		}
	}
}
