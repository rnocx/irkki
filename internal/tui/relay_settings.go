//go:build !noweb

package tui

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/web"
)

func relayPages() []settingsPage {
	return []settingsPage{
		{"relay", "Relay", "Let another Irkki connect to this one. Saved as soon as the listener is valid.", (*settingsScreen).relayListener},
		{"access", "Relay access", "What someone with the relay password can see and do.", (*settingsScreen).relayAccess},
		{"web", "Web access", "Chat from a browser. It listens on this machine only, so put a proxy in front to reach it from elsewhere.", (*settingsScreen).webAccess},
	}
}

func relaySections() []settingsSection {
	return []settingsSection{
		{"relay", []string{"listener"}, "Relay", func(*app) string { return "listener, password, autostart" }, openOnScreen("relay"), nil},
		{"access", []string{"guests"}, "Relay access", func(*app) string { return "what guests can see and do" }, openOnScreen("access"), nil},
		{"web", []string{"browser"}, "Web access", func(*app) string { return "address, origin, password" }, openOnScreen("web"), nil},
	}
}

// relayArgs writes a listener back as the arguments /relay add takes, which is
// how the config file keeps it.
func relayArgs(c relayapi.Config) []string {
	ip, port, _ := net.SplitHostPort(c.Address)
	args := []string{"api", port}
	if c.Cert != "" || c.Key != "" {
		args = []string{"tls.api", port, c.Cert, c.Key}
	}
	args = append(args, ip)
	switch {
	case c.ReadOnly:
		args = append(args, "-read-only")
	case c.Commands && c.Moderate && c.Queries:
		// The default.
	case !c.Commands && !c.Moderate && !c.Queries:
		args = append(args, "-chat-only")
	default:
		for _, f := range []struct {
			on   bool
			flag string
		}{{c.Commands, "-commands"}, {c.Moderate, "-moderate"}, {c.Queries, "-queries"}} {
			if f.on {
				args = append(args, f.flag)
			}
		}
	}
	for _, f := range []struct {
		on   bool
		flag string
	}{{c.NoStatus, "-no-status"}, {c.OTR, "-otr"}, {c.SyncReads, "-sync-reads"}, {c.TrustProxy, "-trust-proxy"}, {c.AllowPlain && c.Cert == "", "-allow-plain"}} {
		if f.on {
			args = append(args, f.flag)
		}
	}
	// Options are read from the end, so filters go in backwards to keep order.
	for _, f := range []struct {
		flag   string
		values []string
	}{{"-network=", c.Networks}, {"-server=", c.Servers}, {"-channel=", c.Channels}} {
		for _, v := range slices.Backward(f.values) {
			args = append(args, f.flag+v)
		}
	}
	return args
}

// savedRelay reads the listener from the config file. ok is false when there is
// none, and err is set when there is one that can't be understood.
func savedRelay() (c relayapi.Config, ok, autostart bool, err error) {
	settings, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		return c, false, false, errors.New("Cannot load relay settings")
	}
	if len(settings.RelayListener) == 0 {
		return c, false, settings.RelayAutostart, nil
	}
	c, err = relayConfig(settings.RelayListener)
	if err != nil {
		return c, false, settings.RelayAutostart, errors.New("The saved listener is invalid · fix it with /relay add")
	}
	return c, true, settings.RelayAutostart, nil
}

// relayForm is the listener being edited. It can be incomplete, and is saved
// whenever it is valid.
type relayForm struct {
	relayapi.Config
	ip, port string
}

func newRelayForm() (*relayForm, bool, error) {
	c, ok, autostart, err := savedRelay()
	if err != nil {
		return nil, autostart, err
	}
	if !ok {
		c = relayapi.Config{Address: "127.0.0.1:9000", Queries: true}
		c.Commands, c.Moderate = true, true
	}
	f := &relayForm{Config: c}
	f.ip, f.port, _ = net.SplitHostPort(c.Address)
	return f, autostart, nil
}

// answer runs a command and shows what it said at once. A command that is
// still working reports again when it finishes.
func (s *settingsScreen) answer(run func()) {
	before := s.a.statusBase
	run()
	if s.a.statusBase != before {
		s.note = s.a.statusBase
	}
	s.refresh()
}

// saved records the outcome of a change and returns it. A failure stays on the
// page until a later change is saved.
func (s *settingsScreen) saved(err error) error {
	s.problem = ""
	if err != nil {
		s.problem = err.Error()
	}
	s.refresh()
	return err
}

func (s *settingsScreen) saveRelay(f *relayForm) error { return s.saved(s.writeRelay(f)) }

func (s *settingsScreen) writeRelay(f *relayForm) error {
	if (f.Cert == "") != (f.Key == "") {
		return errors.New("Not saved yet: TLS needs both a certificate and a key")
	}
	f.Address = net.JoinHostPort(f.ip, f.port)
	args := relayArgs(f.Config)
	cfg, err := relayConfig(args)
	if err != nil {
		return fmt.Errorf("Not saved yet: %w", err)
	}
	// The parsed form has absolute certificate paths, as /relay add saves.
	args = relayArgs(cfg)
	if core.UpdateConfig(func(c *core.Config) error { c.RelayListener = args; return nil }) != nil {
		return errors.New("Cannot save the relay listener")
	}
	r := &s.a.native
	note := "Saved"
	if !r.server.Running() && !r.starting {
		r.config = cfg
	} else if !slices.Equal(relayArgs(r.config), args) {
		note = "Saved · restart the relay to apply"
		if n := len(r.server.Clients()); n > 0 {
			note += " · " + strconv.Itoa(n) + " connected will be disconnected"
		}
	}
	s.note = note
	return nil
}

// relayState is the line above the listener's buttons.
func (a *app) relayState() string {
	r := &a.native
	switch {
	case r.server.Running():
	case r.starting:
		return "Starting…"
	default:
		return "Stopped"
	}
	state := "Running at " + r.server.URL
	if saved, ok, _, _ := savedRelay(); ok && !slices.Equal(relayArgs(r.config), relayArgs(saved)) {
		state += " · restart to apply the saved settings"
	}
	return state
}

// check is a toggle that saves the listener. A change that can't be saved is
// undone, so the box always shows what the file says.
func (s *settingsScreen) check(f *relayForm, label, hint string, value *bool) {
	var box *tview.Checkbox
	box = s.toggle(label, hint, func() bool { return *value }, func(on bool) {
		if on == *value {
			return
		}
		*value = on
		if err := s.saveRelay(f); err != nil {
			*value = !on
			box.SetChecked(!on)
			s.fail(err)
		}
	})
}

// field is a text field that does nothing until its value changes.
func (s *settingsScreen) field(label, hint, value, placeholder string, set func(string) error) {
	last := value
	commit := func(text string) error {
		text = strings.TrimSpace(text)
		if text == last && s.problem == "" {
			return nil
		}
		err := set(text)
		if err == nil {
			last = text
		}
		return err
	}
	in := s.text(label, hint, value, placeholder, commit)
	// A click elsewhere leaves the field without a key press.
	in.SetBlurFunc(func() {
		if strings.TrimSpace(in.GetText()) != last {
			s.fail(commit(in.GetText()))
		}
	})
}

func (s *settingsScreen) relayListener() {
	a := s.a
	f, autostart, err := newRelayForm()
	if err != nil {
		s.info(err.Error(), 3)
		return
	}
	save := func(value *string) func(string) error {
		return func(text string) error {
			*value = text
			return s.saveRelay(f)
		}
	}
	s.field("Listen address", "127.0.0.1 keeps it on this machine. Use an address others can reach together with TLS.", f.ip, "127.0.0.1", save(&f.ip))
	s.field("Port", "A port from 1 to 65535.", f.port, "9000", save(&f.port))
	s.field("TLS certificate", "Path to a certificate file. Leave both empty for plain HTTP.", f.Cert, "", save(&f.Cert))
	s.field("TLS key", "Path to the certificate's key file.", f.Key, "", save(&f.Key))
	s.check(f, "Allow plain HTTP", "Accept HTTP on an address other machines reach. The password and chat are then readable on the way.", &f.AllowPlain)
	s.check(f, "Trust proxy addresses", "Behind a reverse proxy on this machine, take each guest's address from the proxy.", &f.TrustProxy)
	s.toggle("Start with Irkki", "Start the relay when Irkki starts.", func() bool { return autostart }, func(on bool) {
		s.answer(func() { a.relayCommand([]string{"autostart", map[bool]string{true: "on", false: "off"}[on]}) })
	})
	run := func(sub string) func() {
		return func() {
			s.commitFocused()
			// Starting now would run something other than what the page shows.
			if sub != "stop" && s.problem != "" {
				s.note = s.problem
				return
			}
			s.answer(func() { a.relayCommand([]string{sub}) })
		}
	}
	s.button("Start", "Run the saved listener.", run("start"))
	s.button("Restart", "Apply the saved settings. Everyone connected is disconnected.", run("restart"))
	s.button("Stop", "Stop the relay and disconnect everyone.", run("stop"))
	s.button("Password…", "Set the password guests sign in with. Saving it stops the relay.", func() {
		if a.native.starting || a.native.saving {
			s.note = "Relay operation in progress"
		} else if a.relayStoreReady() {
			s.suspend(a.relayPassword)
		}
	})
	s.state = a.relayState
	s.info(a.relayState(), 3)
}

func (s *settingsScreen) relayAccess() {
	f, _, err := newRelayForm()
	if err != nil {
		s.info(err.Error(), 3)
		return
	}
	var permissions []*tview.Checkbox
	var values []*bool
	syncing := false
	sync := func() {
		syncing = true
		for i, box := range permissions {
			box.SetChecked(*values[i]).SetDisabled(f.ReadOnly)
		}
		syncing = false
	}
	// Turning read only off again restores what it took away, and no more.
	var before relayapi.Config
	var only *tview.Checkbox
	only = s.toggle("Read only", "Guests read channels and history and can change nothing. Turning this on turns the other permissions off.", func() bool { return f.ReadOnly }, func(on bool) {
		if on == f.ReadOnly {
			return
		}
		old := f.Config
		if on {
			before = f.Config
			f.Commands, f.Moderate, f.Queries, f.OTR, f.SyncReads = false, false, false, false, false
		} else {
			f.Commands, f.Moderate, f.Queries, f.OTR, f.SyncReads = before.Commands, before.Moderate, before.Queries, before.OTR, before.SyncReads
		}
		f.ReadOnly = on
		if err := s.saveRelay(f); err != nil {
			f.Config = old
			only.SetChecked(old.ReadOnly)
			s.fail(err)
		}
		sync()
	})
	for _, p := range []struct {
		label, hint string
		value       *bool
	}{
		{"Private chats", "Share private chats. Guests can read them, write in them and close them.", &f.Queries},
		{"Commands", "Join, part, close, topic, nick, away, invite and WHOIS.", &f.Commands},
		{"Moderation", "Op, voice, kick, ban and mode.", &f.Moderate},
		{"Sync read state", "Reading a channel on a guest marks it read here.", &f.SyncReads},
		{"OTR chats", "Share encrypted chats as plain text. Needs private chats and no channel filter.", &f.OTR},
	} {
		permissions = append(permissions, s.toggle(p.label, p.hint, func() bool { return *p.value }, func(on bool) {
			if syncing || on == *p.value {
				return
			}
			old := f.Config
			*p.value = on
			// OTR needs private chats, so it goes with them.
			if p.value == &f.Queries && !on {
				f.OTR = false
			}
			if err := s.saveRelay(f); err != nil {
				f.Config = old
				s.fail(err)
			}
			sync()
		}))
		values = append(values, p.value)
	}
	sync()
	var status *tview.Checkbox
	status = s.toggle("Server buffers", "Share each network's server buffer. A channel filter always withholds them.", func() bool { return !f.NoStatus }, func(on bool) {
		if on == !f.NoStatus {
			return
		}
		f.NoStatus = !on
		if err := s.saveRelay(f); err != nil {
			f.NoStatus = on
			status.SetChecked(!on)
			s.fail(err)
		}
	})
	list := func(label, hint string, value *[]string) {
		s.field(label, hint, strings.Join(*value, ", "), "all", func(text string) error {
			*value = strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' })
			return s.saveRelay(f)
		})
	}
	list("Only channels", "Exact channel names, separated by commas. Private chats already open are then left out.", &f.Channels)
	list("Only networks", "Network IDs, as /relay networks lists them.", &f.Networks)
	list("Only servers", "Server names on a WeeChat or other relay connection.", &f.Servers)
	s.state = s.a.relayState
	s.info(s.a.relayState(), 3)
}

func (s *settingsScreen) webAccess() {
	a := s.a
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		s.info("Cannot load web settings", 2)
		return
	}
	settings := core.DefaultWebSettings()
	if cfg.Web != nil {
		settings = *cfg.Web
	}
	write := func() error {
		if err := web.ValidateSettings(settings); err != nil {
			return fmt.Errorf("Not saved yet: %w", err)
		}
		saved := settings
		if core.UpdateConfig(func(c *core.Config) error { c.Web = &saved; return nil }) != nil {
			return errors.New("Cannot save web settings")
		}
		s.note = "Saved"
		if a.browser.server != nil {
			s.note = "Saved · stop and start web access to apply"
		}
		return nil
	}
	save := func() error { return s.saved(write()) }
	s.field("Listen address", "A loopback address such as 127.0.0.1.", settings.Listen, "127.0.0.1", func(text string) error {
		settings.Listen = text
		return save()
	})
	s.field("Port", "A port from 1 to 65535.", strconv.Itoa(settings.Port), "8080", func(text string) error {
		settings.Port, _ = strconv.Atoi(text)
		return save()
	})
	s.field("HTTPS origin", "The address people open when a proxy serves it over HTTPS. Empty for use on this machine.", settings.HTTPSOrigin, "https://chat.example.com", func(text string) error {
		settings.HTTPSOrigin = text
		return save()
	})
	s.toggle("Trust proxy addresses", "Take each visitor's address from the proxy. Needs an HTTPS origin.", func() bool { return settings.TrustProxyIP }, func(on bool) {
		settings.TrustProxyIP = on
		s.fail(save())
	})
	run := func(sub string) func() {
		return func() {
			s.commitFocused()
			if sub != "stop" && s.problem != "" {
				s.note = s.problem
				return
			}
			s.answer(func() { a.webCommand([]string{sub}) })
		}
	}
	s.button("Start", "Start web access.", run("start"))
	s.button("Stop", "Stop web access and sign everyone out.", run("stop"))
	s.button("Password…", "Set the web password. Saving it stops web access.", func() {
		if !a.webReady() {
			s.note = a.statusBase
			return
		}
		s.suspend(a.webPasswordDialog)
	})
	s.state = func() string {
		if a.browser.server != nil {
			return "Running at " + a.browser.server.Origin
		}
		return "Stopped"
	}
	s.info(s.state(), 3)
}
