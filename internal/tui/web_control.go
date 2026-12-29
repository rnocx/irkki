package tui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/web"
)

const webPasswordKey = "irkki:web:owner:v1"

type webControl struct {
	server                        *web.Server
	generation                    uint64
	starting, saving, storeFailed bool
}

// Recognize the local wrapper before history, script filters and relay routing.
func webArgs(text string) ([]string, bool) {
	if !strings.HasPrefix(text, "/") {
		return nil, false
	}
	f := strings.Fields(text)
	if len(f) > 1 && strings.EqualFold(f[0], "/irkki") {
		f = f[1:]
		f[0] = "/" + strings.TrimPrefix(f[0], "/")
	}
	if len(f) == 0 || !strings.EqualFold(f[0], "/web") {
		return nil, false
	}
	if strings.ContainsAny(text, "\r\n\x00") {
		return []string{"help"}, true
	}
	return f[1:], true
}

func (a *app) stopWeb() {
	a.browser.generation++
	a.browser.starting = false
	a.browser.server.Stop()
	a.browser.server = nil
	a.stopWebView()
}

func (a *app) webCommand(args []string) {
	sub := "status"
	if len(args) > 0 {
		sub = strings.ToLower(args[0])
	}
	if (len(args) > 1 && sub != "revoke") || (sub == "revoke" && len(args) != 2) {
		sub = "help"
	}
	s := a.browser.server
	switch sub {
	case "status":
		switch {
		case a.browser.starting:
			a.message("Web access starting")
		case s.Running():
			a.message(fmt.Sprintf("Web access at %s · %d sessions", s.Origin, len(s.Sessions())))
		default:
			a.message("Web access stopped · /web help")
		}
	case "stop":
		a.stopWeb()
		a.message("Web access stopped")
	case "sessions", "revoke":
		if !s.Running() {
			a.message("Web access stopped")
			return
		}
		if sub == "revoke" {
			a.message(fmt.Sprintf("Revoked %d web sessions", s.Revoke(args[1])))
			return
		}
		ids := s.Sessions()
		if len(ids) == 0 {
			a.message("No active web sessions")
			return
		}
		form := tview.NewForm().AddTextView("", strings.Join(ids, "  "), 54, (len(ids)+2)/3, false, true)
		form.AddButton("Close", a.dismiss).SetCancelFunc(a.dismiss)
		a.modal("Web sessions · /web revoke <id|all>", form)
	case "start", "restart", "password":
		if a.browser.saving || a.browser.starting {
			a.message("Web operation in progress")
			return
		}
		if sub == "start" && s.Running() {
			a.message("Web access already running at " + s.Origin)
			return
		}
		if a.credentialStorePending || a.browser.storeFailed || a.keychain == nil {
			a.message("Web access requires available password storage")
			return
		}
		if a.vault != nil && !a.vault.Unlocked() {
			a.message("Unlock saved passwords with /vault unlock first")
			return
		}
		if sub == "password" {
			a.webPasswordDialog()
			return
		}
		a.stopWeb()
		a.startWeb()
	default:
		spec, _ := command.Lookup("/web")
		a.message("/web " + spec.Usage)
	}
}

func (a *app) startWeb() {
	a.browser.starting = true
	generation, store := a.browser.generation, a.keychain
	a.message("Starting web access…")
	go func() {
		settings := core.DefaultWebSettings()
		cfg, err := core.LoadConfig()
		if core.MissingProfiles(err) {
			err = nil
		}
		if cfg.Web != nil {
			settings = *cfg.Web
		}
		var v web.Verifier
		if err == nil {
			var raw string
			raw, err = store.Get(webPasswordKey)
			if err == nil {
				v, err = web.ParseVerifier(raw)
			}
		}
		a.post(func() {
			if generation != a.browser.generation {
				return
			}
			a.browser.starting = false
			if errors.Is(err, credentials.ErrNotFound) {
				a.message("Set a password with /web password first")
				return
			}
			if err != nil {
				a.message("Cannot load web configuration or password")
				return
			}
			server, err := web.Start(settings, v, a.startWebView())
			if err != nil {
				a.stopWebView()
				a.message("Cannot start web access: " + clean(err.Error()))
				return
			}
			a.browser.server = server
			a.message("Web sign-in at " + server.Origin)
		})
	}()
}

func (a *app) webPasswordDialog() {
	form := tview.NewForm()
	var password, repeat string
	form.AddPasswordField("Web password", "", 32, '*', func(s string) { password = s })
	form.AddPasswordField("Repeat", "", 32, '*', func(s string) { repeat = s })
	form.AddButton("Save", func() {
		if password != repeat {
			a.message("The two passwords differ")
			return
		}
		if len(password) < 12 || len(password) > 1024 {
			a.message("Use a web password of 12 to 1024 bytes")
			return
		}
		a.dismiss()
		a.stopWeb()
		a.browser.saving = true
		store := a.keychain
		go func(secret string) {
			verifier, err := web.NewPassword(secret)
			if err == nil {
				err = store.Set(webPasswordKey, verifier)
			}
			a.post(func() {
				a.browser.saving = false
				if err != nil {
					a.message("Cannot save web password · web access stopped")
					return
				}
				a.message("Web password saved · use /web start")
			})
		}(password)
	}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("Web password · saving stops web access", form)
}
