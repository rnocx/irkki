//go:build cgo && !ci

package gioui

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/url"
	"strconv"
	"strings"

	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
)

// The tabs of the Connections window's editor.
const (
	tabGeneral = iota
	tabLogin
	tabChannels
	tabSSH
	tabAdvanced
	tabNetworks // only for bouncers and relays; see visibleTabs
	tabCount
)

var tabNames = [tabCount]string{"General", "Login", "Channels", "SSH & TLS", "Advanced", "Networks"}

// connKinds are the connection types a profile can have. tag is the short
// name on the list rows.
var connKinds = []struct{ label, tag, backend, bouncer string }{
	{"Direct IRC", "IRC", "", ""},
	{"soju", "soju", "", "soju"},
	{"ZNC", "ZNC", "", "znc"},
	{"WeeChat relay", "WeeChat", "weechat", ""},
	{"Injected API", "Injected", "injected-api", ""},
}

// directBackend reports whether a profile talks IRC itself. A hand-written
// config may say "irc" where the form leaves the backend empty.
func directBackend(kind string) bool { return kind == "" || kind == "irc" }

func kindOf(p core.Profile) int {
	backend := p.Backend
	if directBackend(backend) {
		backend = ""
	}
	for i, k := range connKinds {
		if k.backend == backend && k.bouncer == p.Bouncer {
			return i
		}
	}
	return 0
}

func newProfileID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// connForm is the editor on the right of the Connections window: one set of
// fields that is loaded from a profile and read back into one.
type connForm struct {
	countUnmarked                                  widget.Bool
	testToken                                      widget.Clickable
	kind                                           int // index into connKinds
	kindChips                                      [5]widget.Clickable
	name, server, port, nick, sasl, pass, channels widget.Editor
	tls, remember, onStart, reconnect              widget.Bool
	tr                                             transportForm
}

func (f *connForm) relay() bool { return connKinds[f.kind].backend != "" }

// splitServer is the Server and Port fields of a profile's address: host and
// port for IRC, the whole URL for a relay.
func splitServer(p core.Profile) (server, port string) {
	if connKinds[kindOf(p)].backend != "" {
		return p.Address, ""
	}
	if h, pt, err := net.SplitHostPort(p.Address); err == nil {
		return h, pt
	}
	return p.Address, ""
}

// defaultPort is what an empty Port field means.
func defaultPort(tls bool) string {
	if tls {
		return "6697"
	}
	return "6667"
}

// lineEditors are the single-line fields; Enter in one runs the main action.
func (f *connForm) lineEditors() []*widget.Editor {
	return []*widget.Editor{&f.name, &f.server, &f.port, &f.nick, &f.sasl, &f.pass,
		&f.tr.host, &f.tr.port, &f.tr.key, &f.tr.known, &f.tr.secret, &f.tr.ca, &f.tr.tlsName, &f.tr.bind}
}

// load fills every field from a profile and forgets typed secrets.
func (f *connForm) load(p core.Profile) {
	for _, e := range f.lineEditors() {
		e.SingleLine, e.Submit = true, true
	}
	f.pass.Mask = '•'
	f.channels.SingleLine = false
	f.kind = kindOf(p)
	server, port := splitServer(p)
	f.name.SetText(p.Name)
	f.server.SetText(server)
	f.port.SetText(port)
	f.nick.SetText(p.Nick)
	f.sasl.SetText(p.SASLUser)
	f.pass.SetText("")
	f.channels.SetText(strings.Join(p.Channels, "\n"))
	f.tls.Value = !p.DisableTLS
	f.remember.Value = p.RememberPassword
	f.onStart.Value = p.ConnectOnStart
	f.countUnmarked.Value = p.InjectedCountUnmarked
	f.reconnect.Value = p.Reconnect
	f.tr.load(p)
}

// signature changes whenever anything the user can edit changes. A password
// only counts while it is going to be saved.
func (f *connForm) signature() string {
	var b strings.Builder
	w := func(s string) { b.WriteString(s); b.WriteByte(0) }
	flag := func(v bool) {
		if v {
			w("1")
		} else {
			w("0")
		}
	}
	w(strconv.Itoa(f.kind))
	for _, e := range []*widget.Editor{&f.name, &f.server, &f.port, &f.nick, &f.sasl, &f.channels} {
		w(e.Text())
	}
	flag(f.tls.Value)
	flag(f.remember.Value)
	flag(f.onStart.Value)
	flag(f.reconnect.Value)
	flag(f.countUnmarked.Value)
	if f.remember.Value {
		w(f.pass.Text())
	}
	t := &f.tr
	flag(t.ssh.Value)
	flag(t.remember.Value)
	w(strconv.Itoa(t.mode))
	for _, e := range []*widget.Editor{&t.host, &t.port, &t.key, &t.known, &t.ca, &t.tlsName, &t.bind} {
		w(e.Text())
	}
	if t.remember.Value {
		w(t.secret.Text())
	}
	return b.String()
}

// formErr is one problem with the form. empty marks a required field left
// blank, which a new connection does not complain about until it is filled.
type formErr struct {
	field string
	tab   int
	msg   string
	empty bool
}

// build reads the form onto base, which keeps everything the form does not
// edit. The returned errors say why the result must not be saved.
func (f *connForm) build(base core.Profile, taken func(name string) bool) (core.Profile, []formErr) {
	var errs []formErr
	add := func(field string, tab int, msg string) { errs = append(errs, formErr{field, tab, msg, false}) }
	missing := func(field string, tab int, msg string) { errs = append(errs, formErr{field, tab, msg, true}) }

	p := base
	k := connKinds[f.kind]
	// Leave both keys as written unless the type changed: a saved password is
	// filed under them.
	if f.kind != kindOf(base) {
		p.Backend, p.Bouncer = k.backend, k.bouncer
	}
	p.Name = strings.TrimSpace(f.name.Text())
	p.Nick = strings.TrimSpace(f.nick.Text())
	p.SASLUser = strings.TrimSpace(f.sasl.Text())
	p.Channels = strings.FieldsFunc(f.channels.Text(), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' })
	p.DisableTLS = !f.tls.Value
	p.RememberPassword = f.remember.Value
	p.ConnectOnStart = f.onStart.Value
	p.InjectedCountUnmarked = core.IsInjectedBackend(k.backend) && f.countUnmarked.Value
	p.Reconnect = f.reconnect.Value

	switch {
	case p.Name == "":
		missing("name", tabGeneral, "Give the connection a name.")
	case taken != nil && taken(p.Name):
		add("name", tabGeneral, "Another connection already has this name.")
	}

	server := strings.TrimSpace(f.server.Text())
	if f.relay() && core.IsInjectedBackend(k.backend) {
		// The developer pages give https://injected-irc.com/api/v1; a bare
		// host or host:port works too.
		p.Address = server
		if server == "" {
			missing("server", tabGeneral, "Enter the Injected server, such as https://injected-irc.com/api/v1.")
		} else if addr, err := injected.NormalizeAddress(server, !f.tls.Value); err != nil {
			add("server", tabGeneral, "Enter the Injected server, such as https://injected-irc.com/api/v1.")
		} else {
			p.Address = addr
		}
		if p.Nick == "" {
			p.Nick = "irkki"
		}
		p.Channels, p.SASLUser = nil, ""
	} else if f.relay() {
		p.Address = server
		u, err := url.Parse(server)
		switch {
		case server == "":
			missing("server", tabGeneral, "Enter the relay URL, such as wss://host:9001/api.")
		case err != nil || !strings.Contains(server, "://") || u.Hostname() == "":
			add("server", tabGeneral, "Enter the relay URL, such as wss://host:9001/api.")
		}
		if p.Nick == "" {
			p.Nick = "irkki"
		}
		p.Channels, p.SASLUser = nil, ""
	} else {
		port := strings.TrimSpace(f.port.Text())
		if port == "" {
			port = defaultPort(f.tls.Value)
		}
		p.Address = net.JoinHostPort(server, port)
		switch {
		case server == "":
			missing("server", tabGeneral, "Enter the server, such as irc.libera.chat.")
		case strings.ContainsAny(server, " \t\r\n/@:") && !strings.Contains(server, "::"):
			add("server", tabGeneral, "Enter the host name only; the port goes in its own field.")
		}
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			add("port", tabGeneral, "Use a port from 1 to 65535.")
		}
		switch {
		case p.Nick == "":
			missing("nick", tabGeneral, "Enter a nickname.")
		case strings.ContainsAny(p.Nick, " \r\n\x00:"):
			add("nick", tabGeneral, "A nickname cannot contain spaces or colons.")
		}
	}

	if len(p.Channels) == 0 {
		p.Channels = nil
	}
	if len(p.Channels) > 20 {
		add("channels", tabChannels, "Up to 20 autojoin channels are supported.")
	}
	for _, ch := range p.Channels {
		if !isChannel(ch) || strings.ContainsAny(ch, " \r\n\x00:") {
			add("channels", tabChannels, "“"+ch+"” is not a channel name.")
			break
		}
	}
	if p.Bouncer != "" && (p.SASLUser == "" || strings.ContainsAny(p.SASLUser, "/ \r\n\x00:")) {
		msg := "Enter your bouncer username without /network."
		if p.SASLUser == "" {
			missing("sasl", tabLogin, msg)
		} else {
			add("sasl", tabLogin, msg)
		}
	}
	// A saved password is tied to the server it was saved for, so changing the
	// server needs it again instead of sending it somewhere new.
	if p.RememberPassword && base.RememberPassword && f.pass.Text() == "" &&
		core.CredentialKey(p, false) != core.CredentialKey(base, false) {
		add("pass", tabLogin, "The saved password belongs to the old server. Enter it again to keep saving it.")
	}

	if p.RememberPassword && f.pass.Text() == "" && !(base.RememberPassword && core.CredentialKey(p, false) == core.CredentialKey(base, false)) {
		missing("pass", tabLogin, "Enter the password to save it.")
	}

	bindErr := core.ValidateBind(strings.TrimSpace(f.tr.bind.Text()))
	if bindErr != nil {
		add("bind", tabAdvanced, bindErr.Error())
	}
	if err := f.tr.apply(&p); err != nil {
		if bindErr == nil { // apply reports the bind address first
			add("ssh", tabSSH, err.Error())
		}
	} else if p.SSHHost != "" && p.RememberSSH && f.tr.secret.Text() == "" {
		switch {
		case !base.RememberSSH:
			missing("ssh", tabSSH, "Enter the SSH secret to save it.")
		case core.CredentialKey(p, true) != core.CredentialKey(base, true):
			add("ssh", tabSSH, "The saved SSH secret belongs to the old SSH settings. Enter it again to keep saving it.")
		}
	}
	// An address typed here lifts the limit on one a relay guest chose.
	p.PublicOnly = base.PublicOnly && p.Address == base.Address
	return p, errs
}

// connectErrors are the extra checks a connection attempt needs: a login has
// to be complete. secretKnown is true when a password is stored or written in
// the configuration file.
func connectErrors(p core.Profile, typed string, secretKnown bool) []formErr {
	have := typed != "" || secretKnown
	switch {
	case p.Backend == "weechat" && !have:
		return []formErr{{"pass", tabLogin, "Enter the relay password.", false}}
	case core.IsInjectedBackend(p.Backend) && !have:
		return []formErr{{"pass", tabLogin, "Enter an Injected API token (Account settings, API tokens).", false}}
	case directBackend(p.Backend) && p.Bouncer != "" && !have:
		return []formErr{{"pass", tabLogin, "Enter the bouncer password.", false}}
	case directBackend(p.Backend) && p.Bouncer == "" && (p.SASLUser == "") != !have:
		if p.SASLUser == "" {
			return []formErr{{"sasl", tabLogin, "Enter the account username too, or clear the password.", false}}
		}
		return []formErr{{"pass", tabLogin, "Enter the account password too, or clear the username.", false}}
	}
	return nil
}

// firstErrs maps each field to its first message.
func firstErrs(errs []formErr) map[string]string {
	out := map[string]string{}
	for _, e := range errs {
		if _, ok := out[e.field]; !ok {
			out[e.field] = e.msg
		}
	}
	return out
}

// onlyEmpty reports whether every problem is a required field left blank.
func onlyEmpty(errs []formErr) bool {
	for _, e := range errs {
		if !e.empty {
			return false
		}
	}
	return true
}

// copyEdited copies the fields the Connections window edits from src to dst,
// leaving buffer state and anything else dst carries alone.
func copyEdited(dst *core.Profile, src core.Profile) {
	dst.InjectedCountUnmarked = src.InjectedCountUnmarked
	dst.Name, dst.Address, dst.Nick, dst.SASLUser = src.Name, src.Address, src.Nick, src.SASLUser
	dst.Channels = append([]string(nil), src.Channels...)
	dst.DisableTLS, dst.RememberPassword, dst.Reconnect, dst.ConnectOnStart = src.DisableTLS, src.RememberPassword, src.Reconnect, src.ConnectOnStart
	dst.Backend, dst.Bouncer = src.Backend, src.Bouncer
	dst.SSHHost, dst.SSHPort, dst.SSHKey, dst.SSHKnownHosts, dst.SSHAuth = src.SSHHost, src.SSHPort, src.SSHKey, src.SSHKnownHosts, src.SSHAuth
	dst.SSHSecret, dst.RememberSSH = src.SSHSecret, src.RememberSSH
	dst.CAFile, dst.TLSName, dst.BindAddress = src.CAFile, src.TLSName, src.BindAddress
	dst.TLSPin, dst.TLSPinFor = src.TLSPin, src.TLSPinFor
	dst.PublicOnly = src.PublicOnly
}

// profileHost is the host shown after a profile's nickname.
func profileHost(p core.Profile) string {
	if strings.Contains(p.Address, "://") {
		if u, err := url.Parse(p.Address); err == nil && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	if h, _, err := net.SplitHostPort(p.Address); err == nil {
		return h
	}
	return p.Address
}

// target is the address the tunnel test has to reach, as typed.
func (f *connForm) target() string {
	server := strings.TrimSpace(f.server.Text())
	if f.relay() {
		return server
	}
	port := strings.TrimSpace(f.port.Text())
	if port == "" {
		port = defaultPort(f.tls.Value)
	}
	return net.JoinHostPort(server, port)
}
