package completion

import "strings"

// Profiles completes the saved profile name after /connect. A name may contain
// spaces, so everything after the command counts as the start of one.
func Profiles(text string, cursor int, names []string) *State {
	const command = "/connect "
	r := []rune(text)
	if cursor != len(r) || len(r) < len(command) || !strings.EqualFold(string(r[:len(command)]), command) {
		return nil
	}
	return Remote(text, cursor, len(command), Candidates(string(r[len(command):]), names, names, names), false)
}
