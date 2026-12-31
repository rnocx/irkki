//go:build !noweb

package tui

import (
	"context"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/webbridge"
)

// HostList is /relay list for a guest. The browser gets nothing.
func (v *webView) HostList(ctx context.Context) ([]string, error) {
	a := v.app
	result := make(chan []string, 1)
	// The UI loop may be shutting down, so don't wait on it directly.
	go a.post(func() {
		if v != a.nativeView || !a.native.server.Running() {
			result <- nil
			return
		}
		cfg := a.native.config
		// Network filters are profile IDs, which stay on the host.
		cfg.Networks = slices.Clone(cfg.Networks)
		for i, id := range cfg.Networks {
			cfg.Networks[i] = a.networkName(id)
		}
		mode := "HTTP (unencrypted)"
		if cfg.Cert != "" {
			mode = "HTTPS"
		}
		settings, _ := core.LoadConfig()
		result <- relayRows(cfg, mode, "running", settings.RelayAutostart)
	})
	select {
	case rows := <-result:
		if rows == nil {
			return nil, webbridge.ErrTarget
		}
		return rows, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-a.ctx.Done():
		return nil, webbridge.ErrTarget
	}
}

func (a *app) networkName(id string) string {
	for _, n := range a.networks {
		if n.profile.ID == id {
			return clean(n.displayName())
		}
	}
	for _, p := range a.profiles {
		if p.ID == id {
			return clean(p.Name)
		}
	}
	return "one that isn't open"
}

// HostNetworks lists what a guest may connect and disconnect.
func (v *webView) HostNetworks(ctx context.Context) ([]webbridge.HostNetwork, error) {
	return onHost(v, ctx, func(done func([]webbridge.HostNetwork)) {
		a := v.app
		var ids []string
		for _, p := range a.profiles {
			ids = append(ids, p.ID)
		}
		for _, n := range a.networks {
			if !slices.Contains(ids, n.profile.ID) {
				ids = append(ids, n.profile.ID)
			}
		}
		list := []webbridge.HostNetwork{}
		for _, id := range ids {
			n, p, ok := a.hostTarget(id)
			if !ok {
				continue
			}
			state := "disconnected"
			switch {
			case n == nil:
			case n.status == "connected" || n.status == "connecting":
				state = n.status
			case strings.HasPrefix(n.status, "retry in "):
				state = "retrying"
			case n.status == "needs TOTP":
				state = "needs-code"
			}
			item := webbridge.HostNetwork{ProfileID: id, Name: clean(p.Name), State: state}
			if n != nil {
				item.Network = v.networks[n]
			}
			list = append(list, item)
		}
		done(list)
	})
}

// HostChange connects or disconnects a network for a guest and notes it in the
// Irkki window.
func (v *webView) HostChange(ctx context.Context, verb, id, channel string) (string, error) {
	return onHost(v, ctx, func(done func(string)) {
		a := v.app
		name := a.networkName(id)
		finish := func(code string) {
			if code == "" {
				// Not a.report: an open settings screen would take it for its own.
				note := "A relay guest asked to " + verb + " " + name
				if verb == "join" {
					note = "A relay guest joined " + clean(channel) + " on " + name
				}
				a.consoleAdd(note)
				a.render()
				a.message(note)
			}
			done(code)
		}
		// The guest can be removed, or the relay stopped, while the password
		// store is being read.
		valid := func() bool { return ctx.Err() == nil && v == a.nativeView && a.native.server.Running() }
		switch verb {
		case "connect", "reconnect":
			a.hostConnect(id, verb == "reconnect", valid, finish)
		case "join":
			finish(a.hostJoin(id, channel))
		case "disconnect":
			a.hostDisconnect(id, valid, finish)
		default:
			done(hostUnknown)
		}
	})
}

// onHost runs act on the UI loop for the terminal's own relay and waits for it
// to answer. The browser gets nothing.
func onHost[T any](v *webView, ctx context.Context, act func(done func(T))) (T, error) {
	a := v.app
	result := make(chan T, 1)
	refused := make(chan struct{})
	// The UI loop may be shutting down, so don't wait on it directly.
	go a.post(func() {
		if ctx.Err() != nil || v != a.nativeView || !a.native.server.Running() {
			close(refused)
			return
		}
		act(func(value T) { result <- value })
	})
	var none T
	select {
	case value := <-result:
		return value, nil
	case <-refused:
		return none, webbridge.ErrTarget
	case <-ctx.Done():
		return none, ctx.Err()
	case <-a.ctx.Done():
		return none, webbridge.ErrTarget
	}
}

// HostServer adds, edits or removes a saved server for a guest and notes it in
// the Irkki window.
func (v *webView) HostServer(ctx context.Context, change webbridge.ServerChange) (string, error) {
	return onHost(v, ctx, func(done func(string)) {
		a := v.app
		name := a.networkName(change.ProfileID)
		if change.Verb == "add" && change.Name != nil {
			name = clean(*change.Name)
			if change.Type != "" {
				name += " (" + clean(change.Type) + ")"
			}
		}
		// The guest can be removed, or the relay stopped, while the password
		// store is being read.
		valid := func() bool { return ctx.Err() == nil && v == a.nativeView && a.native.server.Running() }
		a.changeServer(change, false, valid, func(code string) {
			if code == "" || code == serverSecretLeft {
				note := "A relay guest asked to " + change.Verb + " the server " + name
				if change.Verb == "edit" && change.Address != nil {
					note += ", which moves it to another address"
				}
				a.consoleAdd(note)
				a.render()
				a.message(note)
			}
			done(code)
		})
	})
}
