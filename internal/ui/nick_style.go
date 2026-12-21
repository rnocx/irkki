package ui

import "strings"

// nickText is how a speaker's name reads in chat: the configured prefix and
// suffix around it, and with show_modes their highest status symbol first, as
// in <~alex> or <@alex>.
func (v *view) nickText(nick string) string {
	if nick == "" {
		return ""
	}
	mode := ""
	if v.showModes && v.roster != nil && v.target != "" {
		if p := v.roster.Prefix(v.target, nick); p != "" {
			mode = highestNickPrefix(p)
		}
	}
	if v.nickPrefix == "" && v.nickSuffix == "" {
		return "<" + mode + nick + ">"
	}
	return v.nickPrefix + mode + nick + v.nickSuffix
}

// nickExtra is how many characters the nick column grows by.
func (v *view) nickExtra() int {
	n := len([]rune(v.nickPrefix)) + len([]rune(v.nickSuffix))
	if n == 0 {
		n = 2
	}
	if v.showModes {
		n++
	}
	return min(n, 8)
}

// nickStyle keys the row cache, so changing the style redraws the rows.
func (v *view) nickStyle() string {
	var b strings.Builder
	b.WriteString(v.nickPrefix + "\x00" + v.nickSuffix)
	if v.showModes {
		b.WriteString("\x00m")
	}
	return b.String()
}

// cleanNickAffix keeps a configured prefix or suffix short and on one line.
func cleanNickAffix(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 4 {
		s = string(r[:4])
	}
	return s
}
