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
// as the target and CTCP ACTION wrapper. A hostname can occupy 253 bytes.
func (c *Client) ChatParts(target, text string, action bool) ([]string, error) {
	c.capMu.RLock()
	nick := c.nick
	c.capMu.RUnlock()
	prefix := 1 + max(64, len(nick)) + 1 + max(32, len(c.config.User)) + 1 + 253 + 1
	return splitChat(target, text, action, prefix)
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
		end := min(budget, len(text))
		for end < len(text) && !utf8.RuneStart(text[end]) {
			end--
		}
		parts = append(parts, text[:end])
		if len(parts) > MaxChatParts {
			return nil, errors.New("message exceeds 32 parts; share a paste or file instead")
		}
		text = text[end:]
	}
	return parts, nil
}
