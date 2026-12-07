package irc

import "strings"

// EchoMatches reports whether a server echo is the message that was sent.
// Servers trim trailing spaces and cut lines that exceed the protocol limit, so
// an exact comparison would leave the local line behind and show the message
// twice.
func EchoMatches(sent, echo string) bool {
	if sent == echo {
		return true
	}
	sent, echo = strings.TrimSpace(sent), strings.TrimSpace(echo)
	if echo == "" {
		return false
	}
	return sent == echo || (len(sent) > len(echo) && len(echo) >= 200 && strings.HasPrefix(sent, echo))
}
