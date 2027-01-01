//go:build cgo && !ci

package gioui

import (
	"errors"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
)

// promptField is one labelled input of a prompt.
type promptField struct {
	label  string
	hint   string
	editor widget.Editor
}

// promptState is a small form overlay: used for the credential vault master
// password and for relay authenticator codes.
type promptState struct {
	title, text string
	fields      []*promptField
	action      string
	ok, cancel  widget.Clickable
	err         string
	// submit receives the field values. It runs on the UI goroutine under the
	// lock; a non-empty return keeps the prompt open and shows the message.
	submit func(values []string) string
	// cancelled runs when the prompt is dismissed.
	cancelled func()
	// waiting hears how the unlock prompt ended.
	waiting []func(ok bool)
}

func newField(label, hint string, secret bool) *promptField {
	f := &promptField{label: label, hint: hint}
	f.editor.SingleLine, f.editor.Submit = true, true
	if secret {
		f.editor.Mask = '•'
	}
	return f
}

// openPrompt shows p, or queues it behind the one on screen: whatever waits for
// an answer has to get one.
func (a *App) openPrompt(p *promptState) {
	if a.prompt != nil && a.prompt != p {
		a.queued = append(a.queued, p)
		return
	}
	a.prompt = p
	if len(p.fields) > 0 {
		a.focusTag = &p.fields[0].editor
	}
}

func (a *App) closePrompt(cancelled bool) {
	p := a.prompt
	a.prompt = nil
	a.wantFocus = true
	if cancelled && p != nil && p.cancelled != nil {
		p.cancelled()
	}
	if a.prompt == nil && len(a.queued) > 0 {
		next := a.queued[0]
		a.queued = a.queued[1:]
		a.openPrompt(next)
	}
}

func (a *App) submitPrompt() {
	p := a.prompt
	values := make([]string, len(p.fields))
	for i, f := range p.fields {
		values[i] = f.editor.Text()
	}
	if msg := p.submit(values); msg != "" {
		p.err = msg
		return
	}
	if a.prompt == p {
		a.closePrompt(false)
	}
}

func (a *App) layoutPrompt(gtx layout.Context) {
	p := a.prompt
	for i, f := range p.fields {
		for {
			ev, ok := f.editor.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				if i+1 < len(p.fields) {
					a.focusTag = &p.fields[i+1].editor
				} else {
					a.submitPrompt()
					a.quiet()
					return
				}
			}
		}
	}
	switch {
	case p.ok.Clicked(gtx):
		a.submitPrompt()
		return
	case p.cancel.Clicked(gtx):
		a.closePrompt(true)
		return
	}
	if a.modal(gtx, 460, 140, func(gtx layout.Context) layout.Dimensions {
		items := []layout.Widget{a.bold(16, a.col.Fg, p.title).Layout}
		if p.text != "" {
			items = append(items, spacer(0, 8), a.sans(13, a.col.Muted, p.text).Layout)
		}
		items = append(items, spacer(0, 12))
		for _, f := range p.fields {
			items = append(items, a.formRow(f.label, a.field(&f.editor, f.hint)))
		}
		items = append(items, func(gtx layout.Context) layout.Dimensions {
			if p.err == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 10}.Layout(gtx, a.sans(13, a.col.ANSI[1], p.err).Layout)
		}, func(gtx layout.Context) layout.Dimensions {
			return rightAlign(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(a.button(&p.cancel, "Cancel", false)),
					layout.Rigid(spacer(8, 0)),
					layout.Rigid(a.button(&p.ok, p.action, true)),
				)
			})
		})
		children := make([]layout.FlexChild, len(items))
		for i, it := range items {
			children[i] = layout.Rigid(it)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}) {
		a.closePrompt(true)
	}
}

// ---- credential store -----------------------------------------------------

// resolveStore opens the saved-password storage, off the UI goroutine. The
// result is cached. A *credentials.Vault means the encrypted-file store is in
// use and may need unlocking.
func (a *App) resolveStore() (credentials.Store, *credentials.Vault, error) {
	// Two callers must end up with one vault, or unlocking it opens only one.
	a.storeOnce.Lock()
	defer a.storeOnce.Unlock()
	a.mgr.Lock()
	store, vault, err := a.store, a.vault, a.storeErr
	a.mgr.Unlock()
	if store != nil || err != nil {
		return store, vault, err
	}
	s, v, err := core.ResolveCredentialStore()
	a.mgr.Lock()
	a.store, a.vault, a.storeErr = s, v, err
	a.mgr.Unlock()
	return s, v, err
}

// storeName says where passwords are saved, for labels.
func (a *App) storeName() string {
	if a.vault != nil {
		return "encrypted file"
	}
	return "system credential store"
}

// unlockVault asks for the master password (or creates the vault) and calls
// done with the outcome. A vault that is already open succeeds at once.
func (a *App) unlockVault(v *credentials.Vault, done func(ok bool)) {
	if v == nil || v.Unlocked() {
		done(true)
		return
	}
	// Several connections starting together ask once.
	if p := a.unlockPrompt; p != nil && (a.prompt == p || slices.Contains(a.queued, p)) {
		p.waiting = append(p.waiting, done)
		return
	}
	creating := !v.Exists()
	p := &promptState{title: "Unlock saved passwords", action: "Unlock",
		text:   "Your saved passwords are kept in an encrypted file. Enter its master password.",
		fields: []*promptField{newField("Master password", "master password", true)}}
	if creating {
		p.title, p.action = "Create a master password", "Create"
		p.text = "Saved passwords are kept in an encrypted file. Choose a master password for it."
		p.fields = append(p.fields, newField("Repeat password", "repeat password", true))
	}
	p.waiting = []func(bool){done}
	finished := false
	finish := func(ok bool) {
		if finished {
			return
		}
		finished = true
		for _, waiter := range p.waiting {
			waiter(ok)
		}
	}
	p.cancelled = func() { finish(false) }
	p.submit = func(values []string) string {
		if values[0] == "" || (creating && values[0] != values[1]) {
			return errors.New("enter matching, nonempty master passwords").Error()
		}
		// Key derivation is deliberately slow; do it off the UI goroutine.
		p.err = "Unlocking…"
		go func() {
			var err error
			if creating {
				err = v.Create(values[0])
			} else {
				err = v.Unlock(values[0])
			}
			a.update(func() {
				if err != nil {
					p.err = err.Error()
					return
				}
				if a.prompt == p {
					a.closePrompt(false)
					a.quiet()
				}
				finish(true)
			})
		}()
		return "Unlocking…"
	}
	a.unlockPrompt = p
	a.openPrompt(p)
}

// promptTOTP asks for a fresh authenticator code for a WeeChat relay.
func (a *App) promptTOTP(n *network) {
	if a.prompt != nil {
		return
	}
	p := &promptState{title: "WeeChat authentication", action: "Connect",
		text:   n.Label() + " asks for a one-time code from your authenticator app." + guestWarning(n.Profile),
		fields: []*promptField{newField("Fresh TOTP code", "6-digit code", false)}}
	p.cancelled = func() { n.NeedTOTP = false; n.Status = "Offline · authentication cancelled" }
	// What the code was asked for, which can change while it is being typed.
	profile, secret := n.Profile, n.Secret
	p.submit = func(values []string) string {
		code := strings.TrimSpace(values[0])
		if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
			return "Enter a six-digit code"
		}
		if a.mgr.Network(profile.ID) != n.Network || core.CredentialKey(n.Profile, false) != core.CredentialKey(profile, false) {
			return "This connection changed. Connect again."
		}
		a.mgr.Connect(profile, secret, code)
		return ""
	}
	n.NeedTOTP = false
	a.openPrompt(p)
}
