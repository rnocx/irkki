package completion

import "strings"

// TopicFill answers Tab after a bare "/topic " by returning the line with the
// channel's current topic appended, ready to edit. It only fires when nothing
// follows the command and the cursor sits at the end, so a topic already being
// typed is never overwritten.
func TopicFill(text string, cursor int, topic string) (string, bool) {
	if topic == "" || cursor != len([]rune(text)) {
		return "", false
	}
	name, rest, found := strings.Cut(text, " ")
	if !found || !strings.EqualFold(name, "/topic") || strings.TrimSpace(rest) != "" {
		return "", false
	}
	return name + " " + topic, true
}
