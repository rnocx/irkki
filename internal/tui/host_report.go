//go:build !noweb

package tui

import (
	"context"
	"slices"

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
