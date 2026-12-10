package core

import (
	"strings"
	"unicode"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/irc"
)

func wordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || strings.ContainsRune("-_[]\\`^{}|~", r)
}

// channelPrefix reports whether r starts a channel name. A word right behind
// one is part of that name, so "#alex" is a channel and does not address alex.
func channelPrefix(r rune) bool { return r == '#' || r == '&' }

// ContainsWord reports whether word appears in text on word boundaries,
// ignoring case and IRC formatting codes. Unicode letters count as word
// characters, so "alex" does not match "alexander" or "pre-alex", and a
// channel name such as "#alex" does not match "alex" either.
func ContainsWord(text, word string) bool {
	if word == "" {
		return false
	}
	hay := []rune(strings.ToLower(appearance.Plain(text)))
	needle := []rune(strings.ToLower(word))
	for i := 0; i+len(needle) <= len(hay); i++ {
		if string(hay[i:i+len(needle)]) != string(needle) {
			continue
		}
		if i > 0 && (wordChar(hay[i-1]) || channelPrefix(hay[i-1]) && !channelPrefix(needle[0])) {
			continue
		}
		end := i + len(needle)
		if end < len(hay) && wordChar(hay[end]) {
			continue
		}
		return true
	}
	return false
}

// Mention reports whether text addresses nick. It does not know the server's
// case mapping; use IsHighlight when a roster is available.
func Mention(text, nick string) bool { return ContainsWord(text, nick) }

// IsHighlight decides whether an incoming message should count as a mention:
// never your own messages; otherwise your nickname (under the server's case
// mapping) or any extra highlight word.
func IsHighlight(roster *irc.Roster, nick, author, text string, words []string) bool {
	if roster.Same(author, nick) {
		return false
	}
	if ContainsWord(roster.Fold(text), roster.Fold(nick)) {
		return true
	}
	for _, word := range words {
		if ContainsWord(text, strings.TrimSpace(word)) {
			return true
		}
	}
	return false
}
