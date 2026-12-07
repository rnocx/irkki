package credentials

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Cheap settings: the real cost would make every test take a second.
var testKDF = KDF{Time: 1, Memory: 8, Threads: 1}

func newTestVault(t *testing.T) *Vault {
	t.Helper()
	v := NewVault(filepath.Join(t.TempDir(), "sub", "credentials.enc"))
	v.SetKDF(testKDF)
	return v
}

func TestVaultRoundTripAcrossReopen(t *testing.T) {
	v := newTestVault(t)
	if v.Exists() {
		t.Fatal("exists before create")
	}
	if err := v.Create("master"); err != nil {
		t.Fatal(err)
	}
	if err := v.Set("a", "one"); err != nil {
		t.Fatal(err)
	}
	if err := v.Set("b", "two"); err != nil {
		t.Fatal(err)
	}
	if err := v.Set("a", "three"); err != nil {
		t.Fatal(err)
	}
	if err := v.Delete("b"); err != nil {
		t.Fatal(err)
	}
	w := NewVault(v.Path())
	if _, err := w.Get("a"); !errors.Is(err, ErrLocked) {
		t.Fatalf("locked Get = %v", err)
	}
	if err := w.Unlock("master"); err != nil {
		t.Fatal(err)
	}
	if got, err := w.Get("a"); err != nil || got != "three" {
		t.Fatalf("a = %q, %v", got, err)
	}
	if _, err := w.Get("b"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted key = %v, want ErrNotFound", err)
	}
	if err := w.Delete("never-there"); err != nil {
		t.Fatalf("deleting a missing key: %v", err)
	}
}

func TestVaultRejectsWrongPasswordAndLocksOut(t *testing.T) {
	v := newTestVault(t)
	v.Create("right")
	v.Set("k", "secret")
	w := NewVault(v.Path())
	if err := w.Unlock("wrong"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password = %v", err)
	}
	if w.Unlocked() {
		t.Fatal("unlocked by a wrong password")
	}
	if err := w.Set("x", "y"); !errors.Is(err, ErrLocked) {
		t.Fatalf("Set while locked = %v", err)
	}
	if err := w.Delete("k"); !errors.Is(err, ErrLocked) {
		t.Fatalf("Delete while locked = %v", err)
	}
	v.Lock()
	if _, err := v.Get("k"); !errors.Is(err, ErrLocked) {
		t.Fatalf("Get after Lock = %v", err)
	}
}

func TestVaultFileIsPrivateAndHoldsNoPlaintext(t *testing.T) {
	v := newTestVault(t)
	v.Create("master")
	v.Set("freenode:account:abc", "hunter2-very-secret")
	raw, err := os.ReadFile(v.Path())
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"hunter2", "freenode", "master"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("file contains %q", leak)
		}
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(v.Path())
		if st.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v, want 0600", st.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(v.Path()))
	if len(entries) != 2 {
		t.Errorf("leftover files: %v", entries)
	}
}

func TestVaultDetectsTampering(t *testing.T) {
	v := newTestVault(t)
	v.Create("master")
	v.Set("k", "secret")
	raw, _ := os.ReadFile(v.Path())
	for name, edit := range map[string]func(*envelope){
		"ciphertext": func(e *envelope) { e.Data[0] ^= 1 },
		"salt":       func(e *envelope) { e.Salt[0] ^= 1 },
		"cost":       func(e *envelope) { e.Time++ },
		"nonce":      func(e *envelope) { e.Nonce[0] ^= 1 },
	} {
		var env envelope
		json.Unmarshal(raw, &env)
		edit(&env)
		out, _ := json.Marshal(env)
		path := filepath.Join(t.TempDir(), "c.enc")
		os.WriteFile(path, out, 0o600)
		if err := NewVault(path).Unlock("master"); err == nil {
			t.Errorf("%s: tampered file opened", name)
		}
	}
	// Absurd cost settings are refused rather than allocated.
	var env envelope
	json.Unmarshal(raw, &env)
	env.Memory = 1 << 30
	out, _ := json.Marshal(env)
	path := filepath.Join(t.TempDir(), "c.enc")
	os.WriteFile(path, out, 0o600)
	if err := NewVault(path).Unlock("master"); err == nil || errors.Is(err, ErrWrongPassword) {
		t.Errorf("huge memory request = %v", err)
	}
	os.WriteFile(path, []byte("not json"), 0o600)
	if err := NewVault(path).Unlock("master"); err == nil {
		t.Error("garbage opened")
	}
}

func TestVaultNeverOverwritesAndNonceChanges(t *testing.T) {
	v := newTestVault(t)
	v.Create("master")
	if err := v.Create("other"); err == nil {
		t.Fatal("Create replaced an existing vault")
	}
	if err := newTestVault(t).Create(""); err == nil {
		t.Fatal("empty master password accepted")
	}
	read := func() envelope {
		raw, _ := os.ReadFile(v.Path())
		var e envelope
		json.Unmarshal(raw, &e)
		return e
	}
	v.Set("k", "1")
	first := read()
	v.Set("k", "1")
	second := read()
	if string(first.Nonce) == string(second.Nonce) {
		t.Error("nonce reused between writes")
	}
	if string(first.Salt) != string(second.Salt) {
		t.Error("salt changed without a password change")
	}
}

func TestVaultChangePassword(t *testing.T) {
	v := newTestVault(t)
	v.Create("old")
	v.Set("k", "secret")
	before, _ := os.ReadFile(v.Path())
	if err := v.ChangePassword("nope", "new"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current password = %v", err)
	}
	if err := v.ChangePassword("old", ""); err == nil {
		t.Fatal("empty new password accepted")
	}
	if err := v.ChangePassword("old", "new"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(v.Path())
	var a, b envelope
	json.Unmarshal(before, &a)
	json.Unmarshal(after, &b)
	if string(a.Salt) == string(b.Salt) {
		t.Error("salt was not renewed")
	}
	if err := NewVault(v.Path()).Unlock("old"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("old password still works: %v", err)
	}
	w := NewVault(v.Path())
	if err := w.Unlock("new"); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.Get("k"); got != "secret" {
		t.Errorf("secret lost: %q", got)
	}
	v.Lock()
	if err := v.ChangePassword("new", "x"); !errors.Is(err, ErrLocked) {
		t.Errorf("locked change = %v", err)
	}
}

func TestVaultFailedWriteKeepsMemoryConsistent(t *testing.T) {
	v := newTestVault(t)
	v.Create("master")
	v.Set("k", "old")
	dir := filepath.Dir(v.Path())
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions differ")
	}
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err := v.Set("k", "new"); err == nil {
		t.Fatal("write into a read-only folder succeeded")
	}
	if got, _ := v.Get("k"); got != "old" {
		t.Errorf("failed write changed memory: %q", got)
	}
	w := NewVault(v.Path())
	w.Unlock("master")
	if got, _ := w.Get("k"); got != "old" {
		t.Errorf("failed write changed the file: %q", got)
	}
}

func TestVaultIsAStore(t *testing.T) {
	var _ Store = (*Vault)(nil)
}

func TestVaultConcurrentInstancesPreserveEdits(t *testing.T) {
	v := newTestVault(t)
	if err := v.Create("master"); err != nil {
		t.Fatal(err)
	}
	w := NewVault(v.Path())
	if err := w.Unlock("master"); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 2)
	go func() { errs <- v.Set("first", "one") }()
	go func() { errs <- w.Set("second", "two") }()
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	// Delete a key absent from this instance's original snapshot.
	if err := v.Delete("second"); err != nil {
		t.Fatal(err)
	}
	if err := w.Set("third", "three"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChangePassword("master", "new"); err != nil {
		t.Fatal(err)
	}
	reopened := NewVault(v.Path())
	if err := reopened.Unlock("new"); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"first": "one", "third": "three"} {
		if got, err := reopened.Get(key); err != nil || got != want {
			t.Fatalf("%s = %q, %v", key, got, err)
		}
	}
	if _, err := reopened.Get("second"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted key restored: %v", err)
	}
}

func TestVaultRejectsStaleKeyAfterPasswordRotation(t *testing.T) {
	for _, operation := range []string{"set", "delete", "rotate"} {
		t.Run(operation, func(t *testing.T) {
			v := newTestVault(t)
			if err := v.Create("old"); err != nil {
				t.Fatal(err)
			}
			if err := v.Set("keep", "secret"); err != nil {
				t.Fatal(err)
			}
			w := NewVault(v.Path())
			if err := w.Unlock("old"); err != nil {
				t.Fatal(err)
			}
			if err := v.ChangePassword("old", "new"); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(v.Path())
			if err != nil {
				t.Fatal(err)
			}
			switch operation {
			case "set":
				err = w.Set("stale", "value")
			case "delete":
				err = w.Delete("keep")
			case "rotate":
				err = w.ChangePassword("old", "other")
			}
			if !errors.Is(err, ErrLocked) || w.Unlocked() {
				t.Fatalf("stale instance was not locked: %v", err)
			}
			after, err := os.ReadFile(v.Path())
			if err != nil || string(after) != string(before) {
				t.Fatalf("stale operation changed vault: %v", err)
			}
			if err := w.Unlock("new"); err != nil {
				t.Fatal(err)
			}
			if got, err := w.Get("keep"); err != nil || got != "secret" {
				t.Fatalf("secret lost: %q, %v", got, err)
			}
		})
	}
}

func TestVaultSimultaneousCreationHasOneWinner(t *testing.T) {
	v := newTestVault(t)
	w := NewVault(v.Path())
	w.SetKDF(testKDF)
	start := make(chan struct{})
	errs := make(chan error, 2)
	go func() { <-start; errs <- v.Create("first") }()
	go func() { <-start; errs <- w.Create("second") }()
	close(start)
	wins := 0
	for range 2 {
		if <-errs == nil {
			wins++
		}
	}
	if wins != 1 || v.Unlocked() == w.Unlocked() {
		t.Fatalf("creation winners = %d, unlocked = %t/%t", wins, v.Unlocked(), w.Unlocked())
	}
	winner, password := v, "first"
	if w.Unlocked() {
		winner, password = w, "second"
	}
	if err := winner.Set("key", "value"); err != nil {
		t.Fatal(err)
	}
	if err := NewVault(v.Path()).Unlock(password); err != nil {
		t.Fatalf("winner's vault lost: %v", err)
	}
}

func TestVaultKDFChangeAppliesOnlyOnRotation(t *testing.T) {
	v := newTestVault(t)
	if err := v.Create("old"); err != nil {
		t.Fatal(err)
	}
	v.SetKDF(KDF{Time: 2, Memory: 8, Threads: 1})
	if err := v.Set("key", "value"); err != nil {
		t.Fatal(err)
	}
	if err := NewVault(v.Path()).Unlock("old"); err != nil {
		t.Fatalf("cost change corrupted existing key: %v", err)
	}
	if err := v.ChangePassword("old", "new"); err != nil {
		t.Fatal(err)
	}
	w := NewVault(v.Path())
	if err := w.Unlock("new"); err != nil || w.keyKDF.Time != 2 {
		t.Fatalf("new cost not applied: %+v, %v", w.keyKDF, err)
	}
}
