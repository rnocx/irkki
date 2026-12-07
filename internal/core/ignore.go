package core

import (
	"strings"

	"github.com/rnocx/irkki/internal/irc"
)

// MaxIgnoreRules is how many ignore rules are kept.
const MaxIgnoreRules = 100

// Ignored reports whether the sender in prefix (nick!user@host) matches a rule.
// A rule without "!" is compared with the nick alone. '*' and '?' are the only
// wildcards. Matching follows the network's case mapping.
func Ignored(roster *irc.Roster, rules []string, prefix string) bool {
	nick, _, _ := strings.Cut(prefix, "!")
	for _, rule := range rules {
		rule = strings.TrimSpace(rule)
		if rule == "" {
			continue
		}
		text := nick
		if strings.Contains(rule, "!") {
			text = prefix
		}
		if wildcard([]rune(roster.Fold(rule)), []rune(roster.Fold(text))) {
			return true
		}
	}
	return false
}

// ValidIgnoreRule reports whether rule is a usable nick or mask.
func ValidIgnoreRule(rule string) bool {
	return rule != "" && len(rule) <= 128 && !strings.ContainsAny(rule, " ,\r\n\x00")
}

// EditIgnores adds rule (or removes it) and returns the new list. A rule that
// is already present is not added twice, and the list never grows past
// MaxIgnoreRules. ok is false when it would.
func EditIgnores(roster *irc.Roster, rules []string, rule string, remove bool) (out []string, ok bool) {
	out = []string{}
	found := false
	for _, old := range rules {
		if roster.Same(old, rule) {
			found = true
			if remove {
				continue
			}
		}
		out = append(out, old)
	}
	if !remove && !found {
		if len(out) >= MaxIgnoreRules {
			return rules, false
		}
		out = append(out, rule)
	}
	return out, true
}

func wildcard(p, t []rune) bool {
	i, j, star, back := 0, 0, -1, 0
	for j < len(t) {
		switch {
		case i < len(p) && (p[i] == '?' || p[i] == t[j]):
			i++
			j++
		case i < len(p) && p[i] == '*':
			star = i
			i++
			back = j
		case star >= 0:
			back++
			j = back
			i = star + 1
		default:
			return false
		}
	}
	for i < len(p) && p[i] == '*' {
		i++
	}
	return i == len(p)
}
