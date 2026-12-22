//go:build cgo && !ci

package gioui

import (
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func rowKinds(a *App) (panes []string, bufs int) {
	for _, r := range a.sidebarRows() {
		switch {
		case r.net != nil && !r.header:
			bufs++
		case r.mentions:
			panes = append(panes, r.key)
		}
	}
	return
}

func TestSidebarRowToggles(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	panes, _ := rowKinds(a)
	if len(panes) < 3 {
		t.Fatalf("default rows: %v", panes)
	}
	a.hideRows.mentions, a.hideRows.saved = true, true
	panes, _ = rowKinds(a)
	for _, p := range panes {
		if p == "mentions" || p == "saved" {
			t.Errorf("hidden row %q is listed: %v", p, panes)
		}
	}
	a.hideRows.catchup = true
	for _, r := range a.sidebarRows() {
		if r.catchup {
			t.Error("Catch up row still listed")
		}
	}
}

func TestTabbedSidebarOpensOneNetwork(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	_, all := rowKinds(a)
	a.sidebarTabs = true
	libera := a.netOf(a.mgr.Network("demo-libera"))
	a.selectBuffer(libera, "#irkki")
	_, one := rowKinds(a)
	if one == 0 || one >= all {
		t.Fatalf("tabs should list only one network's buffers: %d of %d", one, all)
	}
	for _, r := range a.sidebarRows() {
		if r.net != nil && !r.header && r.net != libera {
			t.Fatalf("buffer of %s listed while Libera is open", r.net.Label())
		}
	}
	// Viewing Mentions keeps the last network open.
	a.selectBuffer(nil, "")
	if _, again := rowKinds(a); again != one {
		t.Errorf("the open network changed on Mentions: %d vs %d", again, one)
	}
}

func TestNickAffixes(t *testing.T) {
	if got := nickAffix("alex", "", "", ""); got != "alex" {
		t.Errorf("bare: %q", got)
	}
	if got := nickAffix("alex", "<", ">", "@"); got != "<@alex>" {
		t.Errorf("styled: %q", got)
	}
	if nickExtra("<", ">", true) != 3 || nickExtra("", "", false) != 0 || nickExtra("aaaa", "bbbb", true) != 8 {
		t.Error("column growth")
	}
	if cleanNickAffix("ab\ncdefg") != "abcd" {
		t.Errorf("clean: %q", cleanNickAffix("ab\ncdefg"))
	}
}

func TestNickLabelHonoursModes(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	a.selectBuffer(n, "#irkki")
	var nick, prefix string
	for _, m := range n.State.Roster.Members("#irkki") {
		if core.HighestPrefix(m.Prefix) != "" {
			nick, prefix = m.Nick, core.HighestPrefix(m.Prefix)
			break
		}
	}
	if nick == "" {
		t.Skip("demo roster has no ranked member")
	}
	l := line{Kind: lineChat, Nick: nick}
	if got := a.nickLabel(l, ""); got != nick {
		t.Errorf("default: %q", got)
	}
	a.nickPrefix, a.nickSuffix, a.showModes = "<", ">", true
	if got, want := a.nickLabel(l, ""), "<"+prefix+nick+">"; got != want {
		t.Errorf("styled: %q want %q", got, want)
	}
	if got := a.nickLabel(line{Kind: lineAction, Nick: "*"}, ""); got != "*" {
		t.Errorf("actions keep their marker: %q", got)
	}
}

func TestWindowTitle(t *testing.T) {
	cases := []struct {
		m, u int
		want string
	}{
		{0, 0, "Irkki"}, {1, 0, "(1 mention) Irkki"}, {2, 5, "(2 mentions, 5 unread) Irkki"}, {0, 7, "(7 unread) Irkki"},
	}
	for _, c := range cases {
		if got := windowTitle(c.m, c.u); got != c.want {
			t.Errorf("%d/%d: %q want %q", c.m, c.u, got, c.want)
		}
	}
}
