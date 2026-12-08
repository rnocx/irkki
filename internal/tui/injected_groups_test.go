package tui

import (
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestInjectedGroupsKeepSameNamedChannelsSeparate(t *testing.T) {
	a, n := workflowFixture(t)
	a.visual.ThemeBackground = true
	n.profile.Backend = "injected-api"
	n.profile.AccountName = "alice"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	for i, name := range []string{"Libera", "OFTC"} {
		id := []string{"server-a.secret-id", "server-b.other-id"}[i]
		for j, target := range []string{"@status", "#dev"} {
			kind := "channel"
			if j == 0 {
				kind = "server"
			}
			b := relay.Buffer{ID: relay.ID(i*2 + j + 1), Name: "injected." + id + "." + target, Local: map[string]string{"server": name, "server_id": id, "channel": target, "type": kind}, Lines: []relay.Line{{ID: relay.ID(i*2 + j + 1), Date: "2026-11-10T10:12:13Z", Prefix: "bob", Message: name + " says hi", Displayed: true, Tags: []string{"nick_bob"}}}}
			a.relayBuffer(n, b)
		}
	}
	a.render()
	account := a.tree.GetRoot().GetChildren()[1]
	groups := map[string]*tview.TreeNode{}
	for _, child := range account.GetChildren() {
		if ref, ok := child.GetReference().(bufferGroup); ok {
			groups[ref.id] = child
		}
	}
	if len(groups) != 2 {
		t.Fatal("networks not grouped", len(groups))
	}
	for _, group := range groups {
		if len(group.GetChildren()) != 1 || !strings.HasPrefix(group.GetChildren()[0].GetText(), "#dev") || group.GetReference().(bufferGroup).statusBuffer() == "" {
			t.Fatal("wrong group children")
		}
	}
	first := groups["server-a.secret-id"].GetChildren()[0].GetReference().(selection)
	second := groups["server-b.other-id"].GetChildren()[0].GetReference().(selection)
	if first.name == second.name || n.remote[first.name] == n.remote[second.name] {
		t.Fatal("routing IDs merged")
	}
	a.selectBuffer(first)
	if strings.Contains(a.chat.GetText(true), "OFTC says hi") || !strings.Contains(a.chat.GetTitle(), "Libera / #dev") {
		t.Fatal("wrong network chat/title")
	}
	a.tree.GetRoot().Walk(func(node, parent *tview.TreeNode) bool {
		if ref, ok := node.GetReference().(bufferGroup); ok && ref.id == "server-a.secret-id" {
			node.SetExpanded(false)
		}
		return true
	})
	a.render()
	a.tree.GetRoot().Walk(func(node, parent *tview.TreeNode) bool {
		if ref, ok := node.GetReference().(bufferGroup); ok && ref.id == "server-a.secret-id" && node.IsExpanded() {
			t.Error("collapse not retained")
		}
		if strings.Contains(node.GetText(), "secret-id") || strings.Contains(node.GetText(), "injected.server") {
			t.Error("internal ID shown", node.GetText())
		}
		return true
	})
	a.reveal(first)
	a.tree.GetRoot().Walk(func(node, parent *tview.TreeNode) bool {
		if node.GetReference() == first && !parent.IsExpanded() {
			t.Error("unread navigation did not reveal network")
		}
		return true
	})
}
func TestInjectedMIRCColorsAndBackendIndependentTimestamps(t *testing.T) {
	a, n := workflowFixture(t)
	a.visual.ThemeBackground = true
	screen := tcell.NewSimulationScreen("UTF-8")
	screen.Init()
	defer screen.Fini()
	screen.SetSize(120, 30)
	for _, backend := range []string{"", "weechat", "injected-api"} {
		n.profile.Backend = backend
		at, _ := time.Parse(time.RFC3339Nano, "2026-11-10T10:12:13.123Z")
		line := relay.Line{ID: 1, Date: at.Format(time.RFC3339Nano), Prefix: "bob", Tags: []string{"nick_bob"}, Message: "\x0304RED\x03 normal \x0303,02GREENBG\x0f plain", Displayed: true}
		entry := relayEntry(line, true, "me")
		a.chat.SetRect(0, 0, 120, 30)
		a.chat.SetText(a.entryText(entry))
		a.chat.Draw(screen)
		if !strings.Contains(a.chat.GetText(true), "["+at.Local().Format("15:04:05")+"]") {
			t.Fatal("missing timestamp", backend)
		}
		for word, want := range map[string][2]tcell.Color{"RED": {tc(appearance.Color("i04", a.palette.Foreground, a.palette)), tc(a.palette.Background)}, "GREENBG": {tc(appearance.Color("i03", a.palette.Foreground, a.palette)), tc(appearance.Color("i02", a.palette.Background, a.palette))}, "plain": {tc(a.palette.Foreground), tc(a.palette.Background)}} {
			found := false
			for y := 0; y < 30; y++ {
				row := []rune{}
				for x := 0; x < 120; x++ {
					r, _, _, _ := screen.GetContent(x, y)
					row = append(row, r)
				}
				if x := strings.Index(string(row), word); x >= 0 {
					_, _, style, _ := screen.GetContent(x, y)
					fg, bg, _ := style.Decompose()
					if fg != want[0] || bg != want[1] {
						t.Fatalf("%s %s: got %v/%v", backend, word, fg, bg)
					}
					found = true
					break
				}
			}
			if !found {
				t.Fatal("missing colored text", word)
			}
		}
	}
}

// A WeeChat relay lists raw buffer names (irc.libera.#weechat). The terminal
// shows them grouped per IRC network with short names, like Injected.
func TestWeechatBuffersGroupPerNetworkWithShortNames(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "weechat"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	add := func(id relay.ID, name, short string, local map[string]string) {
		a.relayBuffer(n, relay.Buffer{ID: id, Name: name, ShortName: short, Local: local})
	}
	add(1, "core.weechat", "weechat", map[string]string{"plugin": "core", "type": "formatted"})
	add(2, "irc.server.libera", "libera", map[string]string{"plugin": "irc", "server": "libera", "type": "server"})
	add(3, "irc.libera.#weechat", "#weechat", map[string]string{"plugin": "irc", "server": "libera", "channel": "#weechat", "type": "channel"})
	add(4, "irc.libera.alice", "alice", map[string]string{"plugin": "irc", "server": "libera", "channel": "alice", "type": "private"})
	add(5, "irc.server.oftc", "oftc", map[string]string{"plugin": "irc", "server": "oftc", "type": "server"})
	add(6, "irc.oftc.#weechat", "#weechat", map[string]string{"plugin": "irc", "server": "oftc", "channel": "#weechat", "type": "channel"})
	a.render()
	account := a.tree.GetRoot().GetChildren()[1]
	groups := map[string]*tview.TreeNode{}
	flat := []string{}
	for _, child := range account.GetChildren() {
		if ref, ok := child.GetReference().(bufferGroup); ok {
			groups[ref.id] = child
		} else if ref, ok := child.GetReference().(selection); ok && !isMentions(ref) {
			flat = append(flat, child.GetText())
		}
	}
	if len(groups) != 2 || groups["libera"] == nil || groups["oftc"] == nil {
		t.Fatalf("expected libera and oftc groups, got %d", len(groups))
	}
	if len(flat) != 1 || !strings.HasPrefix(flat[0], "weechat") {
		t.Fatalf("core buffers should stay flat with short names: %v", flat)
	}
	var labels []string
	for _, c := range groups["libera"].GetChildren() {
		labels = append(labels, c.GetText())
	}
	if len(labels) != 2 || !strings.HasPrefix(labels[0], "#weechat") || !strings.HasPrefix(labels[1], "alice") {
		t.Fatalf("libera children: %v", labels)
	}
	if groups["libera"].GetReference().(bufferGroup).statusBuffer() != "irc.server.libera" {
		t.Fatal("group name should open the server buffer")
	}
}

func TestListModalGrowsWithItsListAndTitle(t *testing.T) {
	a, _ := workflowFixture(t)
	list := tview.NewList().ShowSecondaryText(true)
	title := "Injected networks · a add · Enter/e edit · d delete · c connect · x disconnect · R reconnect · r refresh"
	a.listModal(title, list, 8)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(160, 60)
	draw := func() (int, int) {
		a.pages.SetRect(0, 0, 160, 60)
		a.pages.Draw(screen)
		_, _, w, h := list.GetRect()
		return w, h
	}
	w0, h0 := draw()
	if w0 < cellWidth(title) {
		t.Errorf("the title is cut: width %d for %d cells", w0, cellWidth(title))
	}
	for i := 0; i < 12; i++ {
		list.AddItem("Network "+strconv.Itoa(i), "irc.example.net:6697 · nick", 0, nil)
	}
	_, h1 := draw()
	if h1 <= h0 {
		t.Errorf("12 networks (height %d) should be taller than none (%d)", h1, h0)
	}
	for i := 0; i < 100; i++ {
		list.AddItem("More "+strconv.Itoa(i), "x", 0, nil)
	}
	if _, h2 := draw(); h2 > 58 {
		t.Errorf("the window outgrew the screen: %d rows", h2)
	}
}
