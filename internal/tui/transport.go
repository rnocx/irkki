package tui

import (
	"context"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/tunnel"
	"github.com/rivo/tview"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (a *app) transportDialog(p core.Profile, back func(core.Profile), saved ...core.Profile) {
	form := tview.NewForm()
	host := tview.NewInputField().SetLabel("SSH host / alias ").SetText(p.SSHHost)
	port := tview.NewInputField().SetLabel("SSH port (blank=config) ")
	if p.SSHPort > 0 {
		port.SetText(strconv.Itoa(p.SSHPort))
	}
	mode := tview.NewDropDown().SetLabel("SSH authentication ").SetOptions([]string{"agent", "key", "password"}, nil)
	index := 0
	if p.SSHAuth == "key" {
		index = 1
	} else if p.SSHAuth == "password" {
		index = 2
	}
	mode.SetCurrentOption(index)
	key := tview.NewInputField().SetLabel("Private key path ").SetText(p.SSHKey)
	known := tview.NewInputField().SetLabel("Known-hosts path ").SetText(p.SSHKnownHosts)
	secret := tview.NewInputField().SetLabel("SSH password / passphrase ").SetMaskCharacter('*').SetText(p.SSHSecret)
	remember := tview.NewCheckbox().SetLabel("Save SSH secret in " + a.storeName() + " ").SetChecked(p.RememberSSH)
	ca := tview.NewInputField().SetLabel("Trusted CA path ").SetText(p.CAFile)
	tlsName := tview.NewInputField().SetLabel("TLS server name ").SetText(p.TLSName)
	bind := tview.NewInputField().SetLabel("Bind IP / interface ").SetText(p.BindAddress)
	for _, item := range []tview.FormItem{host, port, mode, key, known, secret, remember, ca, tlsName, bind} {
		form.AddFormItem(item)
	}
	collect := func() (core.Profile, error) {
		q := p
		q.SSHHost = host.GetText()
		n, e := core.ParseSSHPort(port.GetText())
		if e != nil {
			q.SSHPort = 0
			return q, e
		}
		q.SSHPort = n
		_, q.SSHAuth = mode.GetCurrentOption()
		q.SSHKey = key.GetText()
		q.SSHKnownHosts = known.GetText()
		q.SSHSecret = secret.GetText()
		q.RememberSSH = remember.IsChecked() && q.SSHHost != ""
		q.CAFile = ca.GetText()
		q.TLSName = tlsName.GetText()
		q.BindAddress = strings.TrimSpace(bind.GetText())
		if e := core.ValidateBind(q.BindAddress); e != nil {
			return q, e
		}
		return q, nil
	}
	original := p
	if len(saved) > 0 {
		original = saved[0]
	}
	refreshHint := func() {
		q, err := collect()
		if err != nil {
			secret.SetPlaceholder("Connection changed. Enter new credentials")
			return
		}
		secret.SetPlaceholder(core.CredentialHint(original, q, true))
	}
	for _, field := range []*tview.InputField{host, port, key, known} {
		field.SetChangedFunc(func(string) { refreshHint() })
	}
	mode.SetSelectedFunc(func(string, int) { refreshHint() })
	refreshHint()
	var cancel context.CancelFunc
	form.AddButton("Apply", func() {
		q, e := collect()
		if e != nil {
			a.message(e.Error())
			return
		}
		if cancel != nil {
			cancel()
		}
		a.dismiss()
		back(q)
	}).AddButton("Test tunnel", func() {
		q, e := collect()
		if e != nil {
			a.message(e.Error())
			return
		}
		if q.SSHHost == "" {
			a.message("Enter an SSH host or config alias")
			return
		}
		target := q.Address
		if u, e := url.Parse(q.Address); e == nil && u.Hostname() != "" {
			port := u.Port()
			if port == "" {
				port = "443"
				if u.Scheme == "ws" {
					port = "80"
				}
			}
			target = net.JoinHostPort(u.Hostname(), port)
		}
		if cancel != nil {
			cancel()
		}
		ctx, stop := context.WithTimeout(a.ctx, 20*time.Second)
		cancel = stop
		a.message("Testing SSH authentication and destination TCP access…")
		go func() {
			defer stop()
			if q.SSHSecret == "" && p.RememberSSH && core.CredentialKey(q, true) == core.CredentialKey(p, true) {
				var err error
				q.SSHSecret, err = a.keychain.Get(core.CredentialKey(p, true))
				if err != nil {
					a.post(func() {
						a.message("Cannot read saved SSH secret; unlock " + a.storeName() + " (/vault unlock) or enter it")
					})
					return
				}
			}
			err := tunnel.Test(ctx, tunnel.Config{Server: q.SSHHost, Port: q.SSHPort, Auth: q.SSHAuth, KeyFile: q.SSHKey, KnownHosts: q.SSHKnownHosts, Secret: q.SSHSecret, BindAddress: bindIP(q.BindAddress)}, target)
			a.post(func() {
				if err != nil {
					a.message(err.Error())
				} else {
					a.message("SSH tunnel reaches destination TCP port; application/TLS login not tested")
				}
			})
		}()
	}).AddButton("Cancel test", func() {
		if cancel != nil {
			cancel()
		}
		a.message("Tunnel test cancelled")
	}).AddButton("Back", func() {
		if cancel != nil {
			cancel()
		}
		a.dismiss()
		back(p)
	})
	a.modal("SSH / TLS (blank SSH host disables tunnelling)", form)
}

// bindIP is the local IP for an SSH test, or "" when it can't be resolved (the
// test then reports the problem when it runs).
func bindIP(spec string) string {
	ip, _ := core.BindSSH(spec)
	return ip
}
