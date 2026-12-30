package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTerminalThemesFormattingAndNickColors(t *testing.T) {
	a, n := workflowFixture(t)
	a.visual.ThemeBackground = true
	for _, name := range []string{"Irkki High Contrast", "Everforest Dark", "Rosé Pine Dawn", "Nord"} {
		a.visual.Theme = name
		a.applyVisual()
		if a.palette.Name != name {
			t.Errorf("applied %q, want %q", a.palette.Name, name)
		}
	}
	text := a.formatted("[red]literal \x02bold\x02 \x0304red \x1b]52;c;clipboard\aend")
	if strings.Contains(text, "\x1b") || strings.Contains(text, "clipboard") {
		t.Fatal("terminal escape leaked", text)
	}
	if !strings.Contains(text, tview.Escape("[red]")) || !strings.Contains(text, ":BUILDSRb]") {
		t.Fatal("markup escaped/styles lost", text)
	}
	support, _ := irc.Parse(":s 005 me PREFIX=(qaohv)~&@%+ :supported")
	n.state.Roster.Apply(support, "me")
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "owner", Prefix: "~@"}, {Nick: "voice", Prefix: "+"}})
	n.state.Buffer("#go").Add(core.Entry{Text: "<owner> hello"})
	a.selected = selection{n, "#go"}
	a.visual.ColorNicks = false
	a.render()
	raw := a.nicks.GetText(false)
	if !strings.Contains(a.nicks.GetText(true), "~ owner") || strings.Contains(a.nicks.GetText(true), "~@") {
		t.Fatal("prefix rendering")
	}
	if !strings.Contains(raw, tc(a.palette.Foreground).String()) {
		t.Fatal("nickname color toggle ignored")
	}
}

func TestRenderedThemeCoversRowsSelectionsAndDropdowns(t *testing.T) {
	for _, name := range appearance.Names(appearance.Catalog(nil)) {
		t.Run(name, func(t *testing.T) {
			a, n := workflowFixture(t)
			a.visual.ThemeBackground = true
			screen := tcell.NewSimulationScreen("UTF-8")
			if e := screen.Init(); e != nil {
				t.Fatal(e)
			}
			defer screen.Fini()
			screen.SetSize(120, 36)
			n.state.Buffer("#go").Add(core.Entry{Text: "plain message"})
			a.selected = selection{n, "#go"}
			a.visual.Theme = name
			a.applyVisual()
			a.tree.SetCurrentNode(a.tree.GetRoot().GetChildren()[1].GetChildren()[0]) // 0 Mentions, 1 network; #go is its first child
			a.pages.SetRect(0, 0, 120, 36)
			a.pages.Draw(screen)
			find := func(needle string, maxX int) (int, int) {
				t.Helper()
				for y := 1; y < 36; y++ {
					var row strings.Builder
					for x := 0; x < maxX; x++ {
						r, _, _, _ := screen.GetContent(x, y)
						row.WriteRune(r)
					}
					if x := strings.Index(row.String(), needle); x >= 0 {
						return utf8.RuneCountInString(row.String()[:x]), y
					}
				}
				t.Fatalf("missing rendered text %q", needle)
				return 0, 0
			}
			check := func(x, y int, fg, bg tcell.Color) {
				t.Helper()
				_, _, style, _ := screen.GetContent(x, y)
				actualFG, actualBG, _ := style.Decompose()
				if actualFG != fg || actualBG != bg {
					t.Fatalf("%s cell(%d,%d): got %s/%s, want %s/%s", name, x, y, actualFG, actualBG, fg, bg)
				}
			}
			x, y := find("Network", 23)
			check(x, y, tc(a.palette.Foreground), a.backgroundColor())
			x, y = find("#go", 23)
			check(x, y, tc(a.palette.Foreground), tc(a.palette.Selection))
			x, y = find("plain message", 120)
			check(x, y, tc(a.palette.Foreground), a.backgroundColor())
			_, _, style, _ := screen.GetContent(119, 35)
			_, bg, _ := style.Decompose()
			if bg != a.backgroundColor() {
				t.Fatal("composer empty area retained default background")
			}
			form := tview.NewForm()
			drop := tview.NewDropDown().SetLabel("Theme ").SetOptions([]string{"First choice", "Second choice"}, nil).SetCurrentOption(0)
			form.AddFormItem(drop).AddButton("Done", func() {})
			a.modal("Theme test", form)
			a.pages.Draw(screen)
			x, y = find("First choice", 120)
			check(x, y, tc(a.palette.Background), a.accentColor())
			drop.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { a.ui.SetFocus(p) })
			a.pages.Draw(screen)
			x, y = find("Second choice", 120)
			check(x, y, tc(a.palette.Foreground), tc(a.palette.Background))
			// Updating a theme must restyle an already-created dialog as well.
			drop.InputHandler()(tcell.NewEventKey(tcell.KeyEscape, 0, 0), func(p tview.Primitive) { a.ui.SetFocus(p) })
			a.visual.Theme = "Catppuccin Latte"
			if name == "Catppuccin Latte" {
				a.visual.Theme = "Nord"
			}
			a.applyVisual()
			a.pages.Draw(screen)
			x, y = find("First choice", 120)
			check(x, y, tc(a.palette.Background), a.accentColor())
			// Modal margins must also follow light themes rather than painting black.
			_, _, style, _ = screen.GetContent(0, 0)
			_, bg, _ = style.Decompose()
			if bg != a.backgroundColor() {
				t.Fatal("dialog backdrop retained default background")
			}
		})
	}
}

func TestUnderlineStopsAtSpanAndLineBoundaries(t *testing.T) {
	a, _ := workflowFixture(t)
	screen := tcell.NewSimulationScreen("UTF-8")
	if e := screen.Init(); e != nil {
		t.Fatal(e)
	}
	defer screen.Fini()
	screen.SetSize(100, 16)
	a.chat.SetRect(0, 0, 100, 16)
	a.chat.SetText(a.chatText("<alice> \x1fUNDER\x1f plain-after") + "\n" + a.chatText("<mira> next-line") + "\n" + a.chatText("\x1b[4mANSI\x1b[0m reset-after") + "\n" + a.chatText("https://example.com beside-link") + "\n" + a.chatText("\x1fhttps://example.org still-under\x1f"))
	a.chat.Draw(screen)
	for word, want := range map[string]bool{"UNDER": true, "plain-after": false, "mira": false, "next-line": false, "ANSI": true, "reset-after": false, "beside-link": false, "still-under": true} {
		found := false
		for y := 0; y < 16; y++ {
			row := []rune{}
			for x := 0; x < 100; x++ {
				r, _, _, _ := screen.GetContent(x, y)
				row = append(row, r)
			}
			if byteIndex := strings.Index(string(row), word); byteIndex >= 0 {
				x := utf8.RuneCountInString(string(row)[:byteIndex])
				_, _, style, _ := screen.GetContent(x, y)
				underlined := style != style.Underline(false)
				if underlined != want {
					t.Errorf("%s: underline=%v, want %v", word, underlined, want)
				}
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing rendered word %s", word)
		}
	}
}

func TestVisualSaveKeepsDesktopSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := core.UpdateConfig(func(cfg *core.Config) error {
		cfg.Desktop = &core.DesktopSettings{Font: "Fira Code", FontSize: 16}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a := renderFixture(t)
	a.persist = true
	a.visual.ColorNicks = false
	a.saveVisual()
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		t.Fatal(err)
	}
	if cfg.Desktop == nil || cfg.Desktop.Font != "Fira Code" || cfg.Desktop.FontSize != 16 {
		t.Fatalf("terminal save dropped the desktop settings: %+v", cfg.Desktop)
	}
}
