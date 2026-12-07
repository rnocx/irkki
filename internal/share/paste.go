package share

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/irc"
)

const MaxPasteBytes = 1 << 20
const MaxPasteMessages = 200

func MessageBudget(target string) int {
	return 510 - irc.ChatPrefixBudget - len("PRIVMSG "+target+" :")
}
func NormalizePaste(text string) (string, error) {
	if len(text) > MaxPasteBytes {
		return "", errors.New("paste exceeds 1 MiB; share a file instead")
	}
	if !utf8.ValidString(text) || strings.ContainsAny(text, "\x00\x01") {
		return "", errors.New("paste contains invalid text or control characters")
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), nil
}
func NeedsGuard(text, target string) bool {
	return strings.ContainsAny(text, "\r\n") || strings.HasPrefix(strings.TrimSpace(text), "/") || len(text) > MessageBudget(target)
}

// PasteMessages splits at UTF-8 boundaries, never through a character. Callers
// send these strings directly as PRIVMSG, never through a command interpreter.
func PasteMessages(text, target string) ([]string, error) {
	normalized, err := NormalizePaste(text)
	if err != nil {
		return nil, err
	}
	budget := MessageBudget(target)
	if budget < 4 {
		return nil, errors.New("invalid destination")
	}
	var messages []string
	for _, line := range strings.Split(normalized, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		for len(line) > 0 {
			end := min(len(line), budget)
			for end < len(line) && !utf8.RuneStart(line[end]) {
				end--
			}
			if end == 0 {
				return nil, errors.New("cannot split text")
			}
			messages = append(messages, line[:end])
			line = line[end:]
			if len(messages) > MaxPasteMessages {
				return nil, errors.New("paste would exceed 200 messages; upload it instead")
			}
		}
	}
	if len(messages) == 0 {
		return nil, errors.New("paste is empty")
	}
	return messages, nil
}
func OneLine(text string) string { return strings.Join(strings.Fields(text), " ") }
func LiteralDraft(text string) string {
	if strings.HasPrefix(text, "/") {
		return "/" + text
	}
	return text
}

// InlineLineLimit is the most lines worth sending to a channel as separate
// messages. Longer text is better shared as a paste link.
const InlineLineLimit = 7

// LineCount counts the lines of text, ignoring trailing blank lines.
func LineCount(text string) int {
	text = strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n\r ")
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}

// TooLongToInline reports whether pasted text should be offered as a PrivateBin
// link instead of being sent line by line.
func TooLongToInline(text string) bool { return LineCount(text) > InlineLineLimit }

// LongPasteAdvice is shown next to the review when TooLongToInline is true.
func LongPasteAdvice(text string) string {
	return fmt.Sprintf("%d lines is too much to post in a channel. Recommended: create an encrypted PrivateBin paste and send the link instead.", LineCount(text))
}
