package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestRepositoryMergesUnrelatedEditsAndRejectsConflicts(t *testing.T) {
	repo := Repository{filepath.Join(t.TempDir(), "connections.json")}
	base, err := repo.Merge(nil, []Profile{{ID: "one", Name: "Original", Address: "irc.example:6697", SSHSecret: "secret-canary", RelayTOTP: "code-canary"}})
	if err != nil {
		t.Fatal(err)
	}
	desktop := CloneProfiles(base)
	terminal := CloneProfiles(base)
	desktop[0].Name = "Renamed"
	terminal[0].BufferOrder = []string{"#go", "Server"}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); _, e := repo.Merge(base, desktop); errs <- e }()
	go func() { defer wg.Done(); _, e := repo.Merge(base, terminal); errs <- e }()
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	result, e := repo.Load()
	if e != nil || result[0].Name != "Renamed" || len(result[0].BufferOrder) != 2 {
		t.Fatalf("lost concurrent edit: %+v %v", result, e)
	}
	conflict := CloneProfiles(base)
	conflict[0].Name = "Other name"
	if _, e := repo.Merge(base, conflict); e == nil {
		t.Fatal("silently overwrote concurrent field")
	}
	raw, _ := os.ReadFile(repo.Path)
	if strings.Contains(string(raw), "canary") {
		t.Fatal("secret serialized")
	}
}

func TestRepositoryPersistsClearedFields(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	base := []Profile{{ID: "one", Name: "One", Reconnect: true, RememberPassword: true,
		RememberSSH: true, SASLUser: "alice", SSHHost: "ssh.example", SSHPort: 22,
		Channels: []string{"#go"}, ClosedBuffers: map[string]bool{"#old": true},
		NetworkSettings: map[string]BufferSettings{"network": {Order: []string{"#go"}}}}}
	want := []Profile{{ID: "one", Name: "One"}}
	for _, ext := range []string{".json", ".toml"} {
		t.Run(ext, func(t *testing.T) {
			merged, err := MergeProfiles(base, want, base)
			if err != nil || !reflect.DeepEqual(merged, want) {
				t.Fatalf("clear fields = %+v, %v", merged, err)
			}
			repo := Repository{filepath.Join(t.TempDir(), "connections"+ext)}
			if _, err := repo.Merge(nil, base); err != nil {
				t.Fatal(err)
			}
			if _, err := repo.Merge(base, want); err != nil {
				t.Fatal(err)
			}
			got, err := repo.Load()
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("saved clear = %+v, %v", got, err)
			}
		})
	}
}

func TestMergeClearPreservesUnrelatedEditsAndRejectsConflicts(t *testing.T) {
	base := []Profile{{ID: "one", Name: "One", SASLUser: "alice"}}
	cleared := CloneProfiles(base)
	cleared[0].SASLUser = ""
	disk := CloneProfiles(base)
	disk[0].Name = "Renamed"
	merged, err := MergeProfiles(base, cleared, disk)
	if err != nil || merged[0].SASLUser != "" || merged[0].Name != "Renamed" {
		t.Fatalf("unrelated edit lost: %+v, %v", merged, err)
	}
	disk[0].SASLUser = "bob"
	if _, err := MergeProfiles(base, cleared, disk); err == nil {
		t.Fatal("clear overwrote a concurrent edit")
	}
	if _, err := MergeProfiles(base, disk, cleared); err == nil {
		t.Fatal("edit overwrote a concurrent clear")
	}
	if _, err := MergeProfiles(base, cleared, cleared); err != nil {
		t.Fatalf("identical clears conflicted: %v", err)
	}
}
func TestRepositoryPreservesNewProfilesAndHandlesDelete(t *testing.T) {
	base := []Profile{{ID: "a", Name: "A"}}
	current := []Profile{{ID: "a", Name: "Edited"}}
	disk := []Profile{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}
	merged, e := MergeProfiles(base, current, disk)
	if e != nil || len(merged) != 2 {
		t.Fatal(merged, e)
	}
	merged, e = MergeProfiles(base, nil, disk)
	if e != nil || len(merged) != 1 || merged[0].ID != "b" {
		t.Fatal(merged, e)
	}
	if _, e := MergeProfiles(base, nil, []Profile{{ID: "a", Name: "Concurrent"}}); e == nil {
		t.Fatal("deleted externally edited profile")
	}
}
