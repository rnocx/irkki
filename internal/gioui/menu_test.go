//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"
)

func TestNickMenuOffersPeopleActions(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	var n *network
	var channel string
	for _, cand := range a.networks() {
		for _, name := range cand.Buffers() {
			if isChannel(name) && len(cand.State.Roster.Members(name)) > 1 {
				n, channel = cand, name
			}
		}
	}
	if n == nil {
		t.Fatal("no busy channel in the demo")
	}
	a.selectBuffer(n, channel)
	nick := n.State.Roster.Members(channel)[0].Nick
	a.openNickMenu(n, nick)
	if a.menu == nil || a.menu.title != nick {
		t.Fatalf("menu %+v", a.menu)
	}
	var labels []string
	for _, it := range a.menu.items {
		labels = append(labels, it.label)
	}
	joined := strings.Join(labels, "|")
	for _, want := range []string{"Message " + nick, "Whois", "Search messages from " + nick, "Ignore", "CTCP VERSION", "Kick " + nick} {
		if !strings.Contains(joined, want) {
			t.Errorf("menu lacks %q: %s", want, joined)
		}
	}
	for _, it := range a.menu.items {
		if it.label == "Search messages from "+nick {
			it.run()
		}
	}
	if !a.search.open {
		t.Error("search did not open")
	}
	a.closeMenu()
	for _, it := range a.menuItemsFor(n, nick) {
		if it.label == "Message "+nick {
			it.run()
			if a.sel.net != n || !n.State.Roster.Same(a.sel.name, nick) {
				t.Errorf("selection %+v", a.sel)
			}
		}
	}
}

func (a *App) menuItemsFor(n *network, nick string) []menuItem {
	a.openNickMenu(n, nick)
	items := a.menu.items
	a.menu = nil
	return items
}

func TestNetstatusCapAndUserinfoAnswer(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.submit("/netstatus")
	if a.notice == nil || a.notice.title != "Network status" || !strings.Contains(a.notice.copyText, "Irkki network diagnostics") {
		t.Fatalf("notice %+v", a.notice)
	}
	a.notice = nil
	a.submit("/cap offered")
	a.submit("/cap bogus")
	a.submit("/userinfo nobody")
	if a.notice == nil || !strings.Contains(a.notice.text, "No shared-channel details") {
		t.Errorf("userinfo %+v", a.notice)
	}
}
