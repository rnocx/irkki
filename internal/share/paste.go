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

// RelayBytes is the most text one message carries over a relay. The host splits
// it further if its server needs that.
const RelayBytes = 400

// InlineBytes is the most a single pasted line may hold and still go into the
// input box like typed text.
const InlineBytes = irc.ConfirmChatParts * RelayBytes

// InlineLimit is that limit for one destination: never more than three
// messages' worth, and one for Injected, which refuses long input.
func InlineLimit(client *irc.Client, injected bool, target string) int {
	if injected {
		return RelayBytes - 1
	}
	return min(InlineBytes, irc.ConfirmChatParts*Room(client, injected, target))
}

// Room is how much text one message to target holds. client is nil unless this
// is a direct IRC connection.
func Room(client *irc.Client, injected bool, target string) int {
	switch {
	case client != nil:
		return client.TextRoom(target)
	case injected:
		return MessageBudget(target)
	}
	return RelayBytes
}

// MessageBudget is the room to count on when nothing is known about our
// hostmask.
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

// NeedsGuard reports whether pasted text should be reviewed before it can be
// sent: several lines, something that reads as a command, or more than limit
// bytes.
func NeedsGuard(text string, limit int) bool {
	return strings.ContainsAny(text, "\r\n") || strings.HasPrefix(strings.TrimSpace(text), "/") || len(text) > limit
}

// PasteMessages cuts lines over budget bytes, never through a character. Callers
// send these strings directly as PRIVMSG, never through a command interpreter.
func PasteMessages(text string, budget int) ([]string, error) {
	normalized, err := NormalizePaste(text)
	if err != nil {
		return nil, err
	}
	if budget < utf8.UTFMax {
		return nil, errors.New("invalid destination")
	}
	var messages []string
	for _, line := range strings.Split(normalized, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		for len(line) > 0 {
			end := irc.CutPoint(line, budget)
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
