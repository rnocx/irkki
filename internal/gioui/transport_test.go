//go:build cgo && !ci

package gioui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/tunnel"
)

func formApp(t *testing.T) *App {
	t.Helper()
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	a.demo = true
	a.mgr.Lock()
	a.openConnect("")
	a.mgr.Unlock()
	f := &a.connect.form
	f.name.SetText("Tunnelled")
	f.server.SetText("irc.example.org")
	f.port.SetText("6697")
	f.nick.SetText("alex")
	return a
}

// built reads the form the way autosave does.
func built(a *App) (core.Profile, []formErr) {
	return a.connect.form.build(core.Profile{ID: "t1"}, nil)
}

func firstErr(errs []formErr) error {
	if len(errs) == 0 {
		return nil
	}
	return errors.New(errs[0].msg)
}

func TestConnectFormCarriesSSHAndTLSFields(t *testing.T) {
	a := formApp(t)
	f := &a.connect.form.tr
	f.ssh.Value = true
	f.host.SetText("me@jump.example.org")
	f.port.SetText("2222")
	f.mode = 1
	f.key.SetText("~/.ssh/id_ed25519")
	f.known.SetText("~/.ssh/known_hosts")
	f.secret.SetText("hunter2")
	f.remember.Value = true
	f.ca.SetText("/etc/ssl/internal-ca.pem")
	f.tlsName.SetText("irc.internal")
	f.bind.SetText("127.0.0.1")
	p, errs := built(a)
	if err := firstErr(errs); err != nil {
		t.Fatal(err)
	}
	if p.SSHHost != "me@jump.example.org" || p.SSHPort != 2222 || p.SSHAuth != "key" || p.SSHKey != "~/.ssh/id_ed25519" ||
		p.SSHKnownHosts != "~/.ssh/known_hosts" || p.SSHSecret != "hunter2" || !p.RememberSSH ||
		p.CAFile != "/etc/ssl/internal-ca.pem" || p.TLSName != "irc.internal" || p.BindAddress != "127.0.0.1" {
		t.Fatalf("profile lost form fields: %+v", p)
	}
	// Loading the profile back restores the form, minus the secret.
	f2 := transportForm{}
	f2.load(p)
	if !f2.ssh.Value || f2.host.Text() != p.SSHHost || f2.port.Text() != "2222" || f2.mode != 1 || f2.secret.Text() != "" || f2.tlsName.Text() != "irc.internal" {
		t.Errorf("load: ssh=%v host=%q port=%q mode=%d", f2.ssh.Value, f2.host.Text(), f2.port.Text(), f2.mode)
	}
}

func TestConnectFormRejectsBadTransport(t *testing.T) {
	cases := []struct {
		name string
		set  func(f *transportForm)
		want string
		tab  int
	}{
		{"no host", func(f *transportForm) { f.ssh.Value = true }, "SSH host", tabSSH},
		{"bad port", func(f *transportForm) {
			f.ssh.Value = true
			f.host.SetText("jump")
			f.port.SetText("99999")
		}, "SSH port", tabSSH},
		{"key mode without key", func(f *transportForm) { f.ssh.Value, f.mode = true, 1; f.host.SetText("jump") }, "key file", tabSSH},
		{"option as host", func(f *transportForm) { f.ssh.Value = true; f.host.SetText("-oProxyCommand=x") }, "SSH host", tabSSH},
		{"bad bind", func(f *transportForm) { f.bind.SetText("no-such-iface0") }, "neither", tabAdvanced},
	}
	for _, tc := range cases {
		a := formApp(t)
		tc.set(&a.connect.form.tr)
		_, errs := built(a)
		err := firstErr(errs)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err=%v, want %q", tc.name, err, tc.want)
		}
		if len(errs) > 0 && errs[0].tab != tc.tab {
			t.Errorf("%s: the error belongs to tab %d, got %d", tc.name, tc.tab, errs[0].tab)
		}
	}
}

func TestSSHOffClearsStaleTunnelFields(t *testing.T) {
	a := formApp(t)
	f := &a.connect.form.tr
	f.host.SetText("jump")
	f.secret.SetText("s")
	p, errs := built(a)
	if err := firstErr(errs); err != nil {
		t.Fatal(err)
	}
	if p.SSHHost != "" || p.SSHSecret != "" || p.RememberSSH {
		t.Errorf("a profile without the SSH box ticked must not tunnel: %+v", p)
	}
}

func TestTunnelTarget(t *testing.T) {
	for in, want := range map[string]string{
		"irc.example.org:6697":        "irc.example.org:6697",
		"wss://weechat.home/api":      "weechat.home:443",
		"ws://weechat.home/api":       "weechat.home:80",
		"wss://weechat.home:9001/api": "weechat.home:9001",
	} {
		got, err := tunnelTarget(in)
		if err != nil || got != want {
			t.Errorf("%q -> %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := tunnelTarget("nonsense"); err == nil {
		t.Error("a bare word is not a target")
	}
}

func TestTunnelTestReportsResult(t *testing.T) {
	for _, fail := range []bool{false, true} {
		a := formApp(t)
		got := make(chan string, 1)
		a.tunnelTester = func(_ context.Context, cfg tunnel.Config, target string) error {
			got <- cfg.Server + " " + target
			if fail {
				return errors.New("permission denied")
			}
			return nil
		}
		f := &a.connect.form.tr
		f.ssh.Value = true
		f.host.SetText("jump")
		a.mgr.Lock()
		a.testTunnel()
		a.mgr.Unlock()
		if s := <-got; s != "jump irc.example.org:6697" {
			t.Fatalf("tester saw %q", s)
		}
		waitFor(t, a, "result", func() bool { return !f.testing })
		a.mgr.Lock()
		msg := f.testMsg
		a.mgr.Unlock()
		if fail != strings.Contains(msg, "failed: permission denied") || (!fail && !strings.Contains(msg, "Tunnel works")) {
			t.Errorf("fail=%v message %q", fail, msg)
		}
	}
}
