package relay

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/completion"
)

func Complete(session Session, id ID, text string, cursor int) (*completion.State, error) {
	if id <= 0 || !utf8.ValidString(text) || len(text) > 65536 || cursor < 0 || cursor > utf8.RuneCountInString(text) {
		return nil, fmt.Errorf("invalid completion request")
	}
	response, err := session.Request("POST /api/completion", map[string]any{"buffer_id": id, "command": text, "position": cursor})
	if err != nil {
		return nil, err
	}
	var result struct {
		Position int      `json:"position_replace"`
		Space    bool     `json:"add_space"`
		List     []string `json:"list"`
	}
	if len(response.Body) > 1<<20 || json.Unmarshal(response.Body, &result) != nil {
		return nil, fmt.Errorf("invalid completion reply")
	}
	// WeeChat takes the cursor in characters but reports position_replace
	// as a byte offset into its UTF-8 input.
	if result.Position < 0 || result.Position > len(text) || !utf8.ValidString(text[:result.Position]) {
		return nil, fmt.Errorf("invalid completion offset")
	}
	return completion.Remote(text, cursor, utf8.RuneCountInString(text[:result.Position]), result.List, result.Space), nil
}

// CompleteInput keeps Irkki-only arguments on the device. For /wc commands
// WeeChat sees a normal slash command and the editor keeps the user's prefix.
func CompleteInput(session Session, id ID, text string, cursor int, terminal bool, commands []string) (*completion.State, error) {
	if cursor < 0 || cursor > utf8.RuneCountInString(text) {
		return nil, fmt.Errorf("invalid cursor")
	}
	head, rest, args := strings.Cut(text, " ")
	name := strings.ToLower(head)
	if args && cursor <= utf8.RuneCountInString(head) {
		// Never send the argument tail to complete a local command name.
		if name == "/irkki" || command.LocalWeeChatCommand(name, terminal) {
			return nil, nil
		}
	}
	if args && cursor > utf8.RuneCountInString(head) {
		switch name {
		case "/irkki":
			prefix := head + " "
			word := strings.TrimPrefix(rest, "/")
			if strings.Contains(word, " ") {
				return nil, nil
			}
			var choices []string
			for _, cmd := range append(commands, "/clear") {
				if command.LocalWeeChatCommand(cmd, terminal) {
					choices = append(choices, cmd)
				}
			}
			matches := completion.Candidates("/"+word, nil, nil, choices)
			for i := range matches {
				matches[i] = strings.TrimPrefix(matches[i], "/")
			}
			return completion.Remote(text, cursor, len(prefix), matches, true), nil
		case "/wc", "/weechat":
			prefix := head + " " + strings.Repeat(" ", len(rest)-len(strings.TrimLeft(rest, " ")))
			input := strings.TrimPrefix(text, prefix)
			slash := strings.HasPrefix(input, "/")
			if !slash {
				input = "/" + input
			}
			pos := cursor - len(prefix)
			if pos < 0 {
				return nil, nil
			}
			if !slash {
				pos++
			}
			state, err := Complete(session, id, input, pos)
			if state != nil {
				if !slash {
					state.Before = strings.TrimPrefix(state.Before, "/")
				}
				state.Before = prefix + state.Before
			}
			return state, err
		default:
			if command.LocalWeeChatCommand(name, terminal) && name != "/help" {
				return nil, nil
			}
		}
	}
	state, err := Complete(session, id, text, cursor)
	if !args && cursor == len([]rune(text)) && strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "//") {
		local := completion.Candidates(text, nil, nil, append(commands, "/irkki", "/wc", "/weechat"))
		if state == nil {
			return completion.Remote(text, cursor, 0, local, true), err
		}
		if state.Before == "/" || state.Before == "" {
			seen := map[string]bool{}
			for _, m := range state.Matches {
				seen[strings.ToLower(state.Before+m)] = true
			}
			for _, m := range local {
				if !seen[strings.ToLower(m)] {
					state.Matches = append(state.Matches, strings.TrimPrefix(m, state.Before))
				}
			}
		}
	}
	return state, err
}
