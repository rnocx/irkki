//go:build cgo && !ci

package gioui

import (
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// A profile written by hand may spell out backend = "irc". The Connections
// window has to treat it as the bouncer it is, and saving it must keep both
// keys: they are part of the key a saved password is filed under.
func TestHandWrittenIRCBackendKeepsBouncer(t *testing.T) {
	for _, bouncer := range []string{"soju", "znc", ""} {
		for _, edit := range []bool{true, false} {
			old := core.Profile{ID: "p1", Name: "Home", Address: "irc.example.org:6697",
				Nick: "alex", SASLUser: "alex", Backend: "irc", Bouncer: bouncer}
			a, now := clockApp(t, old)
			a.mgr.Lock()
			a.openConnect("p1")
			want := map[string]string{"": "IRC", "soju": "soju", "znc": "ZNC"}[bouncer]
			if got := connKinds[a.connect.form.kind].tag; got != want {
				t.Errorf("bouncer=%q: shown as %s", bouncer, got)
			}
			if edit {
				a.connect.form.nick.SetText("alexander")
				a.autosaveStep()
				*now = now.Add(time.Second)
				a.autosaveStep()
			} else {
				a.closeConnect()
			}
			a.mgr.Unlock()
			got := savedProfiles(t, a)[0]
			if got.Bouncer != bouncer || got.Backend != "irc" {
				t.Errorf("bouncer=%q edit=%v: saved backend=%q bouncer=%q", bouncer, edit, got.Backend, got.Bouncer)
			}
			if core.CredentialKey(got, false) != core.CredentialKey(old, false) {
				t.Errorf("bouncer=%q edit=%v: the saved password's key changed", bouncer, edit)
			}
			if edit && got.Nick != "alexander" {
				t.Errorf("bouncer=%q: the edit was not saved: %q", bouncer, got.Nick)
			}
		}
	}
}

// A hand-written "irc" backend gets the same login checks as an empty one, and
// picking another type in the form still replaces it.
func TestIRCBackendLoginChecksAndTypeChange(t *testing.T) {
	p := core.Profile{ID: "p1", Name: "Home", Address: "irc.example.org:6697", Nick: "alex", SASLUser: "alex", Backend: "irc", Bouncer: "soju"}
	if errs := connectErrors(p, "", false); len(errs) != 1 || errs[0].field != "pass" {
		t.Errorf("bouncer without a password: %v", errs)
	}
	var f connForm
	f.load(p)
	f.kind = 2 // ZNC
	if got, errs := f.build(p, nil); len(errs) > 0 || got.Backend != "" || got.Bouncer != "znc" {
		t.Errorf("changed type: backend=%q bouncer=%q %v", got.Backend, got.Bouncer, errs)
	}
}
