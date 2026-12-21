package ui

import (
	"context"
	"crypto/tls"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/tunnel"
)

func profileTransport(p connectionProfile) (func(context.Context, string, string) (net.Conn, error), *tls.Config, error) {
	return core.Transport(p)
}

func sameTransport(a, b connectionProfile) bool { return core.SameTransport(a, b) }
func (v *view) stopConnectionChildren() {
	if v.workspace == nil {
		return
	}
	for _, n := range v.workspace.networks {
		if n.view.bouncerParent == v || n.view.relayOwner == v {
			child := n.view
			child.beginRecovery()
			if child.relayOwner != v {
				child.disconnectSession(true)
			}
			child.generation++
			child.ready = false
			child.client = nil
			child.cancelPreviews()
			child.cancelTransfers()
			child.roster = irc.NewRoster()
			child.suspendConnectionBuffers()
			child.setConnectionStatus("Disconnected · waiting for " + v.profile.Name)
			child.updateComposer()
			child.refreshMembers()
			v.workspace.refreshTab(child)
		}
	}
}
func (v *view) isRelay() bool {
	return v.profile.Backend == "weechat" || core.IsInjectedBackend(v.profile.Backend)
}
func safeRelayText(text string) bool { return !strings.ContainsAny(text, "\r\n\x00") }

func inheritTransport(parent connectionProfile, child *connectionProfile) {
	core.InheritTransport(parent, child)
}

func (v *view) testTunnelFromForm(address, host, port, key, known, mode, secret string, button *widget.Button, result *widget.Label) {
	target := strings.TrimSpace(address)
	if strings.Contains(target, "://") {
		u, err := url.Parse(target)
		if err != nil || u.Hostname() == "" {
			result.SetText("Enter a valid relay URL first.")
			return
		}
		p := u.Port()
		if p == "" {
			p = "443"
			if u.Scheme == "ws" {
				p = "80"
			}
		}
		target = net.JoinHostPort(u.Hostname(), p)
	}
	cfg := tunnel.Config{Server: strings.TrimSpace(host), KeyFile: strings.TrimSpace(key), KnownHosts: strings.TrimSpace(known), Secret: secret}
	if n, e := core.ParseSSHPort(port); e != nil {
		result.SetText("Enter a valid SSH port.")
		return
	} else {
		cfg.Port = n
	}
	if mode == "Password" {
		cfg.Auth = "password"
	}
	if mode == "Key file" {
		cfg.Auth = "key"
	}
	if _, err := cfg.Args(target); err != nil {
		result.SetText(err.Error())
		return
	}
	button.Disable()
	result.SetText("Checking SSH login and destination…")
	if v.tunnelTestCancel != nil {
		v.tunnelTestCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	v.tunnelTestCancel = cancel
	go func() {
		err := tunnel.Test(ctx, cfg, target)
		if ctx.Err() == context.Canceled {
			return
		}
		cancel()
		fyne.Do(func() {
			button.Enable()
			if err != nil {
				result.SetText("Tunnel test failed: " + err.Error())
			} else {
				result.SetText("Tunnel works: SSH authenticated and opened " + target + ". IRC/relay login and inner TLS were not tested.")
			}
		})
	}()
}
