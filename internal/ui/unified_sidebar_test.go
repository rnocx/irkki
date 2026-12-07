package ui

import (
	"context"
	"encoding/json"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"github.com/rnocx/irkki/internal/irc"
	"strings"
	"testing"
)

func unifiedFixture(t *testing.T) (*workspace, *view, *view) {
	t.Helper()
	a := test.NewApp()
	s := newWorkspace(a)
	s.w.Show()
	first := s.networks[0].view
	first.profile = connectionProfile{ID: "libera", Name: "Libera"}
	first.ready = true
	first.nick = "alex"
	first.ensureBuffer("#same", true)
	second := makeView(a, s.w)
	second.profile = connectionProfile{ID: "oftc", Name: "OFTC"}
	second.ready = true
	second.nick = "alex"
	s.attach(second)
	s.activate(second)
	second.ensureBuffer("#same", true)
	t.Cleanup(func() { s.w.Close(); a.Quit() })
	return s, first, second
}
func TestUnifiedTreeSeparatesNetworksAndCollapseKeepsChat(t *testing.T) {
	s, first, second := unifiedFixture(t)
	if !s.unified || s.w.Content() != second.frame {
		t.Fatal("unified sidebar is not default")
	}
	first.input.setTextAtEnd("draft libera")
	second.input.setTextAtEnd("draft oftc")
	first.addLine("#same", chatLine{Author: "mira", Text: "on libera only"}, true)
	if first.counts.Unread("#same") != 1 || len(second.history["#same"]) != 0 {
		t.Fatal("cross-network message/read leak")
	}
	root := s.entries()[0]
	item := newSidebarItem()
	item.set(root)
	if item.badgeBox.Visible() {
		t.Fatal("network row should not show unread totals")
	}
	item.set(sidebarEntry{view: first, buffer: "#same"})
	if !item.badgeBox.Visible() || item.badge.Text != "1" {
		t.Fatal("channel unread count missing")
	}
	s.toggleGroup(second)
	if second.target != "#same" || second.input.Text != "draft oftc" || !second.ready {
		t.Fatal("folding closed or reset current chat")
	}
	for _, row := range s.entries() {
		if row.view == second && !row.root {
			t.Fatal("collapsed children still listed")
		}
	}
	var stored map[string]bool
	json.Unmarshal([]byte(s.app.Preferences().String("collapsedNetworks")), &stored)
	if !stored["oftc"] {
		t.Fatal("collapse not saved")
	}
	for i, row := range second.sidebarEntries() {
		if row.view == first && row.buffer == "#same" {
			second.chooseSidebarRow(i)
			break
		}
	}
	if s.active.view != first || first.target != "#same" || first.input.Text != "draft libera" || second.input.Text != "draft oftc" {
		t.Fatal("tree selection mixed network drafts")
	}
	if first.counts.Unread("#same") != 0 {
		t.Fatal("selected chat not marked read")
	}
}
func TestLayoutSwitchPreservesSessionsAndCollapsedGroups(t *testing.T) {
	s, first, second := unifiedFixture(t)
	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	first.cancel = cancel1
	first.sessionContext = ctx1
	second.cancel = cancel2
	second.sessionContext = ctx2
	second.input.setTextAtEnd("keep this")
	s.toggleGroup(first)
	s.setUnified(false)
	if s.w.Content() != s.tabs || s.active.view != second || second.input.Text != "keep this" || ctx1.Err() != nil || ctx2.Err() != nil {
		t.Fatal("switching to tabs reset connection/state")
	}
	s.setUnified(true)
	if s.w.Content() != second.frame || !s.collapsed["libera"] || !s.app.Preferences().Bool("unifiedSidebar") {
		t.Fatal("unified restoration lost collapse preference")
	}
}
func TestUnifiedNextUnreadRevealsHiddenNetworkGroup(t *testing.T) {
	s, first, second := unifiedFixture(t)
	s.toggleGroup(first)
	first.addLine("#same", chatLine{Author: "mira", Text: "alex: a mention"}, true)
	second.nextUnread()
	if s.active.view != first || s.collapsed["libera"] || first.target != "#same" {
		t.Fatal("unread navigation did not reveal correct network")
	}
}
func TestRankGroupingMatchesWeeChatRanks(t *testing.T) {
	members := []irc.Member{{Nick: "bob"}, {Nick: "op", Prefix: "@"}, {Nick: "boss", Prefix: "~@"}, {Nick: "voice", Prefix: "+"}, {Nick: "other", Prefix: "!"}}
	rows := groupedNickRows(members, true)
	headers := []string{}
	for _, row := range rows {
		if row.Header != "" {
			headers = append(headers, row.Header)
		}
	}
	if strings.Join(headers, ",") != "Owners,Operators,Voiced,Users" {
		t.Fatal(headers)
	}
	if len(groupedNickRows(members, false)) != len(members) {
		t.Fatal("ungrouped list changed")
	}
}

func TestSidebarPrimaryClickSwitchesChannelAndNetwork(t *testing.T) {
	s, first, second := unifiedFixture(t)
	first.ensureBuffer("#other", false)
	second.input.setTextAtEnd("keep second draft")
	click := func(owner *view, target string) {
		t.Helper()
		// Hit the real canvas, including the List's nested custom row widget.
		var visit func(fyne.CanvasObject) bool
		visit = func(o fyne.CanvasObject) bool {
			if o == nil || !o.Visible() {
				return false
			}
			if row, ok := o.(*sidebarItem); ok && row.entry.view == owner && row.entry.buffer == target {
				pos := s.app.Driver().AbsolutePositionForObject(row).Add(fyne.NewPos(12, row.Size().Height/2))
				test.TapCanvas(s.w.Canvas(), pos)
				return true
			}
			if c, ok := o.(*fyne.Container); ok {
				for _, child := range c.Objects {
					if visit(child) {
						return true
					}
				}
			} else if w, ok := o.(fyne.Widget); ok {
				for _, child := range test.WidgetRenderer(w).Objects() {
					if visit(child) {
						return true
					}
				}
			}
			return false
		}
		if !visit(s.active.view.sidebar) {
			t.Fatalf("row not rendered: %s", target)
		}
		if s.active.view != owner || owner.target != target {
			t.Fatalf("click did not switch to %s", target)
		}
	}
	click(first, "#other")
	click(first, "#same")
	click(second, "#same")
	if second.input.Text != "keep second draft" {
		t.Fatal("click lost draft")
	}
	s.setUnified(false)
	click(second, "Server")
}
func TestNickHeaderBracketsAndSpacing(t *testing.T) {
	s, v, _ := unifiedFixture(t)
	_ = s
	v.nickRows = []nickRow{{Header: "Half-Op", Count: 3, Slot: 6}, {Member: irc.Member{Nick: "alex"}}}
	tag := v.nickTag("", "")
	tag.compact = true
	v.updateNickRow(0, tag)
	if tag.label != "HALF-OP (3)" || !tag.header {
		t.Fatal(tag.label)
	}
	headerHeight := tag.MinSize().Height
	v.updateNickRow(1, tag)
	if tag.header || headerHeight-tag.MinSize().Height != 2 {
		t.Fatal("header spacing leaked into member row")
	}
}
