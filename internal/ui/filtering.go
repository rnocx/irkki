package ui

import (
	"fyne.io/fyne/v2/dialog"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"strings"
	"time"
)

// '*' and '?' are the only mask operators; brackets in IRC nicks stay literal.
func wildcard(pattern, text string) bool {
	p, t := []rune(pattern), []rune(text)
	i, j, star, back := 0, 0, -1, 0
	for j < len(t) {
		if i < len(p) && (p[i] == '?' || p[i] == t[j]) {
			i++
			j++
		} else if i < len(p) && p[i] == '*' {
			star = i
			i++
			back = j
		} else if star >= 0 {
			back++
			j = back
			i = star + 1
		} else {
			return false
		}
	}
	for i < len(p) && p[i] == '*' {
		i++
	}
	return i == len(p)
}
func (v *view) ignored(prefix string) bool {
	nick, _, _ := strings.Cut(prefix, "!")
	for _, rule := range v.ignoreRules {
		rule = strings.TrimSpace(rule)
		if rule == "" {
			continue
		}
		text := nick
		if strings.Contains(rule, "!") {
			text = prefix
		}
		if wildcard(v.roster.Fold(rule), v.roster.Fold(text)) {
			return true
		}
	}
	return false
}

// editIgnoreRules adds or removes one rule on this view and saves the list. It
// shows no dialog, so a script editing the list cannot stack up pop-ups.
func (v *view) editIgnoreRules(rule string, remove bool) bool {
	out, ok := core.EditIgnores(v.roster, v.ignoreRules, rule, remove)
	if !ok {
		return false
	}
	v.ignoreRules = out
	v.app.Preferences().SetString("ignoreRules", strings.Join(out, ","))
	return true
}
func (v *view) setIgnore(rule string, remove bool) {
	rule = strings.TrimSpace(rule)
	if rule == "" {
		v.showSettings()
		return
	}
	if len(rule) > 128 || strings.ContainsAny(rule, " \r\n\x00,") {
		dialog.ShowInformation("Invalid ignore", "Use a nickname or nick!user@host mask (with * or ?).", v.w)
		return
	}
	out := []string{}
	found := false
	for _, old := range v.ignoreRules {
		if v.roster.Same(old, rule) {
			found = true
			if remove {
				continue
			}
		}
		out = append(out, old)
	}
	if !remove && !found {
		if len(out) >= 100 {
			dialog.ShowInformation("Ignore list full", "Up to 100 ignore rules can be saved.", v.w)
			return
		}
		out = append(out, rule)
	}
	v.ignoreRules = out
	v.app.Preferences().SetString("ignoreRules", strings.Join(out, ","))
}
func (v *view) channelsForNick(nick string) []string {
	out := []string{}
	for _, ch := range v.channels {
		if !isChannel(ch) {
			continue
		}
		for _, m := range v.roster.Members(ch) {
			if v.roster.Same(m.Nick, nick) {
				out = append(out, ch)
				break
			}
		}
	}
	return out
}
func (v *view) membershipNotice(m irc.Message, affected []string) bool {
	p := m.Params
	self := v.roster.Same(m.Nick(), v.nick)
	text := ""
	channels := affected
	kind := core.EventNone
	switch m.Command {
	case "MODE":
		target, modeText, ok := core.ModeText(m)
		if !ok || !isChannel(target) {
			return false
		}
		channels, text, kind = []string{v.canonical(target)}, modeText, core.EventMode
	case "JOIN":
		if len(p) < 1 {
			return true
		}
		channels = []string{v.canonical(p[0])}
		kind = core.EventJoin
		text = m.Nick() + " joined"
		if len(p) >= 3 && p[1] != "*" {
			text += " (account: " + p[1] + ")"
		}
	case "PART":
		if len(p) < 1 {
			return true
		}
		channels = strings.Split(p[0], ",")
		kind = core.EventPart
		text = m.Nick() + " left"
		if len(p) > 1 && p[1] != "" {
			text += " (" + p[1] + ")"
		}
		if self {
			for _, ch := range channels {
				v.rememberChannel(ch, false)
				if v.closing[v.canonical(ch)] {
					v.closeLocalBuffer(v.canonical(ch))
				}
			}
		}
	case "KICK":
		if len(p) < 2 {
			return true
		}
		channels = []string{p[0]}
		text = m.Nick() + " kicked " + p[1]
		if v.roster.Same(p[1], v.nick) {
			v.rememberChannel(p[0], false)
			if v.closing[v.canonical(p[0])] {
				v.closeLocalBuffer(v.canonical(p[0]))
			}
		}
	case "ACCOUNT":
		if len(p) == 0 {
			return true
		}
		text = m.Nick() + " logged out"
		if p[0] != "*" {
			text = m.Nick() + " logged in as " + p[0]
		}
	case "CHGHOST":
		if len(p) < 2 {
			return true
		}
		text = m.Nick() + " changed host to " + p[0] + "@" + p[1]
	case "AWAY":
		return true // Reflected in the nicklist without flooding channel chat.
	case "INVITE":
		if len(p) < 2 {
			return true
		}
		channels = []string{p[1]}
		if v.roster.Same(p[0], v.nick) {
			channels = []string{"Server"}
		}
		text = m.Nick() + " invited " + p[0] + " to " + p[1]
	case "QUIT":
		kind = core.EventQuit
		text = m.Nick() + " quit"
		if len(p) > 0 && p[0] != "" {
			text += " (" + p[0] + ")"
		}
	case "NICK":
		if len(p) < 1 {
			return true
		}
		text = m.Nick() + " is now " + p[0]
	default:
		return false
	}
	if v.ignored(m.Prefix) {
		return true
	}
	recent := time.Since(v.lastSpoke[v.roster.Fold(m.Nick())]) <= 5*time.Minute
	if v.quietEvents && !self && !recent && m.Command != "KICK" && m.Command != "INVITE" && m.Command != "MODE" {
		return true
	}
	for _, ch := range channels {
		ch = v.canonical(ch)
		exists := false
		for _, known := range v.channels {
			if known == ch {
				exists = true
				break
			}
		}
		if exists {
			v.addLine(ch, chatLine{Text: text, At: m.Time(time.Now()), Kind: kind}, false)
		}
	}
	return true
}
