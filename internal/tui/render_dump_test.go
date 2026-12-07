package tui

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/gdamore/tcell/v2"
)

// Opt in with IRKKI_RENDER_DIR=<dir>: writes a text grid and a coloured HTML
// render of a deterministic fixture. Nothing is written by default.
func renderFixture(t *testing.T) *app {
	t.Helper()
	time.Local = time.UTC
	a := newApp()
	t.Cleanup(a.cancel)
	day := func(d, h, m, s int) time.Time { return time.Date(2026, 11, d, h, m, s, 0, time.UTC) }
	mk := func(id, name string) *network {
		return &network{profile: core.Profile{ID: id, Name: name, Nick: "me"}, status: "connected", state: core.NewState("me"), closed: map[string]bool{}}
	}
	libera, oftc := mk("libera", "libera"), mk("oftc", "oftc")
	support, _ := irc.Parse(":s 005 me PREFIX=(qaohv)~&@%+ :supported")
	libera.state.Roster.Apply(support, "me")
	libera.state.Roster.ReplaceMembers("#go", []irc.Member{
		{Nick: "founder", Prefix: "~"}, {Nick: "admin", Prefix: "&"}, {Nick: "ronny", Prefix: "@"},
		{Nick: "halfop", Prefix: "%"}, {Nick: "voiced", Prefix: "+"}, {Nick: "me"}, {Nick: "plain"}, {Nick: "日本語ニック"},
	})
	go1 := libera.state.Buffer("#go")
	go1.Topic = "Irkki: a terminal IRC client | https://example.invalid | be kind"
	go1.Add(core.Entry{ID: "1", At: day(14, 23, 58, 1), Text: "<ronny> late night build is green"})
	go1.Add(core.Entry{ID: "2", At: day(15, 9, 1, 12), Text: "* admin has joined #go", Kind: core.EventJoin})
	go1.Add(core.Entry{ID: "3", At: day(15, 9, 2, 40), Text: "<founder> morning everyone"})
	go1.Add(core.Entry{ID: "4", At: day(15, 9, 3, 5), Text: "<日本語ニック> こんにちは、元気ですか"})
	go1.Add(core.Entry{ID: "5", At: day(15, 9, 4, 30), Text: "<ronny> this is a deliberately long message so that it has to wrap across more than one row of the chat view, which is exactly what a hanging indent must handle"})
	go1.Add(core.Entry{ID: "6", At: day(15, 9, 5, 0), Text: "* voiced waves hello"})
	go1.Add(core.Entry{ID: "7", At: day(15, 9, 6, 10), Text: "* plain has quit", Kind: core.EventQuit})
	go1.Add(core.Entry{ID: "8", At: day(15, 9, 7, 0), Text: "<me> thanks all"})
	go1.MarkRead(day(15, 9, 7, 0))
	go1.Add(core.Entry{ID: "9", At: day(15, 9, 8, 0), Text: "<halfop> me: did you push the fix?", Unread: true, Highlight: true, Live: true})
	go1.Add(core.Entry{ID: "10", At: day(15, 9, 9, 0), Text: "<voiced> also, lunch?", Unread: true, Live: true})
	libera.state.Buffer("Server").Add(core.Entry{ID: "s1", At: day(15, 9, 0, 0), Text: "Connected to libera.chat"})
	linux := libera.state.Buffer("#linux")
	linux.Add(core.Entry{ID: "l1", At: day(15, 8, 0, 0), Text: "<tux> kernel 7.0 released", Unread: true, Live: true})
	libera.state.Buffer("alice").Add(core.Entry{ID: "q1", At: day(15, 8, 30, 0), Text: "<alice> ping", Unread: true, Highlight: true, Live: true})
	oftc.state.Buffer("Server").Add(core.Entry{ID: "o1", At: day(15, 9, 0, 0), Text: "Connected to oftc.net"})
	oftc.state.Buffer("#debian").Add(core.Entry{ID: "d1", At: day(15, 8, 0, 0), Text: "<dpkg> hello", Unread: true, Live: true})
	a.networks = []*network{libera, oftc}
	a.selected = selection{libera, "#go"}
	a.now = func() time.Time { return day(15, 9, 10, 0) }
	a.statusBase = "Irkki terminal | Ctrl+N connect · Ctrl+P switch · F2 settings · /help"
	a.status.SetText(a.statusBase)
	return a
}

// renderTo draws the whole UI, including the after-draw hooks that paint
// buffer numbers, the selection and the scroll indicator.
func renderTo(a *app, w, h int) tcell.SimulationScreen {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		panic(err)
	}
	s.SetSize(w, h)
	// Lay the views out first so text that depends on their width is wrapped to
	// the real size, as it is in the running app after its first frame.
	a.pages.SetRect(0, 0, w, h)
	a.pages.Draw(s)
	a.render()
	a.pages.Draw(s)
	a.drawBufferNumbers(s)
	a.drawChatSelection(s)
	a.drawScrollIndicator(s)
	s.Show()
	return s
}

func screenGrid(s tcell.SimulationScreen) string {
	cells, w, h := s.GetContents()
	var out strings.Builder
	for y := 0; y < h; y++ {
		row := make([]rune, 0, w)
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			if len(c.Runes) == 0 || c.Runes[0] == 0 {
				row = append(row, ' ')
				continue
			}
			row = append(row, c.Runes[0])
			if wide := runeCells(c.Runes[0]); wide == 2 {
				x++
			}
		}
		out.WriteString(strings.TrimRight(string(row), " "))
		out.WriteByte('\n')
	}
	return out.String()
}

func runeCells(r rune) int {
	if r >= 0x1100 && (r <= 0x115f || (r >= 0x2e80 && r <= 0xa4cf) || (r >= 0xac00 && r <= 0xd7a3) || (r >= 0xf900 && r <= 0xfaff) || (r >= 0xfe30 && r <= 0xfe6f) || (r >= 0xff00 && r <= 0xff60) || (r >= 0xffe0 && r <= 0xffe6) || r >= 0x1f300 && r <= 0x1faff) {
		return 2
	}
	return 1
}

func screenHTML(s tcell.SimulationScreen, title string) string {
	cells, w, h := s.GetContents()
	hex := func(c tcell.Color, def string) string {
		if c == tcell.ColorDefault || c == tcell.ColorReset {
			return def
		}
		return fmt.Sprintf("#%06x", c.Hex())
	}
	var out strings.Builder
	out.WriteString("<!doctype html><meta charset=utf-8><title>" + html.EscapeString(title) + "</title><body style='margin:0;background:#111'><pre style=\"margin:12px;font:14px/1.2 Menlo,monospace;color:#ddd\">")
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			fg, bg, attr := c.Style.Decompose()
			r := " "
			if len(c.Runes) > 0 && c.Runes[0] != 0 {
				r = string(c.Runes[0])
			}
			width := 1
			if len(c.Runes) > 0 {
				width = runeCells(c.Runes[0])
			}
			cellStyle := fmt.Sprintf("display:inline-block;width:%dch;", width)
			style := "color:" + hex(fg, "#dddddd") + ";background:" + hex(bg, "#111111")
			if attr&tcell.AttrBold != 0 {
				style += ";font-weight:bold"
			}
			if attr&tcell.AttrReverse != 0 {
				style = "color:" + hex(bg, "#111111") + ";background:" + hex(fg, "#dddddd")
			}
			out.WriteString("<span style='" + cellStyle + style + "'>" + html.EscapeString(r) + "</span>")
			if len(c.Runes) > 0 && runeCells(c.Runes[0]) == 2 {
				x++
			}
		}
		out.WriteByte('\n')
	}
	out.WriteString("</pre>")
	return out.String()
}

func TestRenderDump(t *testing.T) {
	dir := os.Getenv("IRKKI_RENDER_DIR")
	if dir == "" {
		t.Skip("set IRKKI_RENDER_DIR to write render dumps")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	label := os.Getenv("IRKKI_RENDER_LABEL")
	if label == "" {
		label = "render"
	}
	for _, mode := range []string{"off", "on"} {
		for _, size := range [][2]int{{120, 36}, {80, 24}} {
			a := renderFixture(t)
			if mode == "on" {
				a.setClassic(true)
			}
			s := renderTo(a, size[0], size[1])
			name := fmt.Sprintf("%s-%s-%dx%d", label, mode, size[0], size[1])
			os.WriteFile(filepath.Join(dir, name+".txt"), []byte(screenGrid(s)), 0o644)
			os.WriteFile(filepath.Join(dir, name+".html"), []byte(screenHTML(s, name)), 0o644)
			s.Fini()
		}
	}
	// The Mentions window, which carries a source tag in front of each line.
	{
		a := renderFixture(t)
		a.setClassic(true)
		a.selected = a.mentionsSelection()
		s := renderTo(a, 120, 12)
		os.WriteFile(filepath.Join(dir, label+"-on-mentions.txt"), []byte(screenGrid(s)), 0o644)
		s.Fini()
	}
	// How each fixture entry splits into classic columns.
	{
		a := renderFixture(t)
		var out strings.Builder
		names := map[lineKind]string{linePlain: "plain", lineChat: "chat", lineAction: "action", lineEvent: "event"}
		for _, e := range a.networks[0].state.Buffer("#go").Entries {
			p := splitEntry(e)
			fmt.Fprintf(&out, "%-7s marker=%-4q nick=%-14q body=%q\n", names[p.Kind], p.Marker, p.Nick, p.Body)
		}
		os.WriteFile(filepath.Join(dir, label+"-parse.txt"), []byte(out.String()), 0o644)
	}
	// A split view, in both directions.
	for _, mode := range []string{"off", "on"} {
		for _, horizontal := range []bool{false, true} {
			a := renderFixture(t)
			if mode == "on" {
				a.setClassic(true)
			}
			a.splitSelection = selection{a.networks[0], "#linux"}
			a.splitHorizontal = horizontal
			a.splitRatio = 50
			a.splitChat.SetTitle(" libera / #linux ")
			a.relayout()
			s := renderTo(a, 120, 36)
			dir2 := "v"
			if horizontal {
				dir2 = "h"
			}
			name := fmt.Sprintf("%s-%s-split-%s", label, mode, dir2)
			os.WriteFile(filepath.Join(dir, name+".txt"), []byte(screenGrid(s)), 0o644)
			os.WriteFile(filepath.Join(dir, name+".html"), []byte(screenHTML(s, name)), 0o644)
			s.Fini()
		}
	}
	// The Appearance dialog, where the toggle lives.
	for _, mode := range []string{"off", "on"} {
		a := renderFixture(t)
		if mode == "on" {
			a.setClassic(true)
		}
		a.appearanceDialog()
		s := renderTo(a, 120, 36)
		name := fmt.Sprintf("%s-%s-appearance", label, mode)
		os.WriteFile(filepath.Join(dir, name+".txt"), []byte(screenGrid(s)), 0o644)
		os.WriteFile(filepath.Join(dir, name+".html"), []byte(screenHTML(s, name)), 0o644)
		s.Fini()
	}
}
