//go:build !noweb

package tui

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/web"
)

const relayPasswordKey = "irkki:relay:owner:v1"

type relayControl struct {
	config           relayapi.Config
	server           *relayapi.Server
	generation       uint64
	starting, saving bool
}

func (a *app) stopRelay() {
	a.native.generation++
	a.native.starting = false
	a.native.server.Stop()
	a.native.server = nil
	a.stopWebView()
}

func relayConfig(args []string) (relayapi.Config, error) {
	var c relayapi.Config
	usage := fmt.Errorf("use /relay add api PORT [IP] [-allow-plain] or /relay add tls.api PORT CERT KEY [IP]")
	if len(args) < 2 {
		return c, usage
	}
	port, err := strconv.ParseUint(args[1], 10, 16)
	if err != nil || port == 0 {
		return c, usage
	}
	rest := args[2:]
	switch args[0] {
	case "tls.api":
		if len(rest) < 2 {
			return c, usage
		}
		c.Cert, c.Key = rest[0], rest[1]
		rest = rest[2:]
	case "api":
		if len(rest) > 0 && rest[len(rest)-1] == "-allow-plain" {
			c.AllowPlain = true
			rest = rest[:len(rest)-1]
		}
	default:
		return c, usage
	}
	ip := "127.0.0.1"
	if len(rest) == 1 {
		ip = rest[0]
	}
	if len(rest) > 1 || net.ParseIP(ip) == nil {
		return c, usage
	}
	if !net.ParseIP(ip).IsLoopback() && c.Cert == "" && !c.AllowPlain {
		return c, fmt.Errorf("HTTP exposes credentials and chat. Use tls.api or add -allow-plain")
	}
	c.Address = net.JoinHostPort(ip, args[1])
	return c, nil
}

func (a *app) relayCommand(args []string) {
	r := &a.native
	if len(args) == 0 {
		args = []string{"status"}
	}
	sub := strings.ToLower(args[0])
	if sub == "add" {
		if r.server.Running() || r.starting {
			a.message("Stop the relay before reconfiguring")
			return
		}
		cfg, err := relayConfig(args[1:])
		if err != nil {
			a.message(err.Error())
			return
		}
		r.config = cfg
		msg := "Relay configured on " + cfg.Address + " · /relay password then /relay start"
		if cfg.AllowPlain {
			msg += " · WARNING: unencrypted credentials and chat"
		}
		a.message(msg)
		return
	}
	if len(args) != 1 {
		sub = "help"
	}
	switch sub {
	case "stop":
		a.stopRelay()
		a.message("Relay stopped")
	case "status":
		switch {
		case r.server.Running():
			a.message("Relay running at " + r.server.URL)
		case r.starting:
			a.message("Relay starting")
		default:
			a.message("Relay stopped · /relay help")
		}
	case "password", "start":
		if r.starting || r.saving {
			a.message("Relay operation in progress")
			return
		}
		if !a.relayStoreReady() {
			return
		}
		if sub == "password" {
			a.relayPassword()
			return
		}
		if r.server.Running() {
			a.message("Relay already running at " + r.server.URL)
			return
		}
		if r.config.Address == "" {
			a.message("Configure a listener first · /relay add api 9000")
			return
		}
		r.starting = true
		generation, store, cfg := r.generation, a.keychain, r.config
		go func() {
			raw, err := store.Get(relayPasswordKey)
			v, parseErr := web.ParseVerifier(raw)
			a.post(func() {
				if generation != r.generation {
					return
				}
				r.starting = false
				if err != nil || parseErr != nil {
					a.message("Cannot load relay password · /relay password")
					return
				}
				cfg.Verify = v.Matches
				server, err := relayapi.Start(cfg, a.startWebView())
				if err != nil {
					a.stopWebView()
					a.message("Cannot start relay: " + clean(err.Error()))
					return
				}
				r.server = server
				a.message("Relay running at " + server.URL + " · all visible channels shared")
			})
		}()
	default:
		a.message("/relay add api PORT [IP] [-allow-plain] | add tls.api PORT CERT KEY [IP] | password | start | stop | status")
	}
}

func (a *app) relayPassword() {
	form := tview.NewForm()
	var password, repeat string
	form.AddPasswordField("Relay password", "", 32, '*', func(v string) { password = v })
	form.AddPasswordField("Repeat", "", 32, '*', func(v string) { repeat = v })
	form.AddButton("Save", func() {
		if len(password) < 12 || len(password) > 1024 || password != repeat {
			a.message("Enter the same relay password twice (12–1024 bytes)")
			return
		}
		a.dismiss()
		a.stopRelay()
		a.native.saving = true
		store := a.keychain
		go func(secret string) {
			verifier, err := web.NewPassword(secret)
			if err == nil {
				err = store.Set(relayPasswordKey, verifier)
			}
			a.post(func() {
				a.native.saving = false
				if err != nil {
					a.message("Cannot save relay password")
					return
				}
				a.message("Relay password saved · /relay start")
			})
		}(password)
	}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("Relay password · saving stops the relay", form)
}
