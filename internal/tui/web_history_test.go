//go:build !noweb

package tui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/history"
	"github.com/rnocx/irkki/internal/webbridge"
)

func TestWebSavedHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := history.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1000, 0)
	for _, r := range []history.Record{
		{Profile: "profile-secret", Key: "#go", Text: "first", Author: "ann", At: at},
		{Profile: "profile-secret", Key: "#go", Text: "waves", Author: "bob", Action: true, At: at, Highlight: true},
		{Profile: "profile-secret", Key: "#go", Text: "live", At: at.Add(time.Second)},
		{Profile: "profile-secret", Key: "bob", Text: "private", At: at},
		{Profile: "other", Key: "#go", Text: "elsewhere", At: at},
	} {
		db.Add(r)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = history.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	v := &webView{Feed: webbridge.NewFeed(), store: func() *history.Store { return db }}
	defer v.Close()
	b := webbridge.Buffer{ID: 2, Target: 3, HistoryProfile: "profile-secret", HistoryKey: "#go", HasSaved: true, Lines: []webbridge.Line{{Text: "live", At: at.Add(time.Second), Unread: true}}}
	publish := func() { v.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{b}}}) }
	publish()
	get := func(target uint64, limit int) webbridge.Buffer {
		t.Helper()
		s, err := v.SavedView(t.Context(), 1, 2, target, limit)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(s)
		if err != nil || strings.Contains(string(data), "profile-secret") {
			t.Fatal("history keys exposed", err)
		}
		item, _ := s.Lookup(1, 2)
		return item
	}
	if item := get(3, 1); !item.HasSaved || len(item.Lines) != 2 || item.Lines[0].Text != "* bob waves" || !item.Lines[0].Highlight || item.UnreadDepth != 1 {
		t.Fatal(item)
	}
	if item := get(3, 100); item.HasSaved || len(item.Lines) != 3 || item.Lines[0].Text != "<ann> first" || item.Lines[2].Text != "live" {
		t.Fatal(item)
	}
	if len(get(4, 100).Lines) != 1 {
		t.Fatal("stale target")
	}
	b.Private = true
	publish()
	if len(get(3, 100).Lines) != 1 {
		t.Fatal("private history exposed")
	}
	b.Private = false
	publish()
	v.store = func() *history.Store { b.Target++; publish(); return db }
	if len(get(3, 100).Lines) != 1 {
		t.Fatal("history exposed after rebind")
	}
	v.store = func() *history.Store { return nil }
	if get(4, 100).HasSaved {
		t.Fatal("disabled history advertised after lookup")
	}
}

func TestWebThemeChangePublishes(t *testing.T) {
	a, _ := workflowFixture(t)
	a.palette = appearance.DefaultPalette
	v := a.startWebView()
	defer a.stopWebView()
	first := webSnapshot(t, v)
	a.palette.Accent.R++
	a.publishWebView()
	next := webSnapshot(t, v)
	if next.Revision <= first.Revision || next.Theme.Palette != a.palette || first.Theme.Palette == a.palette {
		t.Fatal("palette-only update lost")
	}
}
