package relay

import (
	"encoding/json"
	"fmt"
	"github.com/rnocx/irkki/internal/completion"
	"unicode/utf8"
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
	return completion.Remote(text, cursor, result.Position, result.List, result.Space), nil
}
