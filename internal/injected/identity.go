package injected

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/relay"
)

// Keep only recognized string tags, in a namespace separate from local
// control tags (self_msg, unread, OTR state, numeric replies, etc.).
func messageMetadata(v map[string]json.RawMessage, history bool) (string, []string) {
	var tags []string
	var key string
	if history {
		if id := scalar(v["id"]); validMetadata(id) {
			key = "history:" + id
			tags = append(tags, "injected_id="+id)
		}
	}
	var fields map[string]json.RawMessage
	if len(v["tags"]) != 0 && json.Unmarshal(v["tags"], &fields) == nil {
		for _, name := range []string{"msgid", "time", "account", "+draft/reply", "draft/reply", "bot", "batch"} {
			var s string
			if len(fields[name]) != 0 && json.Unmarshal(fields[name], &s) == nil && validMetadata(s) {
				tags = append(tags, "ircv3_"+name+"="+s)
				if name == "msgid" && key == "" {
					key = "msgid:" + s
				}
			}
		}
	}
	return key, tags
}

func validMetadata(s string) bool {
	return s != "" && len(s) <= 512 && !strings.ContainsAny(s, "\x00\r\n")
}

// A live event and its history row can have different identifiers. Match
// their fingerprint once, retaining the original relay ID for scroll anchors.
// Never combine two different IDs from the same source.
func (b *buffer) matchMessage(primary, fingerprint string, metadata []string) (relay.Line, bool) {
	id := b.seen[primary]
	if id == 0 && b.seen[fingerprint] == 0 {
		return relay.Line{}, false
	}
	for i := range b.wire.Lines {
		old := &b.wire.Lines[i]
		if id != 0 {
			if id != old.ID {
				continue
			}
		} else {
			if b.fingerprints[old.ID] != fingerprint {
				continue
			}
			// Multiple equal lines can share one timestamp. Pair each with
			// at most one identifier from the other source, in arrival order.
			if primary != "" {
				// A history row can claim a matching live 372 only once,
				// even when the server omitted the history ID.
				if strings.HasPrefix(fingerprint, "motd:") {
					if slices.Contains(old.Tags, "irkki_event") {
						continue
					}
					old.Tags = append(old.Tags, "irkki_event")
				}
				prefix := "injected_id="
				if strings.HasPrefix(primary, "msgid:") {
					prefix = "ircv3_msgid="
				}
				if slices.ContainsFunc(old.Tags, func(tag string) bool { return strings.HasPrefix(tag, prefix) }) {
					continue
				}
				b.remember(primary, old.ID)
			}
		}
		for _, tag := range metadata {
			if !slices.Contains(old.Tags, tag) {
				old.Tags = append(old.Tags, tag)
			}
		}
		return *old, true
	}
	return relay.Line{}, false
}

func (b *buffer) remember(key string, id relay.ID) {
	if _, ok := b.seen[key]; !ok {
		b.seenOrder = append(b.seenOrder, key)
	}
	b.seen[key] = id
	if len(b.seenOrder) > 4*historyLimit {
		delete(b.seen, b.seenOrder[0])
		b.seenOrder = b.seenOrder[1:]
	}
}

const historyLimit = 1000

func (b *buffer) trimHistory() {
	if len(b.wire.Lines) > historyLimit {
		extra := len(b.wire.Lines) - historyLimit
		for _, line := range b.wire.Lines[:extra] {
			delete(b.fingerprints, line.ID)
		}
		b.wire.Lines = b.wire.Lines[extra:]
	}
}
