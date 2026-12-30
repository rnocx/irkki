package tui

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

var remoteAlias = regexp.MustCompile("^[A-Za-z0-9_-]{1,48}$")

// Store the destination and secret as one credential so changing a URL
// can never implicitly reuse the old host's password.
type remoteLogin struct {
	URL, Password string
	AllowPlain    bool
}

func (a *app) relayStoreReady() bool {
	if a.credentialStorePending || a.browser.storeFailed || a.keychain == nil {
		a.message("Relay requires available password storage")
		return false
	}
	if a.vault != nil && !a.vault.Unlocked() {
		a.message("Unlock saved passwords with /vault unlock first")
		return false
	}
	return true
}

func (a *app) remoteCommand(args []string) {
	const usage = "/remote add NAME URL [-allow-plain] | connect NAME | disconnect NAME | remove NAME"
	if len(args) < 2 || !remoteAlias.MatchString(args[1]) {
		a.message(usage)
		return
	}
	sub, name := strings.ToLower(args[0]), strings.ToLower(args[1])
	key := "irkki:remote:v1:" + name
	id := "remote:" + name
	if sub != "add" && len(args) != 2 {
		a.message(usage)
		return
	}
	if sub == "disconnect" || sub == "remove" || sub == "connect" {
		if a.remoteGeneration == nil {
			a.remoteGeneration = make(map[string]uint64)
		}
		a.remoteGeneration[name]++
	}
	if sub == "disconnect" {
		for _, n := range a.networks {
			if n.profile.ID == id && n.profile.Backend == "irkki" {
				a.disconnectNetwork(n)
				return
			}
		}
		a.message("Remote is not connected")
		return
	}
	if !a.relayStoreReady() {
		return
	}
	store := a.keychain
	switch sub {
	case "add":
		plain := len(args) == 4 && args[3] == "-allow-plain"
		if len(args) != 3 && !plain {
			a.message(usage)
			return
		}
		u, err := relayapi.Endpoint(args[2], plain)
		if err != nil {
			a.message(err.Error())
			return
		}
		form := tview.NewForm()
		var password string
		form.AddPasswordField("Relay password", "", 32, '*', func(s string) { password = s })
		form.AddButton("Save", func() {
			if len(password) < 12 || len(password) > 1024 {
				a.message("Use a relay password of 12–1024 bytes")
				return
			}
			a.dismiss()
			data, _ := json.Marshal(remoteLogin{u.String(), password, plain})
			go func() {
				err := store.Set(key, string(data))
				a.post(func() {
					if err != nil {
						a.message("Cannot save remote")
						return
					}
					a.message("Remote saved · /remote connect " + name)
				})
			}()
		}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
		title := "Save " + name + " · " + clean(u.String())
		if u.Scheme == "http" {
			title += " · UNENCRYPTED"
		}
		a.modal(title, form)
	case "connect":
		generation := a.remoteGeneration[name]
		go func() {
			data, err := store.Get(key)
			var login remoteLogin
			if err == nil {
				err = json.Unmarshal([]byte(data), &login)
			}
			a.post(func() {
				if generation != a.remoteGeneration[name] || !a.relayStoreReady() {
					return
				}
				if err != nil || login.Password == "" {
					a.message("Cannot load remote · /remote add " + name + " URL")
					return
				}
				a.connect(core.Profile{ID: id, Backend: "irkki", Name: name, Address: login.URL, DisableTLS: login.AllowPlain, Reconnect: true}, login.Password, "")
			})
		}()
	case "remove":
		for _, n := range a.networks {
			if n.profile.ID == id && n.profile.Backend == "irkki" {
				a.disconnectNetwork(n)
			}
		}
		go func() {
			err := store.Delete(key)
			a.post(func() {
				if err != nil {
					a.message("Cannot remove remote")
					return
				}
				a.message("Removed remote " + name)
			})
		}()
	default:
		a.message(usage)
	}
}

// Replace the bounded window on each revision. Never infer identity from
// channel names or timestamps, which may coincide on different networks.
func (a *app) irkkiState(n *network, data []byte) {
	var state relayapi.State
	if json.Unmarshal(data, &state) != nil {
		return
	}
	// A restarted listener can reuse numeric IDs. Scope the UI selection
	// and drafts to the specific listener that assigned them.
	bufferName := func(b relayapi.Buffer) string { return fmt.Sprintf("irkki.%s.%d.%d", state.Epoch, b.Network, b.ID) }
	present := map[string]bool{"Server": true}
	seen := make(map[relay.ID]bool)
	for _, b := range state.Buffers {
		present[bufferName(b)] = true
		seen[b.Binding()] = true
	}
	for id, name := range n.ids {
		if !seen[id] {
			n.state.Roster.ForgetRelayChannel(name)
			if present[name] {
				delete(n.ids, id)
				if n.scriptIDs != nil {
					n.scriptIDs.Delete(id)
				}
			} else {
				if a.selected == (selection{n, name}) {
					a.selectBuffer(selection{n, "Server"})
				}
				a.closeRelayBuffer(n, relay.Buffer{ID: id})
			}
		}
	}
	// Reconnect restores cached buffers before we receive the first
	// snapshot, when the current relay ID map is still empty.
	if a.selected.n == n && !present[a.selected.name] {
		a.selectBuffer(selection{n, "Server"})
	}
	n.state.Buffers = slices.DeleteFunc(n.state.Buffers, func(b *core.Buffer) bool { return !present[b.Name] })
	for _, b := range state.Buffers {
		name := bufferName(b)
		meta := relay.Buffer{ID: b.Binding(), Name: name, ShortName: clean(b.Name), LastRead: -1, Local: map[string]string{
			"type": "channel", "server": clean(b.Server), "server_id": fmt.Sprintf("%d.%d", b.Network, b.Group), "channel": clean(b.Name), "nick": clean(b.Nick),
		}}
		meta.Root.ID = 1
		for _, m := range b.Members {
			meta.Root.Nicks = append(meta.Root.Nicks, relay.Nick{Name: clean(m.Nick), Prefix: clean(m.Prefix), Visible: true})
		}
		a.relayBuffer(n, meta)
		buf := n.state.Buffer(name)
		buf.Topic = clean(b.Topic)
		entries := make([]core.Entry, 0, len(b.Lines))
		for _, line := range b.Lines {
			e := core.Entry{At: line.At, Text: line.Text, Unread: line.Unread && line.At.After(buf.ReadAt), Highlight: line.Highlight, SuppressAlert: true}
			if line.Mode {
				e.Kind = core.EventMode
			} else if line.Membership {
				e.Kind = core.EventJoin
			}
			entries = append(entries, e)
		}
		buf.ReplaceRemoteWindow(entries)
	}
	a.chatCache = nil
}
