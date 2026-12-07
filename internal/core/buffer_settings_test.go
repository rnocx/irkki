package core

import (
	"path/filepath"
	"testing"
	"time"
)

func TestBufferSettingsRoundTripAndMonotonicReads(t *testing.T) {
	repo := Repository{Path: filepath.Join(t.TempDir(), "irkki", "connections.json")}
	if err := repo.SaveBufferSettings("p", "", BufferSettings{Order: []string{"#a"}}); err != nil {
		t.Fatalf("unsaved profile must be skipped: %v", err)
	}
	if _, err := repo.Merge(nil, []Profile{{ID: "p", Name: "Home"}}); err != nil {
		t.Fatal(err)
	}
	t1, t2 := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC), time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	if err := repo.SaveBufferSettings("p", "", BufferSettings{Order: []string{"Server", "#a"}, Closed: map[string]bool{"#x": true}, Hidden: map[string]bool{"#h": true}, Read: map[string]time.Time{"#a": t2}}); err != nil {
		t.Fatal(err)
	}
	// An older view must not move the read position backwards.
	if err := repo.SaveBufferSettings("p", "", BufferSettings{Order: []string{"Server"}, Read: map[string]time.Time{"#a": t1, "#b": t1}}); err != nil {
		t.Fatal(err)
	}
	got, ok := repo.LoadBufferSettings("p", "")
	if !ok || len(got.Order) != 1 || got.Closed != nil || !got.Read["#a"].Equal(t2) || !got.Read["#b"].Equal(t1) {
		t.Fatalf("%+v %v", got, ok)
	}
	if err := repo.SaveBufferSettings("p", "7", BufferSettings{Order: []string{"#c"}, Hidden: map[string]bool{"#d": true}}); err != nil {
		t.Fatal(err)
	}
	child, _ := repo.LoadBufferSettings("p", "7")
	if len(child.Order) != 1 || !child.Hidden["#d"] {
		t.Fatalf("child: %+v", child)
	}
	if top, _ := repo.LoadBufferSettings("p", ""); len(top.Order) != 1 || top.Order[0] != "Server" {
		t.Fatal("child settings overwrote the profile's own")
	}
	if _, ok := repo.LoadBufferSettings("missing", ""); ok {
		t.Fatal("missing profile reported found")
	}
}
