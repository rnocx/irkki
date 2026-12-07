package ui

import (
	"encoding/json"
	"github.com/rnocx/irkki/internal/core"
	"path/filepath"
	"testing"
	"time"
)

func TestDesktopAndTerminalShareProfilesWithoutLosingMetadata(t *testing.T) {
	s, v, _ := unifiedFixture(t)
	repo := core.Repository{Path: filepath.Join(t.TempDir(), "connections.json")}
	s.profileRepository = &repo
	legacy := []core.Profile{{ID: "one", Name: "Shared", Address: "irc.example:6697", Nick: "me"}}
	data, _ := json.Marshal(legacy)
	s.app.Preferences().SetString("connections", string(data))
	if e := v.reloadProfiles(); e != nil {
		t.Fatal(e)
	}
	terminal := core.CloneProfiles(v.profiles)
	terminal[0].BufferOrder = []string{"#go", "Server"}
	if _, e := repo.Merge(v.profileBase, terminal); e != nil {
		t.Fatal(e)
	}
	p := v.profiles[0]
	p.Name = "Desktop rename"
	if !v.storeProfile(p) {
		t.Fatal("desktop save failed")
	}
	p.Channels = []string{"#go"}
	if !v.storeProfile(p) {
		t.Fatal("second desktop save failed")
	}
	loaded, e := repo.Load()
	if e != nil || loaded[0].Name != "Desktop rename" || len(loaded[0].BufferOrder) != 2 || len(loaded[0].Channels) != 1 {
		t.Fatal("shared settings lost", loaded, e)
	}
}

func TestSharedMigrationAddsMissingLegacyProfilesOnlyOnce(t *testing.T) {
	s, v, _ := unifiedFixture(t)
	repo := core.Repository{Path: filepath.Join(t.TempDir(), "connections.json")}
	s.profileRepository = &repo
	if _, e := repo.Merge(nil, []core.Profile{{ID: "existing", Name: "Network", Address: "shared:6697"}}); e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal([]core.Profile{{ID: "existing", Name: "Old name", Address: "old:6697"}, {ID: "legacy", Name: "Network", Address: "legacy:6697"}})
	s.app.Preferences().SetString("connections", string(data))
	if e := v.reloadProfiles(); e != nil {
		t.Fatal(e)
	}
	if len(v.profiles) != 2 || v.profiles[0].Address != "shared:6697" || v.profiles[1].Name == "Network" {
		t.Fatal("migration overwrote shared settings or lost legacy profile", v.profiles)
	}
	base := core.CloneProfiles(v.profiles)
	if _, e := repo.Merge(base, base[:1]); e != nil {
		t.Fatal(e)
	}
	if e := v.reloadProfiles(); e != nil {
		t.Fatal(e)
	}
	if len(v.profiles) != 1 {
		t.Fatal("deleted legacy profile was resurrected")
	}
}

func TestDesktopLayoutAndReadMarkersAreSharedWithTerminal(t *testing.T) {
	s, v, _ := unifiedFixture(t)
	repo := core.Repository{Path: filepath.Join(t.TempDir(), "connections.json")}
	s.profileRepository = &repo
	if _, err := repo.Merge(nil, []core.Profile{{ID: "one", Name: "Shared"}}); err != nil {
		t.Fatal(err)
	}
	t1, t2 := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC), time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	v.profile = connectionProfile{ID: "one", Name: "Shared"}
	v.channels = []string{"Server", "#a", "#b"}
	v.hidden = map[string]bool{"#b": true}
	v.initTimeline()
	v.timeline.readTimes = map[string]time.Time{"#a": t1}
	v.saveBufferState()
	got, ok := repo.LoadBufferSettings("one", "")
	if !ok || len(got.Order) != 3 || !got.Hidden["#b"] || !got.Read["#a"].Equal(t1) {
		t.Fatalf("desktop did not write shared settings: %+v", got)
	}
	// The terminal frontend reads further and closes another buffer.
	if err := repo.SaveBufferSettings("one", "", core.BufferSettings{Order: got.Order, Hidden: got.Hidden, Closed: map[string]bool{"#c": true}, Read: map[string]time.Time{"#a": t2}}); err != nil {
		t.Fatal(err)
	}
	fresh := newView(v.app)
	t.Cleanup(fresh.w.Close)
	fresh.workspace = s
	fresh.profile = v.profile
	fresh.loadBufferState()
	fresh.initTimeline()
	if !fresh.closedBuffers[fresh.roster.Fold("#c")] || !fresh.hidden["#b"] || len(fresh.channels) != 3 {
		t.Fatalf("terminal layout not picked up: %v closed=%v hidden=%v", fresh.channels, fresh.closedBuffers, fresh.hidden)
	}
	if !fresh.timeline.readTimes["#a"].Equal(t2) {
		t.Fatalf("terminal read position not picked up: %v", fresh.timeline.readTimes)
	}
	// An older desktop save never moves the shared read position backwards.
	v.timeline.readTimes = map[string]time.Time{"#a": t1}
	v.saveBufferState()
	if after, _ := repo.LoadBufferSettings("one", ""); !after.Read["#a"].Equal(t2) {
		t.Fatalf("read position moved backwards: %v", after.Read)
	}
}
