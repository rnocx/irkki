package tui

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/remote"
)

// Connecting and disconnecting for someone who is not at this computer, such as
// a relay guest. Nothing here opens a dialog or moves the selection, and every
// refusal is a fixed code that is safe to send.
const (
	hostUnknown    = remote.HostUnknown
	hostBusyCode   = remote.HostBusyCode
	hostAlready    = remote.HostAlready
	hostChanged    = remote.HostChanged
	hostLocked     = remote.HostLocked
	hostNoPassword = remote.HostNoPassword
	hostStoreError = remote.HostStoreError
	hostNeedsCode  = remote.HostNeedsCode
	hostHasChild   = remote.HostHasChild
	hostOffline    = remote.HostOffline
	hostNoJoin     = remote.HostNoJoin
)

// How long to wait for the operating system's password store.
const hostStoreTimeout = 10 * time.Second

// hostTarget finds a network this computer can be told to connect, with the
// profile a connection would use. n is nil until it has been connected.
func (a *app) hostTarget(id string) (n *network, p core.Profile, ok bool) {
	for _, candidate := range a.networks {
		if id != "" && candidate.profile.ID == id && candidate != a.mentions && candidate != a.scriptsNet && candidate != a.windowsNet {
			n, p, ok = candidate, candidate.profile, true
		}
	}
	for _, saved := range a.profiles {
		if id != "" && saved.ID == id {
			p, ok = saved, true
			if n != nil && p.SSHSecret == "" && core.CredentialKey(n.profile, true) == core.CredentialKey(p, true) {
				p.SSHSecret = n.profile.SSHSecret
			}
		}
	}
	// A remote is another relay, and a bouncer's networks live and die with
	// their account.
	return n, p, ok && p.Backend != "irkki" && p.ParentID == ""
}

// hostSecret finds the secrets a connection needs without asking for them.
// remembered allows the password typed earlier in this session, which a
// disconnect forgets. done runs on the UI loop.
func (a *app) hostSecret(n *network, p core.Profile, remembered bool, done func(core.Profile, string, string)) {
	// A read can sit behind a system dialog, so there is only ever one.
	if a.credentialStorePending || a.hostReading {
		done(p, "", hostBusyCode)
		return
	}
	secret := ""
	if remembered && n != nil && core.CredentialKey(n.profile, false) == core.CredentialKey(p, false) {
		secret = n.secret
	}
	needPassword := secret == "" && p.RememberPassword
	needSSH := p.SSHSecret == "" && p.RememberSSH
	finish := func(passwordErr, sshErr error) {
		if secret == "" {
			secret = p.Password // written in config.toml
		}
		missing := passwordErr == nil || errors.Is(passwordErr, credentials.ErrNotFound)
		required := p.SASLUser != "" || p.Backend == "weechat" || core.IsInjectedBackend(p.Backend)
		switch {
		case lockedErr(passwordErr) || lockedErr(sshErr):
			done(p, "", hostLocked)
		case sshErr != nil, secret == "" && !missing:
			done(p, "", hostStoreError)
		case secret == "" && (required || needPassword):
			done(p, "", hostNoPassword)
		default:
			done(p, secret, "")
		}
	}
	if !needPassword && !needSSH {
		finish(nil, nil)
		return
	}
	store := a.keychain
	if store == nil {
		done(p, "", hostStoreError)
		return
	}
	type read struct {
		password, ssh       string
		passwordErr, sshErr error
	}
	result := make(chan read, 1)
	a.hostReading = true
	go func() {
		var r read
		if needPassword {
			r.password, r.passwordErr = store.Get(core.CredentialKey(p, false))
		}
		if needSSH {
			r.ssh, r.sshErr = store.Get(core.CredentialKey(p, true))
		}
		// Queued before the result, so the flag is clear when that arrives.
		a.post(func() { a.hostReading = false })
		result <- r
	}()
	go func() {
		select {
		case r := <-result:
			a.post(func() {
				if needPassword {
					secret = r.password
				}
				if needSSH {
					p.SSHSecret = r.ssh
				}
				finish(r.passwordErr, r.sshErr)
			})
		case <-time.After(hostStoreTimeout):
			a.post(func() { finish(errors.New("timed out"), errors.New("timed out")) })
		case <-a.ctx.Done():
		}
	}()
}

// hostChange resolves the secrets for one network and then runs act, unless the
// network changed while the password store was being read, or valid says the
// request no longer stands. act returns a code when it refuses.
func (a *app) hostChange(id string, remembered bool, valid func() bool, done func(string), act func(*network, core.Profile, string) string) {
	a.saveSettingsNow() // joined and closed buffers, into the saved profile
	n, p, ok := a.hostTarget(id)
	if !ok {
		done(hostUnknown)
		return
	}
	if a.hostChanging[id] {
		done(hostBusyCode)
		return
	}
	generation := 0
	if n != nil {
		generation = n.generation
	}
	if a.hostChanging == nil {
		a.hostChanging = map[string]bool{}
	}
	a.hostChanging[id] = true
	a.hostSecret(n, p, remembered, func(read core.Profile, secret, code string) {
		delete(a.hostChanging, id)
		if code != "" {
			done(code)
			return
		}
		// The profile can have been edited during the read.
		a.saveSettingsNow()
		now, fresh, ok := a.hostTarget(id)
		if !valid() || !ok || now != n || n != nil && n.generation != generation ||
			fresh.RememberPassword != p.RememberPassword || fresh.RememberSSH != p.RememberSSH || fresh.Password != p.Password ||
			core.CredentialKey(fresh, false) != core.CredentialKey(p, false) || core.CredentialKey(fresh, true) != core.CredentialKey(p, true) {
			done(hostChanged)
			return
		}
		// What was joined and closed since the profile was last saved.
		if n != nil {
			fresh.Channels = slices.Clone(n.profile.Channels)
			fresh.ClosedBuffers = maps.Clone(n.profile.ClosedBuffers)
		}
		if fresh.SSHSecret == "" {
			fresh.SSHSecret = read.SSHSecret
		}
		done(act(n, fresh, secret))
	})
}

func (a *app) hasChildren(parent *network) bool {
	return slices.ContainsFunc(a.networks, func(n *network) bool { return n.profile.ParentID == parent.profile.ID })
}

// hostConnect starts a connection and reports once it is under way. reconnect
// drops a live connection first.
func (a *app) hostConnect(id string, reconnect bool, valid func() bool, done func(string)) {
	n, _, ok := a.hostTarget(id)
	if ok && n != nil {
		live := n.status == "connected" || n.status == "connecting"
		if live && !reconnect {
			done(hostAlready)
			return
		}
		// Nobody here can type the next one-time code.
		if live && n.usedCode {
			done(hostNeedsCode)
			return
		}
	}
	a.hostChange(id, true, valid, done, func(n *network, p core.Profile, secret string) string {
		if n != nil && n.status == "connected" && n.profile.SSHSecret != "" && p.SSHSecret == "" {
			return hostNoPassword
		}
		// An edited bouncer account drops its networks, with what is typed in them.
		if n != nil && (n.profile.Bouncer != p.Bouncer || n.profile.Address != p.Address || n.profile.SASLUser != p.SASLUser) && a.hasChildren(n) {
			return hostHasChild
		}
		for dismissed := range a.dismissed {
			if dismissed == p.ID || strings.HasPrefix(dismissed, p.ID+"/") {
				delete(a.dismissed, dismissed)
			}
		}
		a.connectNetwork(p, secret, "", false)
		if n, _, ok := a.hostTarget(p.ID); ok && n != nil {
			// Nobody here asked, whatever an earlier attempt left behind.
			n.unattended, n.askCert = true, false
		}
		return ""
	})
}

// hostJoin joins a channel on a direct IRC connection.
func (a *app) hostJoin(id, channel string) string {
	n, _, ok := a.hostTarget(id)
	switch {
	case !ok:
		return hostUnknown
	case n == nil || n.status != "connected":
		return hostOffline
	// Only direct IRC, including a bouncer bound to one network.
	case n.irc == nil || n.profile.Backend != "" && n.profile.Backend != "irc" || n.profile.Bouncer != "" && n.profile.NetworkID == "":
		return hostNoJoin
	}
	a.reopenClosedBuffer(n, channel)
	client := n.irc
	// A refusal from the server shows in its buffer.
	go func() { _ = client.Join(channel) }()
	return ""
}

// hostDisconnect closes a connection, but only one that hostConnect could open
// again.
func (a *app) hostDisconnect(id string, valid func() bool, done func(string)) {
	n, _, ok := a.hostTarget(id)
	if ok {
		if n == nil || n.status == "" || n.status == "disconnected" {
			done(hostAlready)
			return
		}
		if n.usedCode {
			done(hostNeedsCode)
			return
		}
	}
	a.hostChange(id, false, valid, done, func(n *network, p core.Profile, secret string) string {
		// A disconnect forgets the password typed here. What is left must be
		// the one that worked.
		if n.secret != "" && secret != n.secret || n.profile.SSHSecret != "" && p.SSHSecret == "" {
			return hostNoPassword
		}
		// Disconnecting a bouncer drops its networks, with what is typed in them.
		if a.hasChildren(n) {
			return hostHasChild
		}
		a.disconnectNetwork(n)
		return ""
	})
}
