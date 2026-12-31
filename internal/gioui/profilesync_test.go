//go:build cgo && !ci

package gioui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
)

// syncApp is a window with one saved server, loaded as at start.
func syncApp(t *testing.T, profiles ...core.Profile) *App {
	t.Helper()
	a, _ := clockApp(t, profiles...)
	a.mgr.Lock()
	for _, p := range profiles {
		a.onDisk[p.ID] = true
	}
	a.mgr.Unlock()
	return a
}

// outside changes the file as the terminal client or a relay guest would.
func outside(t *testing.T, change func([]core.Profile) []core.Profile) {
	t.Helper()
	err := core.UpdateConfig(func(cfg *core.Config) error { cfg.Profiles = change(cfg.Profiles); return nil })
	if err != nil {
		t.Fatal(err)
	}
}

func moveTo(address string) func([]core.Profile) []core.Profile {
	return func(p []core.Profile) []core.Profile {
		p[0].Address, p[0].SASLUser, p[0].PublicOnly, p[0].RememberPassword, p[0].Password = address, "", true, false, ""
		return p
	}
}

func syncNow(a *App) {
	a.mgr.Lock()
	a.syncProfiles()
	a.mgr.Unlock()
	a.saves.wait()
}

var saved = core.Profile{ID: "p1", Name: "One", Address: "irc.one.example:6697", Nick: "a", SASLUser: "a", Password: "plain-text"}

// Closing an untouched form, or editing after an outside change, never writes
// the old server back.
func TestOutsideChangeIsNotUndone(t *testing.T) {
	for _, synced := range []bool{false, true} {
		a := syncApp(t, saved)
		a.mgr.Lock()
		a.openConnect("p1")
		a.mgr.Unlock()
		outside(t, moveTo("irc.moved.example:6697"))
		if synced {
			syncNow(a)
		}
		a.mgr.Lock()
		a.closeConnect()
		a.mgr.Unlock()
		if got := savedProfiles(t, a); got[0].Address != "irc.moved.example:6697" || !got[0].PublicOnly {
			t.Fatal("undone by closing", synced, got[0])
		}
		a.mgr.Lock()
		a.openConnect("p1")
		a.connect.form.nick.SetText("other")
		a.connect.dirty = true
		a.flushForm(false, nil)
		a.mgr.Unlock()
		got := savedProfiles(t, a)[0]
		if got.Address != "irc.moved.example:6697" || !got.PublicOnly || got.Password != "" {
			t.Fatal("undone by editing", synced, got)
		}
		// Once followed, the edit goes through. Unfollowed, it is refused.
		if (got.Nick == "other") != synced {
			t.Fatal("nickname", synced, got.Nick)
		}
		a.saves.wait()
		a.mgr.Lock()
		if n := a.netOf(a.mgr.Network("p1")); n.Profile.Address != "irc.moved.example:6697" {
			t.Fatal("memory kept the old address", synced, n.Profile.Address)
		}
		a.mgr.Unlock()
	}
}

func TestRemovedElsewhereStaysRemoved(t *testing.T) {
	a := syncApp(t, saved, core.Profile{ID: "p2", Name: "Two", Address: "irc.two.example:6697", Nick: "a"})
	a.mgr.Lock()
	a.openConnect("p1")
	a.connect.form.nick.SetText("other")
	a.connect.dirty = true
	a.mgr.Unlock()
	outside(t, func(p []core.Profile) []core.Profile { return p[1:] })
	a.mgr.Lock()
	a.flushForm(false, nil)
	a.mgr.Unlock()
	a.saves.wait()
	if got := savedProfiles(t, a); len(got) != 1 || got[0].ID != "p2" {
		t.Fatal("came back", got)
	}
	// Not at once, then once it has stayed away.
	syncNow(a)
	syncNow(a)
	a.mgr.Lock()
	if a.mgr.Network("p1") == nil {
		t.Fatal("removed on reads close together")
	}
	a.mgr.Unlock()
	absentFor = 0
	t.Cleanup(func() { absentFor = configPoll })
	syncNow(a)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.mgr.Network("p1") != nil {
		t.Fatal("still listed")
	}
}

func TestAddedElsewhereAppears(t *testing.T) {
	a := syncApp(t, saved)
	outside(t, func(p []core.Profile) []core.Profile {
		return append(p, core.Profile{ID: "p2", Name: "Two", Address: "irc.two.example:6697", Nick: "a"})
	})
	syncNow(a)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.mgr.Network("p2") == nil || a.mgr.Network("p1") == nil {
		t.Fatal("not listed")
	}
}

// Neither a password typed earlier nor one written in the file follows the
// server to another address.
func TestPasswordsStayWithTheirAddress(t *testing.T) {
	a := syncApp(t, saved)
	a.mgr.Lock()
	n := a.netOf(a.mgr.Network("p1"))
	n.Secret = "typed earlier"
	a.mgr.Unlock()
	outside(t, moveTo("irc.moved.example:6697"))
	syncNow(a)
	a.mgr.Lock()
	if n.Secret != "" || n.Profile.Password != "" || n.Profile.Address != "irc.moved.example:6697" {
		t.Fatal("followed", n.Secret, n.Profile.Password, n.Profile.Address)
	}
	// And an edit made here.
	n.Secret = "typed again"
	a.openConnect("p1")
	n.Profile.Password, a.connect.base.Password = "plain-text", "plain-text"
	a.connect.form.server.SetText("irc.third.example")
	a.connect.dirty = true
	a.flushForm(false, nil)
	if n.Secret != "" || n.Profile.Password != "" {
		t.Fatal("followed an edit", n.Secret, n.Profile.Password)
	}
	a.mgr.Unlock()
}

func TestDeleteTakesThePasswords(t *testing.T) {
	p := core.Profile{ID: "p1", Name: "One", Address: "irc.one.example:6697", Nick: "a", SASLUser: "a", RememberPassword: true}
	v := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	if err := v.Create("a long master password"); err != nil {
		t.Fatal(err)
	}
	if err := v.Set(core.CredentialKey(p, false), "secret"); err != nil {
		t.Fatal(err)
	}
	a := syncApp(t, p)
	child := core.ChildProfile(p, "p1/child", "1", "net")
	outside(t, func(list []core.Profile) []core.Profile { return append(list, child) })
	// Locked: nothing goes.
	v.Lock()
	if _, err := removeProfile("p1", v, nil); err == nil {
		t.Fatal("deleted with the passwords out of reach")
	}
	if got := savedProfiles(t, a); len(got) != 2 {
		t.Fatal("changed", got)
	}
	if err := v.Unlock("a long master password"); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.store, a.vault = v, v
	a.openConnect("p1")
	a.deleteConn()
	a.mgr.Unlock()
	// The store is found off the UI goroutine, then the write is queued.
	waitFor(t, a, "the deletion", func() bool { return a.mgr.Network("p1") == nil })
	if got := savedProfiles(t, a); len(got) != 0 {
		t.Fatal("left behind", got)
	}
	if _, err := v.Get(core.CredentialKey(p, false)); !errors.Is(err, credentials.ErrNotFound) {
		t.Fatal("password left", err)
	}
}

func TestGuestWarning(t *testing.T) {
	p := core.Profile{Address: "wss://evil.example.org/x/irc.owner.example.com:9001/api", PublicOnly: true}
	if got := guestWarning(p); got != " A relay guest chose this address. What you type is sent to wss://evil.example.org." {
		t.Fatal(got)
	}
	p.PublicOnly = false
	if guestWarning(p) != "" {
		t.Fatal("warned about an address of one's own")
	}
}

// Typing and a change from outside, met before the autosave: the form is
// reloaded, so what it shows is what Connect would use.
func TestStaleFormIsReloaded(t *testing.T) {
	a := syncApp(t, saved)
	a.mgr.Lock()
	a.openConnect("p1")
	a.connect.form.nick.SetText("half")
	a.connect.dirty = true
	a.mgr.Unlock()
	outside(t, moveTo("irc.moved.example:6697"))
	syncNow(a)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if got := a.connect.form.server.Text(); got != "irc.moved.example" || a.connect.saveErr != reloaded {
		t.Fatal(got, a.connect.saveErr)
	}
}

// Looking at a profile rewrites nothing, and tidying its address doesn't drop a
// password written in the file.
func TestOpeningConnectionsWritesNothing(t *testing.T) {
	p := core.Profile{ID: "p1", Name: "Team", Backend: "injected-api", Address: "https://injected-irc.com/api/v1", Nick: "a", Password: "token"}
	a := syncApp(t, p)
	a.mgr.Lock()
	a.openConnect("p1")
	a.closeConnect()
	a.mgr.Unlock()
	if got := savedProfiles(t, a)[0]; got.Password != "token" || got.Address != p.Address {
		t.Fatal(got)
	}
	a.mgr.Lock()
	a.openConnect("p1")
	a.connect.form.nick.SetText("other")
	a.connect.dirty = true
	a.flushForm(false, nil)
	a.mgr.Unlock()
	if got := savedProfiles(t, a)[0]; got.Password != "token" || got.Nick != "other" {
		t.Fatal(got)
	}
}

// A write that fails keeps what was typed, and the next try saves it.
func TestFailedSaveIsTriedAgain(t *testing.T) {
	a := syncApp(t, saved)
	path, err := core.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.openConnect("p1")
	if err := os.WriteFile(path, []byte("not = [toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.connect.form.nick.SetText("other")
	a.connect.dirty = true
	a.flushForm(false, nil)
	a.mgr.Unlock()
	a.saves.wait()
	a.mgr.Lock()
	if a.connect.saveErr == "" || a.connect.form.nick.Text() != "other" || a.netOf(a.mgr.Network("p1")).edited().Nick != "a" {
		t.Fatal(a.connect.saveErr, a.connect.form.nick.Text())
	}
	a.mgr.Unlock()
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.closeConnect()
	a.mgr.Unlock()
	if got := savedProfiles(t, a)[0]; got.Nick != "other" || got.Password != "plain-text" {
		t.Fatal(got)
	}
}

func TestEmptyFileRemovesNothing(t *testing.T) {
	a := syncApp(t, saved)
	path, err := core.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	syncNow(a)
	syncNow(a)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.mgr.Network("p1") == nil {
		t.Fatal("removed")
	}
}

func TestPasswordReadForAnOldAddressIsNotUsed(t *testing.T) {
	a := syncApp(t, saved)
	a.mgr.Lock()
	n := a.netOf(a.mgr.Network("p1"))
	read := n.edited()
	if !a.stillSaved(n, read) {
		t.Fatal("refused an unchanged connection")
	}
	a.mgr.Unlock()
	outside(t, moveTo("irc.moved.example:6697"))
	syncNow(a)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.stillSaved(n, read) {
		t.Fatal("moved")
	}
}

// An SSH secret that isn't saved still reaches the profile that connects.
func TestUnsavedSSHSecretIsUsed(t *testing.T) {
	p := core.Profile{ID: "p1", Name: "One", Address: "irc.one.example:6697", Nick: "a", SSHHost: "jump", SSHAuth: "password", SSHKnownHosts: "known"}
	a := syncApp(t, p)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.openConnect("p1")
	a.connect.form.tr.secret.SetText("ssh pw")
	a.flushForm(true, nil)
	if got := a.netOf(a.mgr.Network("p1")).edited().SSHSecret; got != "ssh pw" {
		t.Fatalf("secret %q", got)
	}
}

// Changing something back while the first change is still being written is a
// change of its own.
func TestRevertDuringAWrite(t *testing.T) {
	a := syncApp(t, saved)
	a.mgr.Lock()
	a.openConnect("p1")
	release := make(chan struct{})
	a.saves.add(func() { <-release })
	for _, nick := range []string{"b", "a"} {
		a.connect.form.nick.SetText(nick)
		a.connect.dirty = true
		a.flushForm(false, nil)
	}
	a.mgr.Unlock()
	close(release)
	if got := savedProfiles(t, a)[0]; got.Nick != "a" {
		t.Fatal(got.Nick)
	}
}

// A new server whose first write fails keeps what was typed.
func TestNewServerSurvivesAFailedWrite(t *testing.T) {
	a := syncApp(t, saved)
	path, err := core.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not = [toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.newConn()
	id := a.connect.loaded
	a.connect.form.name.SetText("Two")
	a.connect.form.server.SetText("irc.two.example")
	a.connect.dirty = true
	a.flushForm(false, nil)
	a.mgr.Unlock()
	a.saves.wait()
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network(id))
	if n == nil || n.edited().Name != "Two" || n.edited().Address == "" || a.connect.saveErr == "" {
		t.Fatal("lost", n, a.connect.saveErr)
	}
}
