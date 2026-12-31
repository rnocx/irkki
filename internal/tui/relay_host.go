//go:build !noweb

package tui

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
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
	if a.nativeView != nil {
		a.nativeView.Close()
		a.nativeView = nil
	}
}

// relayOptionNames are the options /relay add takes.
var relayOptionNames = []string{"-read-only", "-no-status", "-all", "-chat-only", "-commands", "-moderate", "-otr",
	"-trust-proxy", "-queries", "-sync-reads", "-allow-plain", "-network", "-server", "-channel"}

func unknownOption(arg string) error {
	name, _, _ := strings.Cut(arg, "=")
	plain := func(s string) string { return strings.ReplaceAll(strings.ToLower(s), "-", "") }
	for _, known := range relayOptionNames {
		if plain(known) != plain(name) {
			continue
		}
		if known == "-network" || known == "-server" || known == "-channel" {
			if name == known {
				return fmt.Errorf("%s needs a value, as in %s=NAME", known, known)
			}
		} else if name == known {
			return fmt.Errorf("%s takes no value", known)
		}
		return fmt.Errorf("unknown option %s · did you mean %s?", clean(arg), known)
	}
	return fmt.Errorf("unknown option %s · see /relay help", clean(arg))
}

func relayConfig(args []string) (relayapi.Config, error) {
	var c relayapi.Config
	usage := fmt.Errorf("use /relay add api PORT [IP] [-allow-plain] or /relay add tls.api PORT CERT KEY [IP], see /relay help for options")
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
		if rest[0] == "" || rest[1] == "" {
			return c, usage
		}
		c.Cert, err = filepath.Abs(rest[0])
		if err != nil {
			return c, err
		}
		c.Key, err = filepath.Abs(rest[1])
		if err != nil {
			return c, err
		}
		rest = rest[2:]
	case "api":
	default:
		return c, usage
	}
	// Guests get every command group unless the flags narrow it.
	chosen := false
	for len(rest) > 0 && strings.HasPrefix(rest[len(rest)-1], "-") {
		arg := rest[len(rest)-1]
		key, value, filter := strings.Cut(arg, "=")
		if filter {
			switch key {
			case "-network":
				c.Networks = append(c.Networks, value)
			case "-server":
				c.Servers = append(c.Servers, value)
			case "-channel":
				c.Channels = append(c.Channels, value)
			default:
				return c, unknownOption(arg)
			}
			rest = rest[:len(rest)-1]
			continue
		}
		switch arg {
		case "-read-only":
			c.ReadOnly = true
		case "-no-status":
			c.NoStatus = true
		case "-all":
			c.Commands, c.Moderate, c.Queries = true, true, true
			chosen = true
		case "-chat-only":
			chosen = true
		case "-commands":
			c.Commands, chosen = true, true
		case "-moderate":
			c.Moderate, chosen = true, true
		case "-otr":
			c.OTR = true
		case "-trust-proxy":
			c.TrustProxy = true
		case "-queries":
			c.Queries, chosen = true, true
		case "-sync-reads":
			c.SyncReads = true
		case "-allow-plain":
			if c.Cert != "" {
				return c, usage
			}
			c.AllowPlain = true
		default:
			return c, unknownOption(arg)
		}
		rest = rest[:len(rest)-1]
	}
	if !chosen && !c.ReadOnly {
		c.Commands, c.Moderate, c.Queries = true, true, true
	}
	for _, arg := range rest {
		if arg == "-network" || arg == "-server" || arg == "-channel" {
			return c, unknownOption(arg)
		}
	}
	if slices.ContainsFunc(rest, func(arg string) bool { return strings.HasPrefix(arg, "-") }) {
		return c, errors.New("put the address before the options, as in /relay add api 9000 100.64.1.2 -allow-plain")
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
	return c, c.ValidateAccess()
}

func relayOptions(c relayapi.Config) string {
	var options string
	if c.ReadOnly {
		options += " · read-only"
	}
	if c.NoStatus {
		options += " · server buffers not shared"
	}
	if c.Commands {
		options += " · commands"
	}
	if c.Moderate {
		options += " · moderation"
	}
	if len(c.Networks) > 0 {
		options += " · networks " + strings.Join(c.Networks, ",")
	}
	if len(c.Servers) > 0 {
		options += " · servers " + strings.Join(c.Servers, ",")
	}
	if len(c.Channels) > 0 {
		options += " · channels " + strings.Join(c.Channels, ",")
	}
	if c.Queries {
		options += " · private chats and their recent lines shared"
	}
	if c.OTR {
		options += " · OTR conversations shared"
	}
	if c.TrustProxy {
		options += " · trusts proxy addresses"
	}
	if c.SyncReads {
		options += " · channel reads synced"
	}
	return options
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
		saved := append([]string(nil), args[1:]...)
		if cfg.Cert != "" {
			saved[2], saved[3] = cfg.Cert, cfg.Key
		}
		if err := core.UpdateConfig(func(c *core.Config) error { c.RelayListener = saved; return nil }); err != nil {
			a.message("Cannot save relay listener")
			return
		}
		r.config = cfg
		msg := "Relay configured on " + cfg.Address + " · /relay password then /relay start"
		if cfg.AllowPlain {
			msg += " · WARNING: unencrypted credentials and chat"
		}
		a.message(msg + relayOptions(cfg))
		return
	}
	if sub == "disconnect" && len(args) == 2 {
		if r.server.Disconnect(args[1]) {
			a.message("Relay client disconnected · it can sign in again until you change the password")
		} else {
			a.message("No such relay client")
		}
		return
	}
	if sub == "autostart" && len(args) == 2 && (args[1] == "on" || args[1] == "off") {
		on := args[1] == "on"
		if err := core.UpdateConfig(func(c *core.Config) error { c.RelayAutostart = on; return nil }); err != nil {
			a.message("Cannot save relay autostart")
			return
		}
		a.message("Relay autostart " + args[1])
		return
	}
	if len(args) != 1 {
		sub = "help"
	}
	if sub == "remove" {
		a.removeRelay()
		return
	}
	if (sub == "list" || sub == "start" || sub == "restart") && r.config.Address == "" {
		settings, err := core.LoadConfig()
		if err != nil && !core.MissingProfiles(err) {
			a.message("Cannot load relay settings")
			return
		}
		if len(settings.RelayListener) != 0 {
			cfg, err := relayConfig(settings.RelayListener)
			if err != nil {
				a.message("Invalid saved relay listener · /relay add")
				return
			}
			r.config = cfg
		}
	}
	switch sub {
	case "networks":
		var names []string
		for _, n := range a.networks {
			if n.profile.ID != "" && n.profile.Backend != "irkki" && n != a.mentions && n != a.scriptsNet && n != a.windowsNet {
				names = append(names, clean(n.displayName())+" (-network="+clean(n.profile.ID)+")")
			}
		}
		if len(names) == 0 {
			a.message("No upstream profile IDs available")
			return
		}
		a.message(strings.Join(names, " · "))
	case "logins":
		var rows []string
		for _, l := range r.server.Logins() {
			rows = append(rows, l.At.Format("15:04:05")+" "+clean(l.Source)+" "+l.Result)
		}
		if len(rows) == 0 {
			a.message("No relay sign-ins since the listener started")
			return
		}
		a.systemLines(rows)
	case "clients":
		clients := r.server.Clients()
		if len(clients) == 0 {
			a.message("No connected relay clients")
			return
		}
		a.message("Relay clients · " + strings.Join(clients, " · "))
	case "list":
		if r.config.Address == "" {
			a.message("No listener configured · /relay add")
			return
		}
		mode := "HTTP (unencrypted)"
		if r.config.Cert != "" {
			mode = "HTTPS"
		}
		status := "stopped"
		if r.server.Running() {
			status = "running"
		}
		a.message("Relay " + mode + " · " + r.config.Address + " · " + status + relayOptions(r.config))
	case "stop":
		a.relayAutoDone = true
		a.stopRelay()
		a.message("Relay stopped")
	case "status":
		switch {
		case r.server.Running():
			a.message("Relay running at " + r.server.URL + relayOptions(r.config))
		case r.starting:
			a.message("Relay starting")
		default:
			a.message("Relay stopped · /relay help")
		}
	case "password", "start", "restart":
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
		if sub == "restart" {
			a.stopRelay()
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
				defer func() { r.starting = false }()
				if err != nil || parseErr != nil {
					a.message("Cannot load relay password · /relay password")
					return
				}
				cfg.Verify = v.Matches
				a.nativeView = a.newWebView()
				a.nativeView.otr = cfg.OTR
				// Private chats are outside a channel filter, so a filtered
				// listener shares only the ones a guest opens.
				a.nativeView.chats = cfg.Queries && len(cfg.Channels) == 0
				a.nativeView.status = !cfg.NoStatus && len(cfg.Channels) == 0
				a.nativeView.publish()
				var told map[string]time.Time
				cfg.OnLogin = func(l relayapi.Login) {
					// Guests sign in again on every reconnect, so say it once
					// per address and result, then every ten minutes.
					a.scriptPost(func() {
						if told == nil {
							told = make(map[string]time.Time)
						}
						key := l.Source + " " + l.Result
						if l.At.Sub(told[key]) < 10*time.Minute {
							return
						}
						told[key] = l.At
						a.systemLines([]string{"Relay " + l.Result + ": " + clean(l.Source) + " · /relay logins"})
					})
				}
				server, err := relayapi.Start(cfg, a.nativeView)
				if err != nil {
					a.stopRelay()
					a.message("Cannot start relay: " + clean(err.Error()))
					return
				}
				r.server = server
				a.message("Relay running at " + server.URL + " · sharing eligible channels" + relayOptions(cfg))
			})
		}()
	default:
		a.message("/relay add api PORT [IP] [-allow-plain] | add tls.api PORT CERT KEY [IP] (options -network=ID -server=NAME -channel=#NAME -read-only -chat-only -no-status -commands -moderate -queries -sync-reads -otr -trust-proxy) | networks | password | start | restart | stop | list | status | clients | logins | autostart on|off | disconnect ID | remove")
	}
}

// removeRelay stops the listener and forgets its settings and password.
func (a *app) removeRelay() {
	r := &a.native
	if r.starting || r.saving {
		a.message("Relay operation in progress")
		return
	}
	a.stopRelay()
	if err := core.UpdateConfig(func(c *core.Config) error { c.RelayListener, c.RelayAutostart = nil, false; return nil }); err != nil {
		a.message("Cannot remove relay listener")
		return
	}
	r.config = relayapi.Config{}
	store := a.keychain
	if store == nil || a.vault != nil && !a.vault.Unlocked() {
		a.message("Relay removed · its password stays saved until you /vault unlock and run /relay remove again")
		return
	}
	r.saving = true
	go func() {
		err := store.Delete(relayPasswordKey)
		a.post(func() {
			r.saving = false
			if err != nil && !errors.Is(err, credentials.ErrNotFound) {
				a.message("Relay removed, but its saved password could not be deleted")
				return
			}
			a.message("Relay removed")
		})
	}()
}

// autostartRelay starts the saved listener once per run. A manual stop wins.
func (a *app) autostartRelay() {
	if !a.persist || a.relayAutoDone || a.vault != nil && !a.vault.Unlocked() {
		return
	}
	a.relayAutoDone = true
	if cfg, err := core.LoadConfig(); err == nil || core.MissingProfiles(err) {
		if cfg.RelayAutostart && len(cfg.RelayListener) != 0 && !a.native.server.Running() {
			a.relayCommand([]string{"start"})
		}
	}
}

// systemLines puts notices in the status bar and keeps them in the current
// network's Server buffer.
func (a *app) systemLines(lines []string) {
	if n := a.selected.n; n != nil && n.state != nil && !isVirtual(a.selected) {
		for _, line := range lines {
			n.state.Buffer("Server").Append(line)
		}
		a.render()
	}
	a.message(strings.Join(lines, " · "))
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
				a.message("Relay password saved · guests need the new one · /relay start")
			})
		}(password)
	}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("Relay password · saving stops the relay", form)
}
