package ui

import (
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"github.com/rnocx/irkki/internal/core"
)

func TestDesktopCatchUpChannels(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	s.loadCatchUp(core.ThemeSettings{})
	if slices.Contains(s.paneRows(), "catchup") || !slices.Contains(s.paneRows(), "saved") {
		t.Fatal(s.paneRows())
	}
	other := makeView(v.app, v.w)
	other.profile = connectionProfile{ID: "second", Name: "OFTC"}
	s.attach(other)
	s.activate(v)
	other.ensureBuffer("#linux", false)
	other.addLine("#linux", chatLine{Author: "ann", Text: "ping", Highlight: true}, true)
	v.ensureBuffer("#linux", false)
	v.addLine("#linux", chatLine{Author: "bob", Text: "first"}, true)
	v.addLine("#linux", chatLine{Author: "alice", Text: "second"}, true)
	v.ensureBuffer("mira", false)
	v.addLine("mira", chatLine{Author: "mira", Text: "private"}, true)
	cfg := core.ThemeSettings{CatchUp: true, CatchUpMode: "only", CatchUpChannels: []core.CatchUpChannel{{Profile: v.profile.ID, Buffer: "#LINUX"}}}
	s.loadCatchUp(cfg)
	v.input.setTextAtEnd("keep draft")
	v.send("/catchup")
	p := s.review
	if p == nil || len(p.rows) != 1 || p.rows[0].line.Text != "first" || p.rows[0].unread != 2 || s.catchCount() != 1 {
		t.Fatal("wrong unread preview or count")
	}
	if other.counts.Unread("#linux") != 1 || v.counts.Unread("#linux") != 2 {
		t.Fatal("opening catch up changed badges")
	}
	cfg.CatchUpMode = "exclude"
	s.loadCatchUp(cfg)
	s.refreshTree()
	if len(p.rows) != 2 || p.rows[0].view != other {
		t.Fatal("excluded channel or highlight order")
	}
	test.Tap(p.tabs["Mentions"])
	if len(p.rows) != 2 {
		t.Fatal("expected highlight and query", p.rows)
	}
	test.Tap(p.tabs["Unread"])
	p.list.Select(0)
	if s.active.view != other || other.target != "#linux" || s.pane != "" || other.counts.Unread("#linux") != 0 || v.input.Text != "keep draft" {
		t.Fatal("jump lost target, draft or read state")
	}
	cfg.CatchUpMode = "only"
	cfg.CatchUpChannels = nil
	s.loadCatchUp(cfg)
	if s.catchCount() != 0 {
		t.Fatal("empty inclusion list showed traffic")
	}
}

func TestDesktopSavedAndSearch(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	s.loadCatchUp(core.ThemeSettings{})
	v.timestamps = true
	v.addLine("#go", chatLine{Author: "mira", Text: "release notes"}, false)
	v.addLine("#go", chatLine{Author: "alex", Text: "release details"}, false)
	v.ensureBuffer("#linux", false)
	v.addLine("#linux", chatLine{Author: "mira", Text: "release https://example.org"}, true)
	v.render()
	box := v.feed.Objects[0].(*messageBox)
	if _, ok := any(box).(fyne.SecondaryTappable); ok {
		t.Fatal("unexpected message menu")
	}
	row := box.content.(*fyne.Container).Layout.(*ircRowLayout)
	test.Tap(row.timestamp.(*lineStamp))
	v.send("/saved")
	if s.review == nil || len(s.review.rows) != 1 || s.review.rows[0].line.Text != "release notes" {
		t.Fatal("saved list unavailable without catch up")
	}
	s.review.list.Select(0)
	if len(v.selRows) != 1 || v.selRows[0].line.Author != "mira" {
		t.Fatal("bookmark jump")
	}
	row = v.selRows[0].content.(*fyne.Container).Layout.(*ircRowLayout)
	test.Tap(row.timestamp.(*lineStamp))
	if len(s.reviewRows("Saved", "", true)) != 0 {
		t.Fatal("unsave")
	}
	test.Tap(row.nick.(*nickTag))
	if s.review == nil || s.review.query.Text != "from:mira" || len(s.review.rows) != 1 {
		t.Fatal("author filter")
	}
	s.review.query.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	v.send("/find release")
	p := s.review
	if p == nil || len(p.rows) != 2 {
		t.Fatal("buffer search")
	}
	p.query.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	if p.index != 1 {
		t.Fatal("keyboard navigation")
	}
	p.scope.SetSelectedIndex(1)
	p.query.SetText("from:MIRA in:#linux network:net has:link Release")
	if len(p.rows) != 1 || p.rows[0].ref.Buffer != "#linux" {
		t.Fatal("combined search", p.rows)
	}
	p.query.OnSubmitted(p.query.Text)
	if v.target != "#linux" || s.review != nil {
		t.Fatal("jump from search")
	}
	test.Tap(v.back)
	if s.review == nil || s.review.query.Text != p.query.Text || s.review.scope.SelectedIndex() != 1 {
		t.Fatal("return lost search filters")
	}
}
