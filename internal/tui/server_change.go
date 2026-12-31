package tui

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/webbridge"
)

// Adding, editing and removing saved servers, for /server here and for a relay
// guest. Every refusal is a fixed code that is safe to send.
const (
	serverNameTaken   = remote.ServerNameTaken
	serverBadName     = remote.ServerBadName
	serverBadAddress  = remote.ServerBadAddress
	serverBadNick     = remote.ServerBadNick
	serverBadJoin     = remote.ServerBadJoin
	serverBadAccount  = remote.ServerBadAccount
	serverNoNick      = remote.ServerNoNick
	serverUnsupported = remote.ServerUnsupported
	serverTunnelled   = remote.ServerTunnelled
	serverSaveFailed  = remote.ServerSaveFailed
	serverSecretLeft  = remote.ServerSecretLeft
	serverBadType     = remote.ServerBadType
	serverNeedsSecret = remote.ServerNeedsSecret
	serverNeedsTLS    = remote.ServerNeedsTLS
	serverNoAccount   = remote.ServerNoAccount
	serverNoChannels  = remote.ServerNoChannels
	serverNoNickname  = remote.ServerNoNickname
)

// serverType names the kind of saved server a profile is, or "" for one that
// /server leaves alone: a relay of your own, or a network inside another.
func serverType(p core.Profile) string {
	switch {
	case p.ParentID != "":
		return ""
	case p.Backend == "weechat" && p.Bouncer == "":
		return "weechat"
	case p.Backend == "injected-api" && p.Bouncer == "":
		return "injected"
	case p.Backend != "" && p.Backend != "irc":
		return ""
	case p.Bouncer == "soju" || p.Bouncer == "znc":
		return p.Bouncer
	case p.Bouncer == "":
		return "irc"
	}
	return ""
}

func plainWord(text string, limit int) bool {
	return text != "" && len(text) <= limit && !strings.ContainsFunc(text, func(r rune) bool { return r <= ' ' || r == 0x7f || r == ',' })
}

// serverAddress completes and checks host[:port]. A guest may only give a host
// name on the public internet.
func serverAddress(text string, plain, guest bool) (string, bool) {
	host, port, err := net.SplitHostPort(text)
	if err != nil {
		host, port = strings.Trim(text, "[]"), "6697"
		if plain {
			port = "6667"
		}
		if strings.Contains(host, ":") && net.ParseIP(host) == nil {
			return "", false
		}
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 || !plainWord(host, 253) || strings.ContainsAny(host, "/@?#%") || guest && !core.PublicHostName(host) {
		return "", false
	}
	return net.JoinHostPort(host, port), true
}

// weechatAddress completes a relay URL, or host[:port][/path], and says whether
// it is without TLS. plain is -notls. wasPlain is how the server is set now,
// which decides only when no scheme is typed.
func weechatAddress(text string, plain, wasPlain, guest bool) (string, bool, bool) {
	if !strings.Contains(text, "://") {
		scheme := "wss://"
		if plain || wasPlain {
			scheme = "ws://"
		}
		u, err := url.Parse(scheme + text)
		if err != nil || u.Hostname() == "" {
			return "", false, false
		}
		if u.Port() == "" {
			u.Host = net.JoinHostPort(u.Hostname(), "9001")
		}
		if u.Path == "" || u.Path == "/" {
			u.Path = "/api"
		}
		text = u.String()
	}
	u, err := url.Parse(text)
	if err != nil || !plainWord(text, 512) || u.Scheme != "ws" && u.Scheme != "wss" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || plain && u.Scheme != "ws" ||
		guest && (u.Scheme != "wss" || !core.PublicHostName(u.Hostname())) {
		return "", false, false
	}
	if port := u.Port(); port != "" {
		if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
			return "", false, false
		}
	}
	return u.String(), u.Scheme == "ws", true
}

func injectedAddress(text string, guest bool) (string, bool) {
	address, err := injected.NormalizeAddress(text, false)
	if err != nil {
		return "", false
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || guest && !core.PublicHostName(host) {
		return "", false
	}
	return address, true
}

// editedServer applies a change to a profile. old is empty for a new one.
func editedServer(old core.Profile, c webbridge.ServerChange, plain, guest bool) (core.Profile, string) {
	p := old
	adding := old.ID == ""
	kind := serverType(old)
	address := c.Address
	if adding {
		if kind = c.Type; kind == "" {
			kind = "irc"
		}
		if c.Name == nil || address == nil && kind != "injected" {
			return p, serverBadName
		}
		p = core.Profile{ID: fmt.Sprintf("tui-%d", nextID()), DisableTLS: plain, Reconnect: true, PublicOnly: guest}
		switch kind {
		case "irc":
		case "soju", "znc":
			p.Bouncer = kind
		case "weechat":
			p.Backend = kind
		case "injected":
			p.Backend = "injected-api"
			if address == nil {
				usual := "injected-irc.com:443"
				address = &usual
			}
		default:
			return p, serverBadType
		}
	} else if kind == "" {
		return p, serverUnsupported
	} else if c.Type != "" {
		return p, serverBadType
	}
	// Bouncers and IRC sign in with an account. The others have only a
	// password or token.
	accounts := kind == "irc" || kind == "soju" || kind == "znc"
	switch {
	case !accounts && c.Account != nil:
		return p, serverNoAccount
	case kind != "irc" && c.Join != nil:
		return p, serverNoChannels
	case kind == "weechat" && c.Nick != nil:
		return p, serverNoNickname
	case kind == "injected" && plain:
		return p, serverNeedsTLS
	}
	if c.Name != nil {
		name := oneSpaced(*c.Name)
		if name == "" || name != *c.Name || len(name) > 40 || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "/") {
			return p, serverBadName
		}
		p.Name = name
	}
	if address != nil {
		var next string
		var ok bool
		unencrypted := p.DisableTLS
		switch kind {
		case "weechat":
			next, unencrypted, ok = weechatAddress(*address, plain, old.DisableTLS && !guest, guest)
		case "injected":
			next, ok = injectedAddress(*address, guest)
		default:
			next, ok = serverAddress(*address, plain || old.DisableTLS && !guest, guest)
		}
		if !ok {
			return p, serverBadAddress
		}
		if next != old.Address && !adding {
			if guest {
				// The name would be looked up at the far end of a tunnel.
				if old.SSHHost != "" {
					return p, serverTunnelled
				}
				p.DisableTLS, p.TLSName, p.CAFile = false, "", ""
			}
			p.PublicOnly = guest
		}
		p.Address = next
		if kind == "weechat" {
			p.DisableTLS = unencrypted
		}
	}
	if c.Nick != nil {
		if !plainWord(*c.Nick, 32) || strings.ContainsAny(*c.Nick, ":!@") {
			return p, serverBadNick
		}
		p.Nick = *c.Nick
	}
	if c.Account != nil {
		if *c.Account != "" && (!plainWord(*c.Account, 64) || strings.Contains(*c.Account, ":") || kind != "irc" && strings.Contains(*c.Account, "/")) {
			return p, serverBadAccount
		}
		p.SASLUser = *c.Account
	}
	if c.Join != nil {
		if len(*c.Join) > 32 {
			return p, serverBadJoin
		}
		for _, channel := range *c.Join {
			if !isChannelName(channel) || !webbridge.ValidChannel(channel) {
				return p, serverBadJoin
			}
		}
		p.Channels = slices.Clone(*c.Join)
	}
	password := c.Password != nil && *c.Password != ""
	// A guest's password comes with its account, or an account saved here
	// could be paired with it and sent to the guest's address.
	if guest && password && accounts && c.Account == nil {
		return p, serverBadAccount
	}
	// A guest must bring what a new address or account signs in with.
	// Otherwise the next connect here would ask this computer's user for their
	// password and send it there.
	if guest && !password && (adding || p.Address != old.Address || p.SASLUser != old.SASLUser) {
		if kind != "irc" {
			return p, serverNeedsSecret
		}
		p.SASLUser = "" // plain IRC can do without one, and then nothing asks
	}
	switch {
	case (kind == "soju" || kind == "znc") && p.SASLUser == "":
		return p, serverBadAccount
	case adding && kind != "irc" && !password:
		return p, serverNeedsSecret
	case password && (accounts && p.SASLUser == "" || len(*c.Password) > 4096 || strings.ContainsAny(*c.Password, "\r\n\x00")):
		return p, serverBadAccount
	}
	if !accounts && p.Nick == "" {
		p.Nick = "irkki"
	}
	// A saved password belongs to the server and account it was typed for. It
	// is never carried over to another.
	switch {
	case password:
		p.RememberPassword, p.Password = true, ""
	case accounts && p.SASLUser == "" || p.Address != old.Address || p.SASLUser != old.SASLUser:
		p.RememberPassword, p.Password = false, ""
	}
	return p, ""
}

// nameTaken reports whether another server already goes by a name.
func (a *app) nameTaken(name, id string) bool {
	taken := func(p core.Profile) bool { return p.ID != id && strings.EqualFold(oneSpaced(p.Name), name) }
	return slices.ContainsFunc(a.profiles, taken) || slices.ContainsFunc(a.networks, func(n *network) bool { return taken(n.profile) })
}

func (a *app) savedProfile(id string) (core.Profile, bool) {
	i := slices.IndexFunc(a.profiles, func(p core.Profile) bool { return id != "" && p.ID == id })
	if i < 0 {
		return core.Profile{}, false
	}
	return a.profiles[i], true
}

func (a *app) openNetwork(id string) *network {
	for _, n := range a.networks {
		if id != "" && n.profile.ID == id {
			return n
		}
	}
	return nil
}

// sameConnection compares what decides where a connection goes and how it
// signs in. Read positions and the like change while a form is open.
func sameConnection(x, y core.Profile) bool {
	return x.Name == y.Name && x.Address == y.Address && x.Nick == y.Nick && x.SASLUser == y.SASLUser && x.DisableTLS == y.DisableTLS &&
		x.Backend == y.Backend && x.Bouncer == y.Bouncer && x.PublicOnly == y.PublicOnly && x.RememberPassword == y.RememberPassword &&
		x.Password == y.Password && x.TLSName == y.TLSName && x.CAFile == y.CAFile && x.SSHHost == y.SSHHost
}

func storeCode(err error) string {
	if lockedErr(err) {
		return hostLocked
	}
	return hostStoreError
}

// changeServer saves one change and calls done on the UI loop. valid, when set,
// says a relay guest's request still stands, and marks the change as a guest's.
// plain asks for a server without TLS, which only this computer may.
func (a *app) changeServer(c webbridge.ServerChange, plain bool, valid func() bool, done func(string)) {
	guest := valid != nil
	if a.credentialStorePending || a.hostReading || a.serverSaving || a.hostChanging[c.ProfileID] {
		done(hostBusyCode)
		return
	}
	a.saveSettingsNow()
	if !a.reloadProfiles() {
		done(serverSaveFailed)
		return
	}
	var old core.Profile
	if c.Verb != "add" {
		var found bool
		if old, found = a.savedProfile(c.ProfileID); !found {
			done(hostUnknown)
			return
		}
	}
	if c.Verb == "remove" {
		a.removeServer(old, valid, done)
		return
	}
	p, code := editedServer(old, c, plain, guest)
	switch {
	case code != "":
	case p.Nick == "":
		// The nickname used on the server saved last.
		for _, other := range a.profiles {
			if other.Nick != "" && other.Backend == "" {
				p.Nick = other.Nick
			}
		}
		if p.Nick == "" {
			code = serverNoNick
		}
	}
	if code == "" && a.nameTaken(p.Name, p.ID) && (old.ID == "" || !strings.EqualFold(p.Name, old.Name)) {
		code = serverNameTaken
	}
	if code != "" {
		done(code)
		return
	}
	password := ""
	if c.Password != nil {
		password = *c.Password
	}
	a.serverSaving = true
	store := a.keychain
	// A password that is about to be dropped must be one that can be deleted.
	dropped := ""
	if old.RememberPassword && (!p.RememberPassword || core.CredentialKey(old, false) != core.CredentialKey(p, false)) {
		dropped = core.CredentialKey(old, false)
	}
	if dropped != "" && store == nil {
		a.serverSaving = false
		done(hostStoreError)
		return
	}
	go func() {
		if dropped != "" {
			if _, err := store.Get(dropped); err != nil && !errors.Is(err, credentials.ErrNotFound) {
				a.post(func() { a.serverSaving = false; done(storeCode(err)) })
				return
			}
		}
		change, err := core.StageCredentials(store, old, &p, &password, false)
		if err != nil {
			a.post(func() { a.serverSaving = false; done(storeCode(err)) })
			return
		}
		code := ""
		// The password store can take a while, so everything is checked again
		// right before the profile is written. On the way out the check never
		// runs, and then nothing may be deleted.
		saved := false
		a.post(func() {
			a.saveSettingsNow()
			current, found := a.savedProfile(old.ID)
			switch {
			case valid != nil && !valid(), old.ID != "" && (!found || !sameConnection(current, old)):
				code = hostChanged
				return
			case old.ID == "" && a.nameTaken(p.Name, p.ID):
				code = serverNameTaken
				return
			}
			previous := core.CloneProfiles(a.profiles)
			if i := slices.IndexFunc(a.profiles, func(other core.Profile) bool { return other.ID == p.ID }); i >= 0 {
				// Only what was changed here goes onto what is saved now, so
				// read markers and buffer settings stay as they are.
				next := a.profiles[i]
				next.Name, next.Address, next.Nick, next.SASLUser = p.Name, p.Address, p.Nick, p.SASLUser
				next.DisableTLS, next.TLSName, next.CAFile, next.PublicOnly = p.DisableTLS, p.TLSName, p.CAFile, p.PublicOnly
				next.RememberPassword, next.Password = p.RememberPassword, p.Password
				if c.Join != nil {
					next.Channels = p.Channels
				}
				p = next
				a.profiles[i] = p
			} else {
				a.profiles = append(a.profiles, p)
			}
			// An open network writes its channels back on the next save.
			n := a.openNetwork(p.ID)
			var channels []string
			if n != nil {
				channels = n.profile.Channels
				if c.Join != nil {
					n.profile.Channels = slices.Clone(p.Channels)
				}
			}
			if err := a.commitProfiles(); err != nil {
				a.profiles, code = previous, serverSaveFailed
				if n != nil {
					n.profile.Channels = channels
				}
				return
			}
			saved = true
			if n != nil {
				n.profile.Name = p.Name
				// Or the next connect would use the password typed before.
				if c.Password != nil && *c.Password != "" && core.CredentialKey(n.profile, false) == core.CredentialKey(p, false) {
					n.secret = *c.Password
					for _, child := range a.networks {
						if child.profile.ParentID == p.ID {
							child.secret = *c.Password
						}
					}
				}
			}
		})
		if saved {
			if change.Commit() != nil {
				code = serverSecretLeft
			}
		} else {
			_ = change.Rollback()
		}
		a.post(func() {
			a.serverSaving = false
			a.render()
			done(code)
		})
	}()
}

// removeServer disconnects a server and deletes it with its saved passwords.
func (a *app) removeServer(old core.Profile, valid func() bool, done func(string)) {
	if serverType(old) == "" {
		done(serverUnsupported)
		return
	}
	var keys []string
	if old.RememberPassword {
		keys = append(keys, core.CredentialKey(old, false))
	}
	if old.RememberSSH {
		keys = append(keys, core.CredentialKey(old, true))
	}
	store := a.keychain
	if len(keys) > 0 && store == nil {
		done(hostStoreError)
		return
	}
	a.serverSaving = true
	go func() {
		// Nothing is removed while its password can't be.
		for _, key := range keys {
			if _, err := store.Get(key); err != nil && !errors.Is(err, credentials.ErrNotFound) {
				a.post(func() { a.serverSaving = false; done(storeCode(err)) })
				return
			}
		}
		code, removed := "", false
		a.post(func() {
			a.saveSettingsNow()
			current, found := a.savedProfile(old.ID)
			n := a.openNetwork(old.ID)
			switch {
			case valid != nil && !valid(), !found || !sameConnection(current, old):
				code = hostChanged
				return
			}
			previous := core.CloneProfiles(a.profiles)
			a.profiles = slices.DeleteFunc(a.profiles, func(p core.Profile) bool { return p.ID == old.ID || p.ParentID == old.ID })
			if err := a.commitProfiles(); err != nil {
				a.profiles, code = previous, serverSaveFailed
				return
			}
			removed = true
			if n != nil {
				a.dropServer(n)
			}
		})
		if removed {
			for _, key := range keys {
				if err := store.Delete(key); err != nil && !errors.Is(err, credentials.ErrNotFound) {
					code = serverSecretLeft
				}
			}
		}
		a.post(func() {
			a.serverSaving = false
			a.render()
			done(code)
		})
	}()
}

// dropServer closes a removed server, with the networks inside it, without disturbing what the person at
// this computer is doing elsewhere.
func (a *app) dropServer(n *network) {
	back, focus, typed := a.selected, a.ui.GetFocus(), a.input.GetText()
	// Closing moves the selection for a moment, which would drop the host that
	// input is switched to.
	target, generation, held := a.consoleTarget, a.targetGeneration, a.targetHeld
	part := func(m *network) bool {
		return m == n || m != nil && n.profile.ID != "" && m.profile.ParentID == n.profile.ID
	}
	elsewhere := back.n != nil && !part(back.n)
	if a.splitSelection.n != nil && part(a.splitSelection.n) {
		a.splitSelection, a.splitActive = selection{}, false
		a.relayout()
	}
	// Closing also passes through the first network, which can read as a jump
	// into the other pane and close it.
	split, active := a.splitSelection, a.splitActive
	if split.n != nil {
		a.splitSelection, a.splitActive = selection{}, false
		defer func() { a.splitSelection, a.splitActive = split, active; a.relayout(); a.render() }()
	}
	if elsewhere {
		a.consoleTarget = nil
		defer func() { a.consoleTarget, a.targetGeneration, a.targetHeld = target, generation, held; a.render() }()
	}
	if elsewhere {
		a.view(back).Draft = typed
	}
	a.closeNetwork(n)
	switch {
	case elsewhere:
		a.selectBuffer(back)
	case a.consoleShown():
		a.selectBuffer(a.consoleSelection())
		a.movedHome()
	}
	if focus != nil && a.pages.HasPage("dialog") {
		a.ui.SetFocus(focus)
	}
}
