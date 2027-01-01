//go:build cgo && !ci

package gioui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/session"
)

// /server adds, edits and removes this computer's saved servers, with the same
// rules as in the terminal.

const here = "this computer"

var (
	errServerChanged = errors.New(remote.HostChanged)
	errServerName    = errors.New(remote.ServerNameTaken)
	errStoreRead     = errors.New("saved passwords can't be read")
)

// serverChange is one change on its way to the configuration.
type serverChange struct {
	remote.ServerRequest
	old, p core.Profile // old is empty for a new server
	name   string       // as shown in answers
	asked  selection    // where the command was typed
}

// savedServers are this computer's servers that /server works on.
func (a *App) savedServers() []*network {
	return slices.DeleteFunc(a.profileNetworks(), func(n *network) bool {
		return n.Parent != nil || remote.ServerType(n.edited()) == ""
	})
}

// serverCommand is /server typed here, not for a host.
func (a *App) serverCommand(line string, words []string) {
	asked := a.sel
	r, problem := remote.ParseServer(words)
	if problem != "" {
		// Kept to be corrected. It stays out of history, see sensitiveLine.
		a.input.SetText(line)
		a.report(a.serverHint(problem))
		return
	}
	say := func(lines ...string) { a.answerAt(asked, lines) }
	a.consoleAdd(remote.Echo("/server", words))
	if r.Verb != "list" && (a.demo || !a.mgr.Persist) {
		say("The demo saves no servers.")
		return
	}
	if r.Verb == "list" {
		rows := []string{"Servers on " + here}
		for _, n := range a.savedServers() {
			p := n.edited()
			state := "disconnected"
			if n.Status != "" {
				state = n.Status
			}
			rows = append(rows, fmt.Sprintf("%-20s %-8s %s  %s", scripthost.Clean(p.Name), remote.ServerType(p), scripthost.Clean(p.Address), scripthost.Clean(state)))
		}
		if len(rows) == 1 {
			rows = append(rows, "None saved")
		}
		say(rows...)
		return
	}
	if remote.CertVerb(r.Verb) {
		p, problem := a.serverByName(r.Target)
		switch {
		case problem != "":
			say(a.serverHint(problem))
		case r.Verb == "cert":
			a.showCertificate(p, say)
		case p.TLSPin == "":
			say(scripthost.Clean(p.Name) + " has no pinned certificate")
		default:
			a.setPin(p, nil)
		}
		return
	}
	c := serverChange{ServerRequest: r, asked: asked}
	if r.Verb == "add" {
		c.name = *r.Change.Name
		a.askServer(c)
		return
	}
	var found []core.Profile
	for _, n := range a.savedServers() {
		if p := n.edited(); strings.EqualFold(remote.OneSpaced(p.Name), r.Target) {
			found = append(found, p)
		}
	}
	switch len(found) {
	case 0:
		say(a.serverHint("No server by that name on " + here + " · /server list"))
	case 1:
		c.name, c.old = found[0].Name, found[0]
		c.Change.ProfileID = found[0].ID
		a.askServer(c)
	default:
		say("Several servers on " + here + " have that name · rename one first")
	}
}

// askServer asks for the password or the confirmation a change needs.
func (a *App) askServer(c serverChange) {
	name := scripthost.Clean(c.name)
	switch {
	case c.Verb == "remove":
		d := &dialogState{title: "Remove " + name + " · " + here, width: 520,
			paras: []string{"Disconnect " + name + " and delete it, any networks inside it and its saved passwords from " + here + "?"}}
		d.actions = []*dlgAction{
			{label: "Cancel", primary: true, run: a.closeDialog},
			{label: "Remove", run: func() { a.closeDialog(); a.removeSavedServer(c) }},
		}
		a.openDialog(d)
	case c.Password || c.Change.Account != nil && *c.Change.Account != "" || c.Verb == "add" && c.Change.Type != "":
		label := "Password"
		if c.Change.Type == "injected" {
			label = "API token"
		}
		warning := ""
		if c.Change.Address == nil {
			warning = strings.TrimSpace(guestWarning(c.old))
		}
		a.openPrompt(&promptState{title: label + " for " + name + " · saved on " + here, action: "Save", text: warning,
			fields: []*promptField{newField(label, "", true)},
			submit: func(values []string) string {
				if values[0] == "" {
					return "Enter the " + strings.ToLower(label)
				}
				password := values[0]
				c.Change.Password = &password
				a.changeServer(c)
				return ""
			}})
	default:
		a.changeServer(c)
	}
}

// serverRefused answers with why nothing was saved.
func (a *App) serverRefused(c serverChange, code string) {
	a.answerAt(c.asked, []string{remote.ServerRefusal(code, here)})
}

// current is the profile a change was made from, if it still is as it was.
func (a *App) current(c serverChange) (*network, bool) {
	n := a.netOf(a.mgr.Network(c.old.ID))
	return n, n != nil && remote.SameConnection(n.edited(), c.old)
}

// changeServer saves an add or an edit.
func (a *App) changeServer(c serverChange) {
	// What the Connections form still holds goes first, or it would be lost or
	// overwrite this.
	if a.connect.loaded != "" && a.connect.dirty {
		a.flushForm(false, nil)
	}
	old := core.Profile{}
	if c.Verb == "edit" {
		n, ok := a.current(c)
		if !ok {
			a.serverRefused(c, remote.HostChanged)
			return
		}
		old, c.old = n.edited(), n.edited()
	}
	id := old.ID
	if id == "" {
		id = newProfileID()
	}
	p, code := remote.EditedServer(old, c.Change, c.Plain, false, id)
	if code == "" && p.Nick == "" {
		// The nickname used on the server saved last.
		for _, n := range a.savedServers() {
			if q := n.edited(); q.Nick != "" && q.Backend == "" {
				p.Nick = q.Nick
			}
		}
		if p.Nick == "" {
			code = remote.ServerNoNick
		}
	}
	if code == "" && a.nameTaken(p.Name, p.ID) && (old.ID == "" || !strings.EqualFold(p.Name, old.Name)) {
		code = remote.ServerNameTaken
	}
	if code != "" {
		a.serverRefused(c, code)
		return
	}
	c.p = p
	password := ""
	if c.Change.Password != nil {
		password = *c.Change.Password
	}
	dropped := remote.DroppedKey(old, p)
	a.withServerStore(c, password != "" || dropped != "", func(store credentials.Store) {
		a.writeServer(c, store, password, dropped)
	})
}

// withServerStore runs a change with the password store when it needs one, and
// claims the one change that may be under way.
func (a *App) withServerStore(c serverChange, needed bool, run func(credentials.Store)) {
	if a.serverSaving {
		a.serverRefused(c, remote.HostBusyCode)
		return
	}
	a.serverSaving = true
	// The regular sync leaves this profile alone meanwhile.
	id := c.old.ID
	if id == "" {
		id = c.p.ID
	}
	a.saving[id]++
	if !needed {
		run(nil)
		return
	}
	a.withStore(run, func(err error) {
		a.serverDone(c)
		code := storeCode(err)
		if a.vault != nil && !a.vault.Unlocked() {
			code = remote.HostLocked // the unlock was cancelled
		}
		a.serverRefused(c, code)
	})
}

func (a *App) serverDone(c serverChange) {
	a.serverSaving = false
	id := c.old.ID
	if id == "" {
		id = c.p.ID
	}
	a.saving[id]--
	// The regular sync skipped this profile meanwhile.
	a.syncProfiles()
}

func storeCode(err error) string {
	if errors.Is(err, credentials.ErrLocked) {
		return remote.HostLocked
	}
	return remote.HostStoreError
}

func nameTakenIn(profiles []core.Profile, name, id string) bool {
	return slices.ContainsFunc(profiles, func(p core.Profile) bool { return p.ID != id && strings.EqualFold(remote.OneSpaced(p.Name), name) })
}

// writeServer stages the password and writes the profile, off the UI goroutine
// and in order with the other writes.
func (a *App) writeServer(c serverChange, store credentials.Store, password, dropped string) {
	old, p := c.old, c.p
	a.saves.add(func() {
		var change *core.CredentialChange
		code := ""
		err := func() error {
			if dropped != "" {
				if store == nil {
					return errors.New("no store")
				}
				if _, err := store.Get(dropped); err != nil && !errors.Is(err, credentials.ErrNotFound) {
					return err
				}
			}
			var err error
			if store != nil {
				// The SSH secret held since connecting may have been replaced in
				// the store since, so the stored one is what moves on.
				if old.RememberSSH && p.RememberSSH {
					saved, err := store.Get(core.CredentialKey(old, true))
					if err != nil && !errors.Is(err, credentials.ErrNotFound) {
						return err
					}
					if err == nil {
						p.SSHSecret = saved
					}
				}
				change, err = core.StageCredentials(store, old, &p, &password, false)
			}
			return err
		}()
		if err != nil {
			code = storeCode(err)
		} else {
			err = core.UpdateConfig(func(cfg *core.Config) error {
				i := slices.IndexFunc(cfg.Profiles, func(q core.Profile) bool { return q.ID == p.ID })
				switch {
				case old.ID != "" && (i < 0 || !remote.SameConnection(cfg.Profiles[i], old)):
					return errServerChanged
				case nameTakenIn(cfg.Profiles, p.Name, p.ID) && (old.ID == "" || !strings.EqualFold(p.Name, old.Name)):
					return errServerName
				case i < 0:
					cfg.Profiles = append(cfg.Profiles, p)
				default:
					p = remote.CopyServerEdit(cfg.Profiles[i], p, c.Change.Join != nil)
					cfg.Profiles[i] = p
				}
				return nil
			})
			switch {
			case errors.Is(err, errServerChanged):
				code = remote.HostChanged
			case errors.Is(err, errServerName):
				code = remote.ServerNameTaken
			case err != nil:
				code = remote.ServerSaveFailed
			}
			if change != nil {
				if err != nil {
					_ = change.Rollback()
				} else if change.Commit() != nil {
					code = remote.ServerSecretLeft
				}
			}
		}
		a.update(func() {
			a.serverDone(c)
			// A password left behind still means the server was saved.
			if code != "" && code != remote.ServerSecretLeft {
				a.serverRefused(c, code)
				return
			}
			a.adoptServer(c, p)
			if code != "" {
				a.serverRefused(c, code)
				return
			}
			a.answerAt(c.asked, []string{serverSaved(c)})
		})
	})
}

// adoptServer brings the running connections up to what was just written.
func (a *App) adoptServer(c serverChange, p core.Profile) {
	given := c.Change.Password != nil && *c.Change.Password != ""
	n := a.netOf(a.mgr.Network(p.ID))
	switch {
	case n == nil:
		n = a.netOf(a.mgr.Add(p))
		n.Notice("Server", "Not connected. /connect "+p.Name+" connects it.")
	case n.Phase() != session.PhaseOffline || n.RetryPaused():
		next := n.edited()
		copyEdited(&next, p)
		next.Password = p.Password
		n.saved = &next
		n.Profile.Name = p.Name
		if c.Change.Join != nil {
			n.Profile.Channels = slices.Clone(p.Channels)
		}
		// Retries sign in with the password in memory.
		if given && core.CredentialKey(n.Profile, false) == core.CredentialKey(p, false) {
			n.Secret = *c.Change.Password
			for _, child := range a.mgr.Children(n.Network) {
				child.Secret = *c.Change.Password
			}
		}
	default:
		n.take(p)
		n.saved = nil
		if given {
			n.Secret = "" // the one just saved replaces the one typed earlier
		}
	}
	a.onDisk[p.ID] = true
	delete(a.saveFailed, p.ID)
	delete(a.unwritten, p.ID)
	if f := &a.connect; f.loaded == p.ID {
		typed := f.form.signature() != f.clean
		a.loadForm(n.edited())
		if typed {
			f.saveErr = reloaded
		}
	}
}

func serverSaved(c serverChange) string {
	name := scripthost.Clean(c.name)
	if c.Verb == "add" {
		return "Saved " + name + " on " + here + " · /connect " + name + " connects it"
	}
	text := "Saved " + name + " on " + here + " · a new address, nickname or account applies after /disconnect and /connect"
	if (c.Change.Address != nil || c.Change.Account != nil) && (c.Change.Password == nil || *c.Change.Password == "") {
		text += " · a password saved for the old one was not kept"
	}
	return text
}

// removeSavedServer disconnects a server and deletes it with its passwords.
func (a *App) removeSavedServer(c serverChange) {
	n, ok := a.current(c)
	if !ok {
		a.serverRefused(c, remote.HostChanged)
		return
	}
	c.old = n.edited()
	// The networks saved under a server keep passwords of their own.
	needed := len(remote.ServerKeys(c.old)) > 0
	if profiles, err := core.LoadProfiles(); err == nil {
		needed = needed || slices.ContainsFunc(profiles, func(p core.Profile) bool { return p.ParentID == c.old.ID && len(remote.ServerKeys(p)) > 0 })
	}
	a.withServerStore(c, needed, func(store credentials.Store) {
		a.saves.add(func() {
			code := ""
			keys, err := removeProfile(c.old.ID, store, &c.old)
			switch {
			case errors.Is(err, errServerChanged):
				code = remote.HostChanged
			case errors.Is(err, errStoreRead):
				code = storeCode(err)
			case err != nil:
				code = remote.ServerSaveFailed
			default:
				for _, key := range keys {
					if err := store.Delete(key); err != nil && !errors.Is(err, credentials.ErrNotFound) {
						code = remote.ServerSecretLeft
					}
				}
			}
			a.update(func() {
				a.serverDone(c)
				if code != "" && code != remote.ServerSecretLeft {
					a.serverRefused(c, code)
					return
				}
				a.dropServer(c.old.ID)
				if code != "" {
					a.serverRefused(c, code)
					return
				}
				a.answerAt(c.asked, []string{"Removed " + scripthost.Clean(c.name) + " from " + here})
			})
		})
	})
}

// dropServer closes a removed server without moving someone who is elsewhere.
func (a *App) dropServer(id string) {
	n := a.netOf(a.mgr.Network(id))
	if n == nil {
		return
	}
	if a.sel.net == n || a.sel.net != nil && a.sel.net.Parent == n.Network {
		a.leaveView(nil, consoleView, true)
	}
	delete(a.onDisk, id)
	delete(a.saveFailed, id)
	delete(a.unwritten, id)
	a.dropConn(id)
}

// serverHint names the command as it has to be typed in the current buffer.
func (a *App) serverHint(text string) string {
	if n := a.sel.net; n != nil && core.IsWeeChatBackend(n.Profile.Backend) {
		return strings.ReplaceAll(text, "/server ", "/irkki server ")
	}
	return text
}
