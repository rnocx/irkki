package tui

import (
	"github.com/rnocx/irkki/internal/relay"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// capCommand handles /cap [offered]: the IRCv3 capabilities this connection
// negotiated, or everything the server advertised. The answer goes into the
// current buffer as a local line, since the list is too long for the status bar.
func (a *app) capCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "/cap") {
		return false
	}
	offered := len(fields) == 2 && strings.EqualFold(fields[1], "offered")
	if len(fields) > 2 || (len(fields) == 2 && !offered) {
		a.message("Usage: /cap [offered]")
		return true
	}
	n := a.selected.n
	if n != nil && core.IsWeeChatBackend(n.profile.Backend) {
		n.state.Buffer(a.selected.name).Add(core.Entry{Text: relay.Capabilities(n.metadata[a.selected.name], offered), At: time.Now()})
		a.render()
		return true
	}
	if n == nil || n.irc == nil {
		a.message("Select a connected IRC network (WeeChat Relay has no IRCv3 negotiation)")
		return true
	}
	label := "IRCv3 capabilities: "
	caps := n.irc.Capabilities()
	if offered {
		label, caps = "Server-advertised capabilities: ", n.irc.AdvertisedCapabilities()
	}
	list := "none"
	if len(caps) > 0 {
		list = strings.Join(caps, ", ")
	}
	n.state.Buffer(a.selected.name).Add(core.Entry{Text: label + list, At: time.Now()})
	a.render()
	return true
}
