package irc

import (
	"strings"
	"time"
	"unicode/utf8"
)

func parseTags(raw string) map[string]string {
	tags := map[string]string{}
	for _, part := range strings.Split(raw, ";") {
		key, value, _ := strings.Cut(part, "=")
		if key == "" {
			continue
		}
		var decoded strings.Builder
		for i := 0; i < len(value); i++ {
			if value[i] != '\\' {
				decoded.WriteByte(value[i])
				continue
			}
			i++
			if i == len(value) {
				break
			}
			switch value[i] {
			case ':':
				decoded.WriteByte(';')
			case 's':
				decoded.WriteByte(' ')
			case 'r':
				decoded.WriteByte('\r')
			case 'n':
				decoded.WriteByte('\n')
			default:
				decoded.WriteByte(value[i])
			}
		}
		if utf8.ValidString(decoded.String()) {
			tags[key] = decoded.String()
		} else {
			delete(tags, key)
		}
	}
	return tags
}

// Time uses the server timestamp when present, otherwise the supplied receive
// time. Local echoes have no server timestamp until echo-message is supported.
func (m Message) Time(received time.Time) time.Time {
	if at, err := time.Parse(time.RFC3339Nano, m.Tags["time"]); err == nil {
		return at.Local()
	}
	return received
}

func (m Message) HasServerTime() bool {
	_, err := time.Parse(time.RFC3339Nano, m.Tags["time"])
	return err == nil
}
