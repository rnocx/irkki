//go:build !noweb

package tui

import (
	"context"
	"errors"
	"time"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/webbridge"
)

// certSeen is the server as it was when a guest was shown its certificate.
type certSeen struct{ profile core.Profile }

type certTarget struct {
	profile core.Profile
	code    string
}

// certServer is the saved server a guest's certificate request is about.
func (a *app) certServer(id string) certTarget {
	a.saveSettingsNow()
	p, ok := a.savedProfile(id)
	switch {
	case !ok:
		return certTarget{code: hostUnknown}
	case serverType(p) == "":
		return certTarget{code: serverUnsupported}
	}
	return certTarget{profile: p}
}

// HostCertificate reads a saved server's certificate for a relay guest. The
// handshake runs away from the screen, and no password is sent in it.
func (v *webView) HostCertificate(ctx context.Context, id string) (webbridge.Certificate, error) {
	var none webbridge.Certificate
	type start struct {
		certTarget
		dialled core.Profile
	}
	s, err := onHost(v, ctx, func(done func(start)) {
		a := v.app
		s := start{certTarget: a.certServer(id)}
		s.dialled = s.profile
		if n := a.openNetwork(id); n != nil && s.dialled.SSHSecret == "" {
			s.dialled.SSHSecret = n.profile.SSHSecret
		}
		store := a.keychain
		if s.code != "" || s.dialled.SSHSecret != "" || !s.dialled.RememberSSH || store == nil {
			done(s)
			return
		}
		// A read can sit behind a system dialog, so there is only ever one.
		if a.credentialStorePending || a.hostReading {
			s.code = hostBusyCode
			done(s)
			return
		}
		type read struct {
			secret string
			err    error
		}
		result, key := make(chan read, 1), core.CredentialKey(s.dialled, true)
		a.hostReading = true
		go func() {
			var r read
			r.secret, r.err = store.Get(key)
			// Queued before the result, so the flag is clear when that arrives.
			a.post(func() { a.hostReading = false })
			result <- r
		}()
		go func() {
			select {
			case r := <-result:
				a.post(func() {
					switch {
					case lockedErr(r.err):
						s.code = hostLocked
					case r.err != nil:
						s.code = hostStoreError
					}
					s.dialled.SSHSecret = r.secret
					done(s)
				})
			case <-time.After(hostStoreTimeout):
				a.post(func() { s.code = hostStoreError; done(s) })
			case <-a.ctx.Done():
			}
		}()
	})
	switch {
	case err != nil:
		return none, err
	case s.code != "":
		return webbridge.Certificate{Code: s.code}, nil
	case s.profile.CanPin() != nil:
		return webbridge.Certificate{Code: "no-tls"}, nil
	}
	short, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	report, err := inspectCertificate(short, s.dialled)
	if err != nil {
		// The reason can name local addresses and files, so it stays here.
		core.Debugf("relay: certificate of %s: %v", id, err)
		return webbridge.Certificate{Code: "cert-unreachable"}, nil
	}
	return webbridge.Certificate{Report: report, Pinned: s.profile.PinnedCertificate(), Seen: certSeen{s.profile}}, nil
}

// HostPin pins the certificate a guest was shown, if the server is still as it
// was then.
func (v *webView) HostPin(ctx context.Context, id string, seen any, f certpin.Fingerprint) (string, error) {
	before, ok := seen.(certSeen)
	return v.changePin(ctx, id, func(now core.Profile) (core.Profile, *certpin.Fingerprint, string) {
		// The route to the server counts too, not only its address.
		if !ok || !sameConnection(now, before.profile) || !core.SameTransport(now, before.profile) {
			return now, nil, hostChanged
		}
		return before.profile, &f, ""
	})
}

// HostUnpin removes a saved server's pin for a guest.
func (v *webView) HostUnpin(ctx context.Context, id string) (string, error) {
	return v.changePin(ctx, id, func(now core.Profile) (core.Profile, *certpin.Fingerprint, string) {
		if now.TLSPin == "" {
			return now, nil, "not-pinned"
		}
		return now, nil, ""
	})
}

// changePin saves what a guest asked for and notes it in the Irkki window.
func (v *webView) changePin(ctx context.Context, id string, decide func(core.Profile) (core.Profile, *certpin.Fingerprint, string)) (string, error) {
	return onHost(v, ctx, func(done func(string)) {
		a := v.app
		if a.serverSaving || a.hostChanging[id] {
			done("busy")
			return
		}
		if ctx.Err() != nil || v != a.nativeView || !a.native.server.Running() {
			done(serverSaveFailed)
			return
		}
		target := a.certServer(id)
		if target.code != "" {
			done(target.code)
			return
		}
		p, fingerprint, code := decide(target.profile)
		if code != "" {
			done(code)
			return
		}
		if err := a.setPin(p, fingerprint); err != nil {
			if errors.Is(err, errProfileMoved) {
				done(hostChanged)
			} else {
				done(serverSaveFailed)
			}
			return
		}
		note := "A relay guest removed the pinned certificate of " + clean(target.profile.Name)
		if fingerprint != nil {
			note = "A relay guest pinned a certificate for " + clean(target.profile.Name) + " · " + fingerprint.String()
		}
		a.consoleAdd(note)
		a.render()
		a.message(note)
		done("")
	})
}
