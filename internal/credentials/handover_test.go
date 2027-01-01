package credentials

import (
	"path/filepath"
	"testing"
)

func TestUnlockWithAHandedOverKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.enc")
	quick := KDF{Time: 1, Memory: 64, Threads: 1}
	first := NewVault(path)
	first.SetKDF(quick)
	if err := first.Create("master"); err != nil {
		t.Fatal(err)
	}
	if err := first.Set("k", "v"); err != nil {
		t.Fatal(err)
	}
	key, ok := first.Key()
	if !ok {
		t.Fatal("no key")
	}
	next := NewVault(path)
	if err := next.UnlockKey(key); err != nil {
		t.Fatal(err)
	}
	if got, err := next.Get("k"); err != nil || got != "v" {
		t.Fatal(got, err)
	}
	if err := next.ChangePassword("master", "other"); err != nil {
		t.Fatal(err)
	}
	if err := NewVault(path).UnlockKey(key); err == nil {
		t.Error("an old key opened the vault after the password changed")
	}
	first.Lock()
	if _, ok := first.Key(); ok {
		t.Error("a locked vault gave out a key")
	}
}
