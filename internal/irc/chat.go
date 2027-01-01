package irc

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxChatParts = 32
const ConfirmChatParts = 3

// ChatPrefixBudget covers :nick!user@host plus its separating space, allowing
// 64 nickname bytes, 32 username bytes and a full DNS hostname.
const ChatPrefixBudget = 1 + 64 + 1 + 32 + 1 + 253 + 1

// ChatParts leaves room for the server-added :nick!user@host prefix as well
// as the target and CTCP ACTION wrapper. A text that doesn't fit in one line is
// cut at a space where there is one.
func (c *Client) ChatParts(target, text string, action bool) ([]string, error) {
	return splitChat(target, text, action, c.prefixRoom())
}

// CutPoint is where to end the first line of text when a line holds budget
// bytes: after a space in its second half if there is one, and never inside a
// character. The space stays with the first line, so the lines still add up.
func CutPoint(text string, budget int) int {
	end := min(budget, len(text))
	if end == len(text) {
		return end
	}
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	if space := strings.LastIndexByte(text[:end], ' '); space >= end/2 {
		end = space + 1
	}
	return end
}

func splitChat(target, text string, action bool, prefix int) ([]string, error) {
	if !token(target) || strings.ContainsAny(target, ",\x01") || text == "" || !utf8.ValidString(text) || strings.ContainsAny(text, "\r\n\x00") || (action && strings.ContainsRune(text, '\x01')) {
		return nil, errors.New("invalid chat destination or text")
	}
	budget := 510 - prefix - len("PRIVMSG "+target+" :")
	if action {
		budget -= len("\x01ACTION \x01")
	}
	if budget < utf8.UTFMax {
		return nil, errors.New("chat destination is too long")
	}
	var parts []string
	for len(text) > 0 {
		var end int
		end = CutPoint(text, budget)
		parts = append(parts, text[:end])
		if len(parts) > MaxChatParts {
			return nil, errors.New("message exceeds 32 parts; share a paste or file instead")
		}
		text = text[end:]
	}
	return parts, nil
}
