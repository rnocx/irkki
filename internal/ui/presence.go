package ui

import (
	"github.com/rnocx/irkki/internal/irc"
	"strings"
)

func (v *view) monitorPrivate(nick string, enabled bool) {
	if nick == "Server" || isChannel(nick) || v.bouncerControl {
		return
	}
	if client, ok := v.client.(*irc.Client); ok {
		go client.Monitor(nick, enabled)
	}
}
func (v *view) presenceEvent(m irc.Message) bool {
	if m.Command == "001" || m.Command == "005" {
		for _, name := range v.channels {
			v.monitorPrivate(name, true)
		}
	}
	if m.Command != "730" && m.Command != "731" {
		return false
	}
	if len(m.Params) < 2 {
		return true
	}
	for _, mask := range strings.Split(m.Params[1], ",") {
		nick, _, _ := strings.Cut(mask, "!")
		for _, name := range v.channels {
			if v.roster.Same(name, nick) {
				state := "offline"
				if m.Command == "730" {
					state = "online"
				}
				v.addLine(name, chatLine{Text: nick + " is " + state}, false)
			}
		}
	}
	v.render()
	return true
}
