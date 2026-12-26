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
	base := r.p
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
	if !draft && !heavy && sameProfile(base, p) {
		finish(true)
		return
	}
	if !heavy {
		a.commitProfile(base, p, secret, false, nil)
		finish(true)
		return
	}
	go func() {
		store, vault, err := a.resolveStore()
		a.update(func() {
			mine := c.loaded == id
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
					a.commitProfile(base, p, secret, true, store)
					finish(true)
				})
			default:
				if mine {
					c.unlock = nil
				}
				a.commitProfile(base, p, secret, true, store)
				finish(true)
			}
		})
	}()
}

// commitProfile applies a saved profile to the session and queues the write
// to config.toml (and, for passwords, the credential store).
func (a *App) commitProfile(old, p core.Profile, secret string, heavy bool, store credentials.Store) {
	c := &a.connect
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
	default:
		copyEdited(&n.Profile, p)
		n.saved = nil
	}
	if !a.mgr.Persist {
		return
	}
	pp, sec := p, secret
	a.saves.add(func() {
		var change *core.CredentialChange
		var err error
		if heavy {
			change, err = core.StageCredentials(store, old, &pp, &sec, false)
		}
		if err == nil {
			err = core.UpdateConfig(func(cfg *core.Config) error { mergeProfile(cfg, &pp); return nil })
			if change != nil {
				if err != nil {
					err = errors.Join(err, change.Rollback())
				} else {
					err = change.Commit()
				}
			}
		}
		a.update(func() {
			if c.loaded != p.ID {
				return
			}
			if err != nil {
				c.saveErr = "Not saved: " + err.Error()
				return
			}
			c.saveErr = ""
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

// mergeProfile writes p into the configuration, keeping the per-network
// buffer state the form does not edit.
func mergeProfile(cfg *core.Config, p *core.Profile) {
	for i, q := range cfg.Profiles {
		if q.ID == p.ID {
			p.BufferOrder, p.ClosedBuffers, p.HiddenBuffers = q.BufferOrder, q.ClosedBuffers, q.HiddenBuffers
			p.MutedBuffers, p.QuietBuffers, p.ReadMarkers = q.MutedBuffers, q.QuietBuffers, q.ReadMarkers
			p.NetworkSettings = q.NetworkSettings
			p.WeeChat = q.WeeChat
			p.Password = q.Password
			cfg.Profiles[i] = *p
			return
		}
	}
	cfg.Profiles = append(cfg.Profiles, *p)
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
