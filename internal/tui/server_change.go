package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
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

var serverType = remote.ServerType

var sameConnection = remote.SameConnection

var weechatAddress = remote.WeeChatAddress

// editedServer applies a change to a profile. old is empty for a new one.
func editedServer(old core.Profile, c webbridge.ServerChange, plain, guest bool) (core.Profile, string) {
	id := ""
	if old.ID == "" {
		id = fmt.Sprintf("tui-%d", nextID())
	}
	return remote.EditedServer(old, c, plain, guest, id)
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
	dropped := remote.DroppedKey(old, p)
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
				next := remote.CopyServerEdit(a.profiles[i], p, c.Join != nil)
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
	keys := remote.ServerKeys(old)
	store := a.keychain
	if len(keys) > 0 && store == nil {
		done(hostStoreError)
		return
	}
	a.serverSaving = true
	a.writes.Add(1)
	go func() {
		// Nothing is removed while its password can't be.
		for _, key := range keys {
			if _, err := store.Get(key); err != nil && !errors.Is(err, credentials.ErrNotFound) {
				a.writes.Done()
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
		a.writes.Done()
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
