//go:build cgo && !ci

package gioui

import (
	"fmt"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/scripthost"
)

// snapshot is the diagnostics of one network, as /netstatus shows them.
func (a *App) snapshot(n *network) core.NetworkSnapshot {
	channels := 0
	for _, name := range n.Buffers() {
		if isChannel(name) && (!n.Ready || n.State.Roster.Has(name)) {
			channels++
		}
	}
	owner := n
	if n.Parent != nil && n.IRC == nil {
		owner = a.netOf(n.Parent)
	}
	return n.Diag.Snapshot(owner.Profile, n.IRC, n.Ready, n.State.Nick, channels)
}

// netstatus is /netstatus: latency, the negotiated IRCv3 features, connection
// events and a report that is safe to paste into a bug report.
func (a *App) netstatus() {
	nets := a.sidebarNetworks()
	if len(nets) == 0 {
		a.localNotice("No networks yet. Press Ctrl+N to connect.")
		return
	}
	var out []string
	var report string
	current, _ := a.currentBuffer()
	for _, n := range nets {
		s := a.snapshot(n)
		name := scripthost.Clean(n.Label())
		out = append(out, "== "+name+" · "+s.Status, s.Overview(), "", "Latency: "+s.PingSummary())
		if spark := s.Sparkline(); spark != "" {
			out = append(out, spark)
		}
		out = append(out, "", "Capabilities", s.CapabilityText(), "", "Recent events", s.ServerLog(), "")
		if n == current || report == "" {
			report = s.Report()
		}
	}
	a.showNotice("Network status", strings.TrimRight(strings.Join(out, "\n"), "\n"))
	a.notice.mono = true
	a.notice.copyText = report
}

// capCommand is /cap [offered].
func (a *App) capCommand(fields []string) {
	offered := len(fields) == 1 && strings.EqualFold(fields[0], "offered")
	if len(fields) > 1 || len(fields) == 1 && !offered {
		a.localNotice("Usage: /cap [offered]")
		return
	}
	n, _ := a.currentBuffer()
	if n == nil || n.IRC == nil {
		a.localNotice("Select a connected IRC network (WeeChat Relay has no IRCv3 negotiation).")
		return
	}
	label, caps := "IRCv3 capabilities: ", n.IRC.Capabilities()
	if offered {
		label, caps = "Server-advertised capabilities: ", n.IRC.AdvertisedCapabilities()
	}
	list := "none"
	if len(caps) > 0 {
		list = strings.Join(caps, ", ")
	}
	a.localNotice(label + list)
}

// userInfo is /userinfo nick: what the shared channels have told us.
func (a *App) userInfo(nick string) {
	n, _ := a.currentBuffer()
	if n == nil {
		a.localNotice("Select a network first.")
		return
	}
	a.showNotice(nick, userInfoText(n, nick))
}

func userInfoText(n *network, nick string) string {
	info, known := n.State.Roster.Info(nick)
	if !known {
		return "No shared-channel details yet. Use Whois for a server lookup."
	}
	account := "Unknown (not supplied by server)"
	if info.AccountKnown {
		account = info.Account
		if account == "" {
			account = "Not logged in"
		}
	}
	state := "Away status not supplied yet"
	if info.AwayKnown {
		state = "Not marked away"
	}
	if info.Away {
		state = "Away"
		if info.AwayMessage != "" {
			state += ": " + info.AwayMessage
		}
	}
	lines := []string{"Account: " + account, "Status: " + state}
	if info.OnlineKnown {
		online := "Offline"
		if info.Online {
			online = "Online"
		}
		lines = append(lines, "Presence: "+online)
	}
	if info.Server != "" {
		lines = append(lines, "Server: "+info.Server)
	}
	if info.IdleKnown {
		lines = append(lines, fmt.Sprintf("Idle: %d seconds", info.IdleSeconds))
	}
	if info.Secure {
		lines = append(lines, "TLS: yes")
	}
	if info.RealName != "" {
		lines = append(lines, "Real name: "+info.RealName)
	}
	if info.User != "" || info.Host != "" {
		lines = append(lines, "Host: "+info.User+"@"+info.Host)
	}
	return strings.Join(lines, "\n")
}
