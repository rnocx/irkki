package tui

import (
	"fmt"
	"github.com/rivo/tview"
	"strings"
)

func (a *app) syncMonitors() {
	for _, n := range a.networks {
		if n.irc == nil {
			n.monitors = nil
			continue
		}
		if n.profile.Bouncer != "" && n.profile.NetworkID == "" {
			continue
		}
		if n.monitors == nil {
			n.monitors = map[string]bool{}
		}
		desired := map[string]bool{}
		for _, b := range n.state.Buffers {
			if b.Name == "Server" || b.Name == "" || strings.ContainsAny(b.Name[:1], "#&!+") {
				continue
			}
			desired[b.Name] = true
			if !n.monitors[b.Name] {
				n.monitors[b.Name] = true
				client, nick := n.irc, b.Name
				go client.Monitor(nick, true)
			}
		}
		for nick := range n.monitors {
			if !desired[nick] {
				delete(n.monitors, nick)
				client := n.irc
				go client.Monitor(nick, false)
			}
		}
	}
}
func (a *app) showUserInfo(nick string) {
	n := a.selected.n
	if n == nil {
		return
	}
	info, known := n.state.Roster.Info(nick)
	if r := n.whois[serverOf(n.metadata[a.selected.name])]; r != nil {
		if cached, ok := r.Info(nick); ok {
			info, known = cached, true
		}
	}
	text := "No details yet. Use /whois " + nick + " for a server lookup."
	if known {
		presence := "Unknown"
		if info.OnlineKnown {
			presence = "Offline"
			if info.Online {
				presence = "Online"
			}
		}
		account := "Unknown"
		if info.AccountKnown {
			account = info.Account
			if account == "" {
				account = "Not logged in"
			}
		}
		away := "Unknown"
		if info.AwayKnown {
			away = "No"
			if info.Away {
				away = "Yes · " + info.AwayMessage
			}
		}
		secure := "Not reported"
		if info.Secure {
			secure = "Yes"
		}
		idle := "Not reported"
		if info.IdleKnown {
			idle = fmt.Sprintf("%d seconds", info.IdleSeconds)
		}
		text = fmt.Sprintf("Presence: %s\nAccount: %s\nAway: %s\nHost: %s@%s\nReal name: %s\nServer: %s\nIdle: %s\nTLS: %s", presence, account, away, info.User, info.Host, info.RealName, info.Server, idle, secure)
	}
	if info.Channels != "" {
		text += "\nChannels: " + info.Channels
	}
	form := tview.NewForm().AddTextView("User ", clean(nick), 48, 1, false, false).AddTextView("Details ", clean(text), 48, 12, false, false)
	form.AddButton("Whois", func() { a.dismiss(); a.send("/whois " + nick) }).AddButton("Close", a.dismiss)
	a.modal("User information", form)
}
func (a *app) presenceCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "/nickmenu":
		a.nickActions()
		return true
	case "/userinfo":
		if len(fields) != 2 {
			a.message("/userinfo nickname")
		} else {
			a.showUserInfo(fields[1])
		}
		return true
	case "/query":
		if len(fields) != 2 || strings.ContainsAny(fields[1], " ,:\x01\r\n\x00#&!+") {
			a.message("/query nickname")
			return true
		}
		n := a.selected.n
		if n != nil && n.profile.Backend == "irkki" && n.relay == nil {
			a.message("Not connected to the host")
			a.input.SetText(strings.Join(fields, " "))
			return true
		}
		if n == nil {
			a.message("Select a network")
			return true
		}
		if n.relay != nil {
			return false
		}
		a.reopenClosedBuffer(n, fields[1])
		n.state.Buffer(fields[1])
		a.selectBuffer(selection{n, fields[1]})
		return true
	case "/whois":
		if len(fields) != 2 {
			a.message("/whois nickname")
			return true
		}
		n := a.selected.n
		if n == nil || n.irc == nil {
			return false
		}
		client, nick := n.irc, fields[1]
		go func() {
			err := client.Whois(nick)
			if err != nil {
				a.post(func() { a.message(err.Error()) })
			}
		}()
		return true
	}
	return false
}
