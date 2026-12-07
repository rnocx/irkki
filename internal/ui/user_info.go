package ui

import (
	"fmt"
	"fyne.io/fyne/v2/dialog"
	"strings"
)

func (v *view) userInfoText(nick string) string {
	info, known := v.roster.Info(nick)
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
func (v *view) showUserInfo(nick string) { dialog.ShowInformation(nick, v.userInfoText(nick), v.w) }
