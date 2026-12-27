//go:build cgo && !ci

package gioui

import (
	"fmt"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/relay"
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
	source := n
	if core.IsWeeChatBackend(owner.Profile.Backend) {
		source = owner
	}
	snap := source.Diag.Snapshot(owner.Profile, n.IRC, n.Ready, n.State.Nick, channels)
	if desc := relay.Describe(owner.Relay); n.Ready && desc != "" {
		snap.Transport = desc
		snap.ApplyWeeChat(owner.Relay, n.State.Buffers, owner.WeeChatHistoryPending(), owner.Profile.WeeChat.LocalReads)
	}
	injected.ApplyDiagnostics(&snap, owner.Relay)
	if len(n.demoPing) > 0 && n.IRC == nil {
		// Demo mode and tests have no live client to measure.
		snap.Samples = n.demoPing
		if n.Ready {
			if last := n.demoPing[len(n.demoPing)-1]; last.Missed {
				snap.Latency = "No reply"
			} else {
				snap.Latency = fmt.Sprintf("%d ms", last.RTT.Milliseconds())
			}
		}
	}
	if status, ok := n.UpstreamStatus(); ok && status != "connected" {
		snap.Status, _ = injectedState(injected.NetworkState{Status: status})
	}
	return snap
}

// capCommand is /cap [offered].
func (a *App) capCommand(fields []string) {
	offered := len(fields) == 1 && strings.EqualFold(fields[0], "offered")
	if len(fields) > 1 || len(fields) == 1 && !offered {
		a.localNotice("Usage: /cap [offered]")
		return
	}
	n, _ := a.currentBuffer()
	if n != nil && core.IsWeeChatBackend(n.Profile.Backend) {
		a.localNotice(relay.Capabilities(n.WeeChatMetadata(a.sel.name), offered))
		return
	}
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
	if info.Channels != "" {
		lines = append(lines, "Channels: "+info.Channels)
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
