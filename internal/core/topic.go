package core

import "github.com/rnocx/irkki/internal/irc"

// TopicChange reports the topic a message sets: 332 (topic reply), 331 (no
// topic, returns "") and TOPIC. ok is false for any other message.
func TopicChange(m irc.Message) (target, topic string, ok bool) {
	switch {
	case m.Command == "332" && len(m.Params) >= 3:
		return m.Params[1], m.Params[2], true
	case m.Command == "331" && len(m.Params) >= 2:
		return m.Params[1], "", true
	case m.Command == "TOPIC" && len(m.Params) >= 2:
		return m.Params[0], m.Params[1], true
	case m.Command == "TOPIC" && len(m.Params) == 1:
		return m.Params[0], "", true
	}
	return "", "", false
}
