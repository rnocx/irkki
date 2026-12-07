package core

import (
	"strings"

	"github.com/rnocx/irkki/internal/irc"
)

// EventKind classifies a membership or mode line so both frontends colour and
// hide it the same way, whatever the connection type produced it.
type EventKind uint8

const (
	EventNone EventKind = iota
	EventJoin
	EventPart
	EventQuit
	EventMode
)

// Slot is the ANSI palette slot a theme supplies for the kind: green joins,
// red parts, gray quits and light (bright) blue mode changes.
func (k EventKind) Slot() int {
	switch k {
	case EventJoin:
		return 2
	case EventPart:
		return 1
	case EventQuit:
		return 8
	case EventMode:
		return 12
	}
	return -1
}

// Hideable reports whether the "show join/part/quit" toggle hides the kind.
// Mode changes are coloured but never hidden by it.
func (k EventKind) Hideable() bool { return k == EventJoin || k == EventPart || k == EventQuit }

// KindFromTags reads WeeChat relay line tags (irc_join, irc_part, irc_quit,
// irc_mode), which is how bouncer and relay connections mark these lines.
func KindFromTags(tags []string) EventKind {
	for _, t := range tags {
		switch t {
		case "irc_join":
			return EventJoin
		case "irc_part":
			return EventPart
		case "irc_quit":
			return EventQuit
		case "irc_mode":
			return EventMode
		}
	}
	return EventNone
}

// ModeText renders a MODE message as "nick sets mode +o other" for channel and
// user modes; ok is false when the message carries no mode string.
func ModeText(m irc.Message) (target, text string, ok bool) {
	if m.Command != "MODE" || len(m.Params) < 2 {
		return "", "", false
	}
	who := m.Nick()
	if who == "" {
		who = m.Prefix
	}
	return m.Params[0], who + " sets mode " + strings.Join(m.Params[1:], " "), true
}

// ParseToggle resolves an "on"/"off" argument; an empty argument flips current.
func ParseToggle(arg string, current bool) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "":
		return !current, true
	case "on", "show", "yes", "true":
		return true, true
	case "off", "hide", "no", "false":
		return false, true
	}
	return current, false
}

// Marker is the short symbol shown in front of the line: -> join, <- part,
// <<- quit and -!- for mode changes.
func (k EventKind) Marker() string {
	switch k {
	case EventJoin:
		return "->"
	case EventPart:
		return "<-"
	case EventQuit:
		return "<<-"
	case EventMode:
		return "-!-"
	}
	return ""
}

// EventBody removes any marker an upstream source already put in front of the
// text ("* ", "-- ", WeeChat's "-->" and "<--"), so Marker is never doubled.
func EventBody(text string) string {
	for _, p := range []string{"* ", "-- ", "--> ", "<-- ", "-!- ", "<<- ", "-> ", "<- "} {
		if rest, ok := strings.CutPrefix(text, p); ok {
			return rest
		}
	}
	return text
}

// EventLine is the one-line form used by text frontends.
func (k EventKind) EventLine(text string) string {
	return k.Marker() + " " + EventBody(text)
}
