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

	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/tunnel"
)

// transportForm holds the "SSH & TLS" tab (and the bind address of the
// "Advanced" tab) of the Connections window: how the
// connection reaches the server. The session layer dials through
// core.Transport, so every field here takes effect with no other wiring.
type transportForm struct {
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
		e.SingleLine, e.Submit = true, true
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
	f := &c.form.tr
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
	target, err := tunnelTarget(c.form.target())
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
