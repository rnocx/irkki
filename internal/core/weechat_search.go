package core

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/history"
	"github.com/rnocx/irkki/internal/relay"
)

// SearchWeeChat fetches a bounded window without opening a buffer, moving
// a read marker or writing remote chat to the local history database.
func SearchWeeChat(s relay.Session, id relay.ID, network, target string, spec SearchSpec) ([]SearchHit, error) {
	if id <= 0 || s == nil {
		return nil, errors.New("select a connected WeeChat buffer")
	}
	lines, err := relay.HotlistLines(s, id)
	if err != nil {
		return nil, err
	}
	var hits []SearchHit
	needle := strings.ToLower(spec.Text)
	for i := len(lines) - 1; i >= 0 && len(hits) < SearchLimit; i-- {
		l := lines[i]
		if !l.Displayed {
			continue
		}
		text := appearance.Plain(l.Message)
		if !strings.Contains(strings.ToLower(text), needle) {
			continue
		}
		nick := strings.TrimLeft(strings.TrimSpace(appearance.Plain(l.Prefix)), "~&@%+")
		for _, tag := range l.Tags {
			if v, ok := strings.CutPrefix(tag, "nick_"); ok && v != "" {
				nick = v
				break
			}
		}
		if spec.From != "" && !strings.EqualFold(nick, spec.From) {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, l.Date)
		if err != nil {
			continue
		}
		hits = append(hits, SearchHit{Net: network, Record: history.Record{Buffer: target, MsgID: l.ID.String(), At: at, Author: nick, Text: text, Action: slices.Contains(l.Tags, "irc_action")}})
	}
	return hits, nil
}
