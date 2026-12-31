package tui

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// editIgnore adds or removes one ignore rule and saves the list. It returns a
// message when the rule could not be used.
func (a *app) editIgnore(rule string, remove bool) string {
	rule = strings.TrimSpace(rule)
	if !core.ValidIgnoreRule(rule) {
		return "Use a nickname or a nick!user@host mask (with * or ?)"
	}
	roster := a.ignoreRoster()
	rules, ok := core.EditIgnores(roster, a.visual.IgnoreRules, rule, remove)
	if !ok {
		return "Ignore list full: up to 100 rules"
	}
	a.visual.IgnoreRules = rules
	a.saveVisual()
	return ""
}

// ignoreRoster supplies the case mapping for rule comparison: the selected
// network's, or the default when none is selected.
func (a *app) ignoreRoster() *irc.Roster {
	if a.selected.n != nil && a.selected.n.state != nil {
		return a.selected.n.state.Roster
	}
	return irc.NewRoster()
}

// ignoreCommand handles /ignore [nick or mask] and /unignore <nick or mask>.
// Ignoring hides that sender's messages and notices on IRC connections. Relay
// connections filter on the relay itself.
func (a *app) ignoreCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	var remove bool
	switch strings.ToLower(fields[0]) {
	case "/ignore":
	case "/unignore":
		remove = true
	default:
		return false
	}
	if len(fields) == 1 {
		if len(a.visual.IgnoreRules) == 0 {
			a.message("Nobody is ignored. Use /ignore <nick or nick!user@host>")
		} else {
			a.message("Ignoring: " + strings.Join(a.visual.IgnoreRules, ", "))
		}
		return true
	}
	if len(fields) > 2 {
		a.message("Usage: " + strings.ToLower(fields[0]) + " <nick or nick!user@host>")
		return true
	}
	// Relayed lines don't say who wrote them, so a guest can't filter them.
	if n := a.selected.n; !remove && n != nil && n.profile.Backend == "irkki" {
		a.message("/ignore doesn't work on relayed chats yet · to add a rule for direct connections, use it there")
		return true
	}
	if msg := a.editIgnore(fields[1], remove); msg != "" {
		a.message(msg)
		return true
	}
	if remove {
		a.message("No longer ignoring " + fields[1])
	} else {
		a.message("Ignoring " + fields[1])
	}
	return true
}
