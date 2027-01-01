//go:build !noweb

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
			a.report("Web access starting")
		case s.Running():
			a.report(fmt.Sprintf("Web access at %s · %d sessions", s.Origin, len(s.Sessions())))
		default:
			a.report("Web access stopped · /web help")
		}
	case "stop":
		a.stopWeb()
		a.report("Web access stopped")
	case "sessions", "logins", "revoke":
		if !s.Running() {
			a.report("Web access stopped")
			return
		}
		if sub == "revoke" {
			a.report(fmt.Sprintf("Revoked %d web sessions", s.Revoke(args[1])))
			return
		}
		a.webAccessPage(sub == "logins", 0)
	case "start", "restart", "password":
		if sub == "start" && s.Running() {
			a.report("Web access already running at " + s.Origin)
			return
		}
		if !a.webReady() {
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
		a.report("/web " + spec.Usage)
	}
}

// webReady reports whether the web password can be read or changed now.
func (a *app) webReady() bool {
	switch {
	case a.browser.saving || a.browser.starting:
		a.report("Web operation in progress")
	case a.credentialStorePending || a.browser.storeFailed || a.keychain == nil:
		a.report("Web access requires available password storage")
	case a.vault != nil && !a.vault.Unlocked():
		a.report("Unlock saved passwords with /vault unlock first")
	default:
		return true
	}
	return false
}

func (a *app) startWeb() {
	a.browser.starting = true
	generation, store := a.browser.generation, a.keychain
	a.report("Starting web access…")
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
				a.report("Set a password with /web password first")
				return
			}
			if err != nil {
				a.report("Cannot load web configuration or password")
				return
			}
			server, err := web.Start(settings, v, a.startWebView())
			if err != nil {
				a.stopWebView()
				a.report("Cannot start web access: " + clean(err.Error()))
				return
			}
			a.browser.server = server
			a.report("Web sign-in at " + server.Origin)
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
		a.stopWeb()
		a.dismiss()
		a.browser.saving = true
		store := a.keychain
		a.writes.Add(1)
		go func(secret string) {
			verifier, err := web.NewPassword(secret)
			if err == nil {
				err = store.Set(webPasswordKey, verifier)
			}
			a.writes.Done()
			a.post(func() {
				a.browser.saving = false
				if err != nil {
					a.report("Cannot save web password · web access stopped")
					return
				}
				a.report("Web password saved · use /web start")
			})
		}(password)
	}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("Web password · saving stops web access", form)
}

// Never feed login events to IRC, scripts or browser-visible buffers.
func (v *webView) WebLogin(event web.Access) {
	a := v.app
	a.post(func() {
		if a.web == v {
			a.report(fmt.Sprintf("Web login %s · %s · %s · %s", event.At.Local().Format("15:04:05"), event.Client, event.Source, event.ID))
		}
	})
}

func (a *app) webAccessPage(history bool, start int) {
	s := a.browser.server
	if !s.Running() {
		a.message("Web access stopped")
		return
	}
	title := "Web sessions"
	var rows []web.Access
	if history {
		title = "Web logins"
		rows = s.Logins()
	} else {
		rows = s.SessionDetails()
	}
	if len(rows) == 0 {
		if history {
			a.message("No web login attempts")
		} else {
			a.message("No active web sessions")
		}
		return
	}
	const size = 3
	start = min(start, (len(rows)-1)/size*size)
	end := min(len(rows), start+size)
	var lines []string
	for _, row := range rows[start:end] {
		at := row.At.Local().Format("Jan 02 15:04:05")
		if history {
			lines = append(lines, at+"  "+row.Result+"  "+row.ID, row.Client+"  "+row.Source)
		} else {
			lines = append(lines, row.ID+"  "+row.Client, "From "+row.Source, "Login "+at+"   Active "+row.Last.Local().Format("Jan 02 15:04:05"))
		}
		lines = append(lines, "")
	}
	if !history {
		lines = append(lines, "Use /web revoke <id> or /web revoke all")
	}
	form := tview.NewForm().AddTextView("", strings.Join(lines, "\n"), 58, len(lines), false, true)
	form.AddButton("Close", a.dismiss).SetCancelFunc(a.dismiss)
	move := func(offset int) func() { return func() { a.dismiss(); a.webAccessPage(history, offset) } }
	if start > 0 {
		form.AddButton("Newer", move(start-size))
	}
	if end < len(rows) {
		form.AddButton("Older", move(start+size))
	}
	form.AddButton("Refresh", move(0))
	a.modal(fmt.Sprintf("%s · %d–%d of %d", title, start+1, end, len(rows)), form)
}
