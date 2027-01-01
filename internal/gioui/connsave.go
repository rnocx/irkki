//go:build cgo && !ci

package gioui

import (
	"errors"
	"reflect"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/session"
)

// autosaveDelay is how long the form must sit still before it is saved.
const autosaveDelay = 600 * time.Millisecond

// shownErrs are the problems worth showing now. A new profile does not
// complain about the fields it has not been given yet.
func shownErrs(errs []formErr, draft bool) []formErr {
	if !draft {
		return errs
	}
	var out []formErr
	for _, e := range errs {
		if !e.empty {
			out = append(out, e)
		}
	}
	return out
}

// revalidate checks the form as it stands, for the inline messages.
func (a *App) revalidate() {
	c := &a.connect
	r, ok := a.connRow(c.loaded)
	if !ok {
		c.errList, c.errs = nil, nil
		return
	}
	_, errs := c.form.build(r.p, func(name string) bool { return a.nameTaken(name, c.loaded) })
	c.errList = errs
	c.errs = firstErrs(shownErrs(errs, r.n == nil))
}

// autosaveStep notices edits and saves them once the form has been still for
// autosaveDelay. It reports when it next wants to run, zero for never.
func (a *App) autosaveStep() (next time.Time) {
	c := &a.connect
	if c.loaded == "" {
		return time.Time{}
	}
	if sig := c.form.signature(); sig != c.sig {
		c.sig = sig
		c.dirty, c.dirtyAt, c.saveErr = true, c.now(), ""
		a.revalidate()
	}
	if !c.dirty {
		return time.Time{}
	}
	due := c.dirtyAt.Add(autosaveDelay)
	if c.now().Before(due) {
		return due
	}
	a.flushForm(false, nil)
	return time.Time{}
}

// autosaveTick is autosaveStep for a frame: it asks for another frame when a
// save is due.
func (a *App) autosaveTick(gtx layout.Context) {
	if due := a.autosaveStep(); !due.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: due})
	}
}

// needsStore reports whether saving touches the credential store.
func needsStore(old, p core.Profile, secret string) bool {
	return p.RememberPassword != old.RememberPassword || p.RememberSSH != old.RememberSSH ||
		(p.RememberPassword && secret != "") || (p.RememberSSH && p.SSHSecret != "")
}

func sameProfile(a, b core.Profile) bool { return reflect.DeepEqual(a, b) }

// flushForm saves the form now if it is valid and differs from what is
// saved. With prompt, a locked password file asks for its master password;
// without, the save waits behind an Unlock button. done, if set, learns
// whether the profile is saved (written, or queued to be).
func (a *App) flushForm(prompt bool, done func(ok bool)) {
	finish := func(ok bool) {
		if done != nil {
			done(ok)
		}
	}
	c := &a.connect
	r, ok := a.connRow(c.loaded)
	if !ok {
		finish(false)
		return
	}
	id := c.loaded
	draft := r.n == nil
	// Changed outside since the form was filled: what is in it is out of date.
	if !draft && differs(c.base, r.p) {
		a.loadForm(r.p)
		c.saveErr = reloaded
		finish(false)
		return
	}
	// A form nobody touched writes nothing, however it would rewrite what it
	// was filled with.
	written := !a.saveFailed[id] && (!a.mgr.Persist || a.onDisk[id])
	// A secret that isn't being saved leaves no mark on the signature, and a
	// write still queued means the form can't be called saved yet.
	if !draft && written && a.saving[id] == 0 && c.form.tr.secret.Text() == "" && c.form.signature() == c.clean {
		c.dirty = false
		finish(true)
		return
	}
	base := c.base
	p, errs := c.form.build(base, func(name string) bool { return a.nameTaken(name, id) })
	c.errList = errs
	c.errs = firstErrs(shownErrs(errs, draft))
	c.dirty = false
	c.sig = c.form.signature()
	if len(errs) > 0 {
		finish(false)
		return
	}
	secret := c.form.pass.Text()
	heavy := needsStore(base, p, secret)
	if !draft && written && !heavy && sameProfile(base, p) {
		finish(true)
		return
	}
	if !heavy {
		a.commitProfile(base, p, secret, c.sig, false, nil)
		finish(true)
		return
	}
	// The demo must not open the real password store.
	if a.demo {
		a.commitProfile(base, p, secret, c.sig, false, nil)
		finish(true)
		return
	}
	built := c.sig // typing may go on while the store opens
	go func() {
		store, vault, err := a.resolveStore()
		a.update(func() {
			mine := c.loaded == id
			// Opening the store takes a while, and the server may be removed
			// elsewhere meanwhile. Saving it then would bring it back.
			gone := func() bool {
				if draft || a.mgr.Network(id) != nil {
					return false
				}
				a.localNotice(p.Name + " was removed, so it was not saved.")
				finish(false)
				return true
			}
			lock := func(msg string) {
				if mine {
					c.unlock = vault
					if msg != "" {
						c.saveErr = msg
					}
				}
			}
			switch {
			case err != nil:
				if mine {
					c.saveErr = "Not saved: " + err.Error()
				}
				finish(false)
			case vault != nil && !vault.Unlocked() && !prompt:
				lock("")
				finish(false)
			case vault != nil && !vault.Unlocked():
				a.unlockVault(vault, func(ok bool) {
					if !ok {
						lock("Saved passwords are locked, so the password was not saved.")
						finish(false)
						return
					}
					if mine {
						c.unlock = nil
					}
					if gone() {
						return
					}
					a.commitProfile(base, p, secret, built, true, store)
					finish(true)
				})
			default:
				if mine {
					c.unlock = nil
				}
				if gone() {
					return
				}
				a.commitProfile(base, p, secret, built, true, store)
				finish(true)
			}
		})
	}()
}

// commitProfile applies a saved profile to the session and queues the write
// to config.toml (and, for passwords, the credential store).
// sig is the form's signature when p was built from it, or "" if it wasn't.
func (a *App) commitProfile(old, p core.Profile, secret, sig string, heavy bool, store credentials.Store) {
	// A saved relay is kept with its password, never as a profile.
	if p.Backend == "irkki" {
		return
	}
	c := &a.connect
	// A password written in the file is for the old server and account. The
	// form tidies some addresses, which alone doesn't make another server.
	if old.ID != "" && p.Password == old.Password {
		var f connForm
		f.load(old)
		if same, _ := f.build(old, nil); core.CredentialKey(same, false) != core.CredentialKey(p, false) {
			p.Password = ""
		}
	}
	n := a.netOf(a.mgr.Network(p.ID))
	switch {
	case n == nil:
		n = a.netOf(a.mgr.Add(p))
		if c.draft != nil && c.draft.ID == p.ID {
			c.draft = nil
		}
	case n.Phase() != session.PhaseOffline || n.RetryPaused():
		// The running session keeps its settings until it connects again.
		saved := p
		n.saved = &saved
		// Retries sign in with the one in memory, so a new password for the
		// same account goes there.
		if heavy && p.RememberPassword && secret != "" && core.CredentialKey(n.Profile, false) == core.CredentialKey(p, false) {
			n.Secret = secret
		}
	default:
		n.take(p)
		n.saved = nil
		// The one just saved replaces the one typed earlier.
		if heavy && p.RememberPassword && secret != "" {
			n.Secret = ""
		}
	}
	if c.loaded == p.ID {
		c.base = p
		if !a.mgr.Persist {
			c.clean = sig
		}
	}
	delete(a.saveFailed, p.ID)
	if !a.mgr.Persist {
		return
	}
	pp, sec := p, secret
	known := a.onDisk[p.ID]
	a.saving[p.ID]++
	a.saves.add(func() {
		var change *core.CredentialChange
		var err, left error
		// After a save that failed, this one is made from what the file holds,
		// so that edit isn't lost.
		old := old
		a.update(func() {
			if held, ok := a.unwritten[p.ID]; ok {
				old = held
			}
		})
		if heavy {
			change, err = core.StageCredentials(store, old, &pp, &sec, false)
		}
		if err == nil {
			err = core.UpdateConfig(func(cfg *core.Config) error { return writeProfile(cfg, old, pp, known) })
			if change != nil {
				if err != nil {
					err = errors.Join(err, change.Rollback())
				} else {
					// The profile is written by now, so this is a warning.
					left = change.Commit()
				}
			}
		}
		a.update(func() {
			a.saving[p.ID]--
			if left != nil {
				a.localNotice(p.Name + " was saved. " + left.Error())
			}
			if err != nil {
				a.saveFailed[p.ID] = true
				if c.loaded == p.ID {
					c.saveErr = "Not saved: " + err.Error()
				} else {
					a.localNotice(p.Name + " was not saved: " + err.Error())
				}
				switch {
				case errors.Is(err, errProfileGone), errors.Is(err, errProfileChanged):
					a.syncProfiles() // the file is what counts
				case known:
					a.unwritten[p.ID] = old
					if a.saving[p.ID] > 0 {
						break // a later save carries this edit too
					}
					// Memory was changed ahead of the write. It goes back, and what
					// was typed stays in the form for another try.
					if n := a.netOf(a.mgr.Network(p.ID)); n != nil {
						if n.saved != nil {
							before := old
							n.saved = &before
						} else {
							n.take(old)
						}
					}
					if c.loaded == p.ID {
						c.base = old
					}
				}
				return
			}
			a.onDisk[p.ID] = true
			delete(a.unwritten, p.ID)
			if c.loaded != p.ID {
				return
			}
			c.saveErr = ""
			untouched := c.form.signature() == sig
			defer func() {
				c.clean = sig
				if untouched {
					c.clean = c.form.signature()
				}
			}()
			// A password that is saved no longer needs to sit in its field.
			if heavy {
				if c.form.pass.Text() == secret {
					c.form.pass.SetText("")
				}
				if p.SSHSecret != "" && c.form.tr.secret.Text() == p.SSHSecret {
					c.form.tr.secret.SetText("")
				}
				c.sig = c.form.signature()
			}
		})
	})
}

// unlockSaved asks for the master password and saves what was waiting.
func (a *App) unlockSaved() {
	c := &a.connect
	v := c.unlock
	if v == nil {
		return
	}
	a.unlockVault(v, func(ok bool) {
		if ok {
			c.unlock = nil
			a.flushForm(true, nil)
		}
	})
}
