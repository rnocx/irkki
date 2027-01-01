//go:build cgo && !ci && !noweb

package gioui

import (
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/remote"
)

// An edit of a server keeps the SSH secret the store holds now, which may be
// newer than the one read when it connected.
func TestServerEditKeepsTheStoredSSHSecret(t *testing.T) {
	a, _, _ := relayApp(t)
	old := core.Profile{ID: "s", Name: "s", Address: "irc.example.org:6697", Nick: "me", SSHHost: "jump.example.org", RememberSSH: true, SSHSecret: "ssh-old"}
	if err := core.UpdateConfig(func(cfg *core.Config) error { cfg.Profiles = append(cfg.Profiles, old); return nil }); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	store := a.store
	if err := store.Set(core.CredentialKey(old, true), "ssh-new"); err != nil {
		t.Fatal(err)
	}
	p := old
	p.Nick = "other"
	a.serverSaving = true
	a.saving[old.ID]++
	a.writeServer(serverChange{ServerRequest: remote.ServerRequest{Verb: "edit"}, old: old, p: p, name: "s"}, store, "", "")
	a.mgr.Unlock()
	until(t, a, "the save", func() bool { return !a.serverSaving })
	if got, err := store.Get(core.CredentialKey(old, true)); err != nil || got != "ssh-new" {
		t.Error("stored", got, err)
	}
}

// A server removed elsewhere while a save waited for the master password stays
// removed.
func TestSaveAfterUnlockDoesNotBringAServerBack(t *testing.T) {
	a, _, _ := relayApp(t)
	serve(t, a, "/server add one irc.example.org -nick=me", "Saved one")
	until(t, a, "the save", func() bool { return !a.serverSaving })
	p, ok := savedByName(t, "one")
	if !ok {
		t.Fatal("not saved")
	}
	a.mgr.Lock()
	v := a.vault
	v.Lock()
	a.openConnect(p.ID)
	a.connect.form.remember.Value = true
	a.connect.form.pass.SetText("hunter2secret")
	a.flushForm(true, nil)
	a.mgr.Unlock()
	until(t, a, "the question", func() bool { return a.prompt != nil })
	if err := core.UpdateConfig(func(cfg *core.Config) error { cfg.Profiles = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	// The sync drops a server only once it has been missing for a while.
	a.mgr.Lock()
	a.absent[p.ID] = time.Now().Add(-time.Hour)
	a.syncProfiles()
	a.mgr.Unlock()
	until(t, a, "the sync", func() bool { return a.mgr.Network(p.ID) == nil })
	answer(t, a, "a long master password")
	until(t, a, "the answer", func() bool { return a.prompt == nil })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.mgr.Network(p.ID) != nil {
		t.Error("added back")
	}
}
