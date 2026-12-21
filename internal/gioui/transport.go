//go:build cgo && !ci

package gioui

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/tunnel"
)

// transportForm holds the "SSH & TLS" tab of the connection dialog: how the
// connection reaches the server. The session layer dials through
// core.Transport, so every field here takes effect with no other wiring.
type transportForm struct {
	tab                            int // 0 connection, 1 SSH & TLS
	tabChips                       [2]widget.Clickable
	ssh                            widget.Bool
	host, port, key, known, secret widget.Editor
	remember                       widget.Bool
	mode                           int // sshModes index
	modeChips                      [3]widget.Clickable
	ca, tlsName, bind              widget.Editor
	testBtn                        widget.Clickable
	testMsg                        string
	testing                        bool
	testCancel                     context.CancelFunc
}

var sshModes = []struct{ label, auth string }{
	{"Agent / SSH config", "agent"},
	{"Key file", "key"},
	{"Password", "password"},
}

func (f *transportForm) init() {
	for _, e := range []*widget.Editor{&f.host, &f.port, &f.key, &f.known, &f.secret, &f.ca, &f.tlsName, &f.bind} {
		e.SingleLine = true
	}
	f.secret.Mask = '•'
}

// load fills the form from a profile.
func (f *transportForm) load(p core.Profile) {
	f.init()
	f.ssh.Value = p.SSHHost != ""
	f.host.SetText(p.SSHHost)
	f.port.SetText("")
	if p.SSHPort > 0 {
		f.port.SetText(strconv.Itoa(p.SSHPort))
	}
	f.key.SetText(p.SSHKey)
	f.known.SetText(p.SSHKnownHosts)
	f.secret.SetText("")
	f.remember.Value = p.RememberSSH
	f.mode = 0
	for i, m := range sshModes {
		if m.auth == p.SSHAuth {
			f.mode = i
		}
	}
	f.ca.SetText(p.CAFile)
	f.tlsName.SetText(p.TLSName)
	f.bind.SetText(p.BindAddress)
	f.testMsg = ""
}

// apply validates the form and writes it into the profile.
func (f *transportForm) apply(p *core.Profile) error {
	p.CAFile = strings.TrimSpace(f.ca.Text())
	p.TLSName = strings.TrimSpace(f.tlsName.Text())
	p.BindAddress = strings.TrimSpace(f.bind.Text())
	if err := core.ValidateBind(p.BindAddress); err != nil {
		return err
	}
	p.SSHHost, p.SSHKey, p.SSHKnownHosts, p.SSHAuth, p.SSHPort, p.SSHSecret, p.RememberSSH = "", "", "", "", 0, "", false
	if !f.ssh.Value {
		return nil
	}
	p.SSHHost = strings.TrimSpace(f.host.Text())
	if p.SSHHost == "" {
		return errors.New("enter an SSH host or alias")
	}
	n, err := core.ParseSSHPort(f.port.Text())
	if err != nil {
		return err
	}
	p.SSHPort = n
	p.SSHKey = strings.TrimSpace(f.key.Text())
	p.SSHKnownHosts = strings.TrimSpace(f.known.Text())
	p.SSHAuth = sshModes[f.mode].auth
	if p.SSHAuth == "key" && p.SSHKey == "" {
		return errors.New("choose a private key file, or use Agent / SSH config")
	}
	p.SSHSecret = f.secret.Text()
	p.RememberSSH = f.remember.Value
	// Check the arguments the way OpenSSH will see them.
	if _, err := (tunnel.Config{Server: p.SSHHost, KeyFile: p.SSHKey, KnownHosts: p.SSHKnownHosts, Auth: p.SSHAuth, Secret: p.SSHSecret, Port: p.SSHPort}).Args("host:1"); err != nil {
		return err
	}
	return nil
}

// tunnelTarget is the host:port the tunnel must reach for an address field,
// which is host:port for IRC and a URL for a relay.
func tunnelTarget(address string) (string, error) {
	target := strings.TrimSpace(address)
	if strings.Contains(target, "://") {
		u, err := url.Parse(target)
		if err != nil || u.Hostname() == "" {
			return "", errors.New("enter a valid relay URL first")
		}
		port := u.Port()
		if port == "" {
			port = "443"
			if u.Scheme == "ws" {
				port = "80"
			}
		}
		return net.JoinHostPort(u.Hostname(), port), nil
	}
	if _, _, err := net.SplitHostPort(target); err != nil {
		return "", errors.New("enter the server as host:port first")
	}
	return target, nil
}

// testTunnel opens the SSH channel to the server without speaking IRC.
func (a *App) testTunnel() {
	c := &a.connect
	f := &c.tr
	if f.testing {
		return
	}
	var p core.Profile
	if err := f.apply(&p); err != nil || p.SSHHost == "" {
		f.testMsg = "Turn on “Connect through SSH” and fill in the host first."
		if err != nil {
			f.testMsg = err.Error()
		}
		return
	}
	target, err := tunnelTarget(c.addr.Text())
	if err != nil {
		f.testMsg = err.Error()
		return
	}
	cfg := tunnel.Config{Server: p.SSHHost, KeyFile: p.SSHKey, KnownHosts: p.SSHKnownHosts, Auth: p.SSHAuth, Secret: p.SSHSecret, Port: p.SSHPort}
	if f.testCancel != nil {
		f.testCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	f.testCancel = cancel
	f.testing, f.testMsg = true, "Checking SSH login and destination…"
	run := a.tunnelTester
	if run == nil {
		run = tunnel.Test
	}
	go func() {
		err := run(ctx, cfg, target)
		cancelled := ctx.Err() == context.Canceled
		cancel()
		a.update(func() {
			if cancelled {
				return
			}
			f.testing = false
			if err != nil {
				f.testMsg = "Tunnel test failed: " + err.Error()
				return
			}
			f.testMsg = "Tunnel works: SSH authenticated and opened " + target + ". IRC login and inner TLS were not tested."
		})
	}()
}

func (a *App) tabRow(gtx layout.Context) layout.Dimensions {
	f := &a.connect.tr
	labels := []string{"Connection", "SSH & TLS"}
	items := make([]layout.Widget, len(labels))
	for i, l := range labels {
		i, l := i, l
		if f.tabChips[i].Clicked(gtx) {
			f.tab = i
		}
		items[i] = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return f.tabChips[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					bg, fg := a.col.Panel, a.col.Muted
					if f.tab == i {
						bg, fg = a.col.Selection, a.col.Accent
					}
					return background(gtx, bg, 12, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 14, Right: 14, Top: 4, Bottom: 4}.Layout(gtx, a.bold(13, fg, l).Layout)
					})
				})
			})
		}
	}
	return flow(gtx, items)
}

// transportRows is the SSH & TLS tab.
func (a *App) transportRows() []layout.Widget {
	c := &a.connect
	f := &c.tr
	mode := func(gtx layout.Context) layout.Dimensions {
		items := make([]layout.Widget, len(sshModes))
		for i, m := range sshModes {
			i, m := i, m
			if f.modeChips[i].Clicked(gtx) {
				f.mode = i
			}
			items[i] = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return f.modeChips[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						bg, fg := a.col.Panel, a.col.Muted
						if f.mode == i {
							bg, fg = a.col.Selection, a.col.Accent
						}
						return background(gtx, bg, 12, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 10, Right: 10, Top: 3, Bottom: 3}.Layout(gtx, a.sans(12, fg, m.label).Layout)
						})
					})
				})
			}
		}
		return flow(gtx, items)
	}
	hint := func(text string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 10}.Layout(gtx, a.sans(12, a.col.Muted, text).Layout)
		}
	}
	return []layout.Widget{
		a.formRow("", a.check(&f.ssh, "Connect through SSH")),
		a.formRow("SSH host / alias", a.field(&f.host, "user@host or SSH config alias")),
		a.formRow("SSH port", a.field(&f.port, "SSH config or 22")),
		a.formRow("Authentication", mode),
		a.formRow("Private key file", a.field(&f.key, "~/.ssh/id_ed25519")),
		a.formRow("SSH secret", a.field(&f.secret, sshHint(c))),
		a.formRow("", a.check(&f.remember, "Save the SSH secret in the "+a.storeName())),
		a.formRow("Known hosts file", a.field(&f.known, "optional")),
		a.formRow("Trusted CA file", a.field(&f.ca, "PEM file, optional")),
		a.formRow("TLS server name", a.field(&f.tlsName, "optional, when it differs from the host")),
		a.formRow("Connect from", a.field(&f.bind, "local IP or interface, blank = system choice")),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if f.testBtn.Clicked(gtx) {
					a.testTunnel()
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(a.button(&f.testBtn, "Test tunnel", false)),
					layout.Rigid(spacer(12, 0)),
					layout.Flexed(1, a.sans(12, a.col.Muted, f.testMsg).Layout),
				)
			})
		},
		hint("OpenSSH must already trust the server's host key. Turn on TLS in the Connection tab to encrypt and verify the destination."),
	}
}

func sshHint(c *connectDialog) string {
	if p := c.selected(); p.RememberSSH {
		return "saved · leave blank to reuse"
	}
	return "password or key passphrase, optional"
}
