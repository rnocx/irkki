package remote

import "strings"

// Member is what decides which relay actions a nickname offers.
type Member struct {
	// Shared is a member of a channel the host shares, Other is not ourselves,
	// and Operator means we hold an operator prefix there.
	Shared, Other, Operator, Service bool
}

// NickActions lists, by name, what a relay guest may do to a nickname.
func NickActions(m Member, supports func(capability string) bool) []string {
	var actions []string
	if !m.Shared {
		return actions
	}
	if m.Other && supports("query") && !m.Service {
		actions = append(actions, "Query")
	}
	if supports("whois") {
		actions = append(actions, "WHOIS")
	}
	if m.Other && m.Operator {
		for _, action := range []string{"Op", "Deop", "Voice", "Devoice", "Kick"} {
			if supports(strings.ToLower(action)) {
				actions = append(actions, action)
			}
		}
	}
	return actions
}
