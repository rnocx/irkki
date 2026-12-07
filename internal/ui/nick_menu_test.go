package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
)

func menuLabels(items []*fyne.MenuItem) []string {
	out := []string{}
	for _, item := range items {
		if item.IsSeparator {
			continue
		}
		out = append(out, item.Label)
	}
	return out
}

func TestNickMenuGroupsCTCPAndModerationAndKeepsWhoisAndMessageApart(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	menu := v.nickMenuFor("bob")
	top := menuLabels(menu.Items)
	if len(top) > 9 {
		t.Errorf("the menu is a long list again: %v", top)
	}
	has := func(label string) *fyne.MenuItem {
		for _, item := range menu.Items {
			if item.Label == label {
				return item
			}
		}
		return nil
	}
	for _, label := range []string{"Message bob", "Whois"} {
		if item := has(label); item == nil || item.ChildMenu != nil || item.Action == nil {
			t.Errorf("%q should be its own plain item: %v", label, top)
		}
	}
	for label, want := range map[string]string{"CTCP": "Version Ping Time", "Moderation": "Op Deop Voice Devoice Kick Ban Kick + ban Unban"} {
		item := has(label)
		if item == nil || item.ChildMenu == nil {
			t.Fatalf("no %s submenu in %v", label, top)
		}
		if got := strings.Join(menuLabels(item.ChildMenu.Items), " "); got != want {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
	}
	for _, label := range top {
		if strings.HasPrefix(label, "op ") || strings.HasPrefix(label, "CTCP ") {
			t.Errorf("%q is still a top-level item", label)
		}
	}
}

func TestNickMenuHasNoModerationOutsideAChannel(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	v.target = "Server"
	for _, label := range menuLabels(v.nickMenuFor("bob").Items) {
		if label == "Moderation" {
			t.Error("moderation commands only make sense in a channel")
		}
	}
}

func TestNickMenuBanOffersFiveMaskStyles(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	var moderation *fyne.MenuItem
	for _, item := range v.nickMenuFor("bob").Items {
		if item.Label == "Moderation" {
			moderation = item
		}
	}
	for _, label := range []string{"Ban", "Kick + ban", "Unban"} {
		var sub *fyne.MenuItem
		for _, item := range moderation.ChildMenu.Items {
			if item.Label == label {
				sub = item
			}
		}
		if sub == nil || sub.ChildMenu == nil {
			t.Fatalf("%s should open a submenu", label)
		}
		if got := strings.Join(menuLabels(sub.ChildMenu.Items), ","); got != "Host,Ident,Nick + host,Ident + host,Domain" {
			t.Errorf("%s styles = %s", label, got)
		}
	}
}
