package tui

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/showcase"
)

// showcaseApp is the sample session behind the terminal pictures, with the
// default settings and nothing read from disk.
func showcaseApp(t *testing.T) *app {
	t.Helper()
	a := newApp()
	t.Cleanup(a.cancel)
	a.keychain = &testVault{values: map[string]string{}}
	mk := func(id, name, addr string) *network {
		p := core.Profile{ID: id, Name: name, Address: addr, Nick: showcase.Nick, Reconnect: true}
		n := &network{profile: p, status: "connected", state: core.NewState(showcase.Nick), closed: map[string]bool{}}
		support, _ := irc.Parse(":s 005 " + showcase.Nick + " PREFIX=(qaohv)~&@%+ :supported")
		n.state.Roster.Apply(support, showcase.Nick)
		a.profiles = append(a.profiles, p)
		return n
	}
	libera := mk("libera", showcase.Libera, showcase.LiberaAddr)
	oftc := mk("oftc", showcase.OFTC, showcase.OFTCAddr)

	id := 0
	add := func(n *network, buffer string, lines ...showcase.Line) {
		b := n.state.Buffer(buffer)
		for _, l := range lines {
			id++
			b.Add(core.Entry{ID: fmt.Sprint(id), At: showcase.At(l.Min, l.Sec), Text: "<" + l.Nick + "> " + l.Text,
				Unread: l.Unread, Highlight: l.Highlight, Live: l.Unread})
		}
	}
	event := func(n *network, buffer string, min, sec int, kind core.EventKind, text string) {
		id++
		n.state.Buffer(buffer).Add(core.Entry{ID: fmt.Sprint(id), At: showcase.At(min, sec), Kind: kind, Text: text})
	}

	add(libera, "Server")
	add(libera, "#development", showcase.Development...)
	libera.state.Buffer("#development").Topic = showcase.DevelopmentTopic
	add(libera, "#general",
		showcase.Line{Min: 2, Nick: "Mira", Text: "morning all"},
		showcase.Line{Min: 4, Nick: "Emma", Text: "welcome back everyone"},
		showcase.Line{Min: 8, Nick: "Noah", Text: "the meetup is on Thursday this month"})
	libera.state.Buffer("#general").Topic = "General chat"

	irkki := libera.state.Buffer("#irkki")
	irkki.Topic = showcase.IrkkiTopic
	event(libera, "#irkki", 41, 50, core.EventJoin, "* Theo joined #irkki")
	event(libera, "#irkki", 41, 55, core.EventMode, "* Sam sets mode +v Theo")
	// The read marker sits after the last line that has been seen.
	for i, l := range showcase.Irkki {
		add(libera, "#irkki", l)
		if next := i + 1; !l.Unread && next < len(showcase.Irkki) && showcase.Irkki[next].Unread {
			irkki.MarkRead(showcase.At(l.Min, l.Sec))
		}
	}
	var members []irc.Member
	for _, m := range showcase.Members {
		members = append(members, irc.Member{Nick: m.Nick, Prefix: m.Prefix})
	}
	libera.state.Roster.ReplaceMembers("#irkki", members)
	libera.state.Roster.ReplaceMembers("#development", members[:6])
	libera.state.Roster.ReplaceMembers("#general", members[:8])
	add(libera, "Mira", showcase.Private...)

	add(oftc, "Server")
	add(oftc, "#general",
		showcase.Line{Min: 12, Nick: "Ines", Text: "the new mirror is in sync"},
		showcase.Line{Min: 14, Sec: 20, Nick: showcase.Nick, Text: "thanks, I'll point the builders at it"},
		showcase.Line{Min: 16, Sec: 5, Nick: "Omar", Text: "old one goes away on Friday"})
	oftc.state.Buffer("#general").Topic = "Everything else"
	oftc.state.Roster.ReplaceMembers("#general", []irc.Member{{Nick: "Ines", Prefix: "@"}, {Nick: "Omar"}, {Nick: showcase.Nick}})
	add(oftc, "#packaging", showcase.Packaging...)
	oftc.state.Buffer("#packaging").Topic = showcase.PackagingTopic

	a.networks = []*network{libera, oftc}
	a.selected = selection{libera, "#irkki"}
	a.now = func() time.Time { return showcase.At(53, 0) }
	return a
}

func pressKey(a *app, k tcell.Key, r rune) {
	e := tcell.NewEventKey(k, r, tcell.ModNone)
	p := a.ui.GetFocus()
	p.InputHandler()(e, func(next tview.Primitive) { a.ui.SetFocus(next) })
}

// TestTerminalScreenshots writes one HTML page per terminal picture in
// docs/screenshots, each drawn from the app's screen. scripts/screenshots.sh
// sets IRKKI_SHOTS to the directory to write into and turns the pages into
// PNG files. sizes.txt in that directory lists their pixel sizes.
func TestTerminalScreenshots(t *testing.T) {
	out := os.Getenv("IRKKI_SHOTS")
	if out == "" {
		t.Skip("set IRKKI_SHOTS to write the terminal screenshots")
	}
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, home)
	}
	if path, err := core.ConfigPath(); err != nil || !strings.HasPrefix(path, home) {
		t.Fatalf("config path %q is outside the temporary home: %v", path, err)
	}

	// The same call /layout makes when you apply a view.
	split := func(a *app, other selection) { a.applyBufferLayout(a.selected, other, false, false, 50) }
	scenes := []struct {
		name  string
		w, h  int
		setup func(a *app)
	}{
		{"terminal-chat", 100, 32, func(*app) {}},
		{"tui-classic", 90, 26, func(*app) {}},
		{"terminal-bordered", 100, 32, func(a *app) {
			a.setClassic(false)
			// The line above the input as it reads once a connection is up.
			// Classic leaves this out here, to keep its status bar whole.
			a.message(connectingText(showcase.Libera))
			a.announceConnected(a.networks[0])
		}},
		{"terminal-split", 120, 32, func(a *app) { split(a, selection{a.networks[0], "#development"}) }},
		{"tui-split", 120, 30, func(a *app) {
			a.selected = selection{a.networks[0], "#general"}
			split(a, selection{a.networks[1], "#general"})
		}},
		{"tui-switch", 90, 28, func(a *app) { a.switcher() }},
		{"tui-connections", 90, 34, func(a *app) {
			a.connectionDialog()
			// Show the first saved profile, as picking it from the list does.
			pressKey(a, tcell.KeyEnter, 0)
			pressKey(a, tcell.KeyDown, 0)
			pressKey(a, tcell.KeyEnter, 0)
		}},
		{"tui-settings", 96, 30, func(a *app) { a.settingsHub() }},
		{"tui-find", 90, 28, func(a *app) { a.findPicker("lunch") }},
		{"tui-filter", 90, 30, func(a *app) {
			a.visual.CatchUp = true
			a.visual.CatchUpMode = catchOnly
			a.visual.CatchUpChannels = []core.CatchUpChannel{
				{Profile: "libera", Buffer: "#irkki"}, {Profile: "libera", Buffer: "#development"}, {Profile: "oftc", Buffer: "#packaging"},
			}
			a.catchUpFilterDialog()
		}},
		{"tui-catchup", 90, 28, func(a *app) {
			a.visual.CatchUp = true
			a.selected = selection{a.networks[0], "#general"}
			a.showPanel(panelUnread, "")
		}},
		{"tui-nick", 90, 26, func(a *app) { a.showPanel(panelNick, "Emma") }},
		{"tui-layouts", 90, 30, func(a *app) {
			a.bufferLayouts = []core.BufferLayout{{Name: "review", Profile: "libera", Buffer: "#irkki",
				OtherProfile: "libera", OtherBuffer: "#development", OtherPercent: 40}}
			split(a, selection{a.networks[0], "#development"})
			a.bufferLayoutDialog()
		}},
	}

	var sizes strings.Builder
	for _, sc := range scenes {
		a := showcaseApp(t)
		// Draw once first: several dialogs read what the last frame laid out.
		renderTo(a, sc.w, sc.h).Fini()
		sc.setup(a)
		s := renderTo(a, sc.w, sc.h)
		page, width, height := shotHTML(a, s)
		s.Fini()
		if err := os.WriteFile(filepath.Join(out, sc.name+".html"), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sizes, "%s %d %d\n", sc.name, width, height)
	}
	if err := os.WriteFile(filepath.Join(out, "sizes.txt"), []byte(sizes.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

const (
	cellW, cellH = 9, 18
	shotPad      = 12
)

// boxSides lists which edges of a cell each line drawing character reaches:
// up, down, left, right. A leading "=" marks a double line.
var boxSides = map[rune]string{
	'─': "lr", '│': "ud", '┌': "dr", '┐': "dl", '└': "ur", '┘': "ul",
	'├': "udr", '┤': "udl", '┬': "dlr", '┴': "ulr", '┼': "udlr",
	'═': "=lr", '║': "=ud", '╔': "=dr", '╗': "=dl", '╚': "=ur", '╝': "=ul",
}

// shotHTML draws each cell at a fixed pixel position, so that columns cannot
// drift whatever font supplies a character. Lines are drawn as blocks, which
// join up without gaps.
func shotHTML(a *app, s tcell.SimulationScreen) (string, int, int) {
	cells, w, h := s.GetContents()
	hex := func(c tcell.Color, def tcell.Color) string {
		if c == tcell.ColorDefault || c == tcell.ColorReset {
			c = def
		}
		return fmt.Sprintf("#%06x", c.Hex())
	}
	back, front := tc(a.palette.Background), tc(a.palette.Foreground)
	width, height := w*cellW+2*shotPad, h*cellH+2*shotPad
	var out strings.Builder
	fmt.Fprintf(&out, `<!doctype html><meta charset=utf-8><style>
html,body{margin:0;width:%dpx;height:%dpx;overflow:hidden;background:%s}
i,b,u{position:absolute;display:block;font:15px/%dpx Menlo,"Hiragino Sans",monospace;white-space:pre;text-align:center;text-decoration:none;height:%dpx}
</style>`, width, height, hex(back, back), cellH, cellH)
	box := func(x, y, bw, bh int, color string) {
		fmt.Fprintf(&out, `<u style="left:%dpx;top:%dpx;width:%dpx;height:%dpx;background:%s"></u>`, x, y, bw, bh, color)
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			fg, bg, attr := c.Style.Decompose()
			fgs, bgs := hex(fg, front), hex(bg, back)
			if attr&tcell.AttrReverse != 0 {
				fgs, bgs = bgs, fgs
			}
			r, rest := ' ', ""
			if len(c.Runes) > 0 && c.Runes[0] != 0 {
				r, rest = c.Runes[0], string(c.Runes[1:])
			}
			span := runeCells(r)
			px, py := shotPad+x*cellW, shotPad+y*cellH
			if bgs != hex(back, back) {
				box(px, py, span*cellW, cellH, bgs)
			}
			if sides, ok := boxSides[r]; ok {
				offsets := []int{0}
				if strings.HasPrefix(sides, "=") {
					offsets = []int{-2, 2}
				}
				for _, o := range offsets {
					// The two halves of a double corner are offset along
					// the diagonal that runs out of the corner.
					ox := o
					if sides == "=dl" || sides == "=ur" {
						ox = -o
					}
					mx, my := px+cellW/2+ox, py+cellH/2+o
					if sides == "=ud" {
						my = py + cellH/2
					}
					if sides == "=lr" {
						mx = px + cellW/2
					}
					if strings.Contains(sides, "u") {
						box(mx, py, 1, my-py+1, fgs)
					}
					if strings.Contains(sides, "d") {
						box(mx, my, 1, py+cellH-my, fgs)
					}
					if strings.Contains(sides, "l") {
						box(px, my, mx-px+1, 1, fgs)
					}
					if strings.Contains(sides, "r") {
						box(mx, my, px+cellW-mx, 1, fgs)
					}
				}
			} else if r != ' ' || attr&tcell.AttrUnderline != 0 {
				style := fmt.Sprintf("left:%dpx;top:%dpx;width:%dpx;color:%s", px, py, span*cellW, fgs)
				if attr&tcell.AttrBold != 0 {
					style += ";font-weight:bold"
				}
				if attr&tcell.AttrItalic != 0 {
					style += ";font-style:italic"
				}
				if attr&tcell.AttrDim != 0 {
					style += ";opacity:.6"
				}
				if attr&tcell.AttrUnderline != 0 {
					style += ";text-decoration:underline"
				}
				if attr&tcell.AttrStrikeThrough != 0 {
					style += ";text-decoration:line-through"
				}
				fmt.Fprintf(&out, `<i style='%s'>%s</i>`, style, html.EscapeString(string(r)+rest))
			}
			x += span - 1
		}
	}
	return out.String(), width, height
}
