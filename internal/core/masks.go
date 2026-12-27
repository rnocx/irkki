package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

var MaskKinds = []string{"Bans", "Ban exceptions", "Invite exceptions"}
var maskReplies = map[string]string{"367": "b", "368": "b", "348": "e", "349": "e", "346": "I", "347": "I"}

type MaskEntry struct{ Mask, Setter, When string }

func (e MaskEntry) String() string {
	s := e.Mask
	if e.Setter != "" {
		s += " · " + e.Setter
	}
	if e.When != "" {
		s += " · " + e.When
	}
	return s
}

// MaskList collects a single explicit MODE query. The owner scopes it to one IRC server.
type MaskList struct {
	Channel, Mode string
	Rows          []MaskEntry
	Loading       bool
	Error         string
	seen          map[string]bool
	Changed       func()
}

func NewMaskList(channel string, kind int) *MaskList {
	return &MaskList{Channel: channel, Mode: string("beI"[kind]), Loading: true, seen: map[string]bool{}}
}
func (l *MaskList) Status() string {
	if l.Error != "" {
		return l.Error
	}
	if l.Loading {
		return "Loading…"
	}
	if len(l.Rows) == 0 {
		return "No entries"
	}
	if len(l.Rows) == 1 {
		return "1 entry"
	}
	return fmt.Sprintf("%d entries", len(l.Rows))
}
func (l *MaskList) Finish(problem string) {
	l.Loading = false
	l.Error = problem
	if l.Changed != nil {
		l.Changed()
	}
}
func (l *MaskList) FailFor(r *irc.Roster, channel, problem string) {
	if l != nil && l.Loading && r.Same(channel, l.Channel) {
		l.Finish(problem)
	}
}
func (l *MaskList) add(e MaskEntry) {
	if e.Mask == "" || l.seen[e.Mask] {
		return
	}
	if len(l.Rows) >= 10000 {
		l.Finish("List truncated at 10,000 entries")
		return
	}
	l.seen[e.Mask] = true
	l.Rows = append(l.Rows, e)
}
func (l *MaskList) Filter(query string) []MaskEntry {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return l.Rows
	}
	var result []MaskEntry
	for _, row := range l.Rows {
		if strings.Contains(strings.ToLower(row.String()), query) {
			result = append(result, row)
		}
	}
	return result
}
func (l *MaskList) Accept(r *irc.Roster, m irc.Message) {
	if l == nil || !l.Loading || len(m.Params) < 2 {
		return
	}
	p := m.Params[1:]
	switch m.Command {
	case "403", "442", "467", "478", "482":
		l.FailFor(r, p[0], strings.Join(p, " "))
		return
	case "472":
		if p[0] == l.Mode {
			l.Finish("Unsupported channel mode " + l.Mode)
		}
		return
	}
	if maskReplies[m.Command] != l.Mode || !r.Same(p[0], l.Channel) {
		return
	}
	switch m.Command {
	case "368", "349", "347":
		l.Finish("")
		return
	}
	if len(p) < 2 {
		return
	}
	e := MaskEntry{Mask: p[1]}
	if len(p) > 2 {
		e.Setter = p[2]
	}
	if len(p) > 3 {
		if sec, err := strconv.ParseInt(p[3], 10, 64); err == nil && sec > 0 {
			if sec > 1e12 {
				sec /= 1000
			}
			e.When = time.Unix(sec, 0).Format("2006-01-02 15:04 MST")
		}
	}
	l.add(e)
}

// Only tagged live replies are eligible. Never parse ordinary chat or scrollback.
func (l *MaskList) Relay(r *irc.Roster, line relay.Line, injected bool) {
	if l == nil || !l.Loading {
		return
	}
	for _, tag := range line.Tags {
		cmd, ok := strings.CutPrefix(tag, "irc_")
		if !ok {
			continue
		}
		if injected {
			if !strings.HasPrefix(line.Message, cmd+" ") {
				continue
			}
			l.Accept(r, irc.Message{Command: cmd, Params: strings.Fields(line.Message)})
			continue
		}
		if maskReplies[cmd] != l.Mode {
			continue
		}
		// WeeChat prints [#channel] [index] mask banned/invited by ...
		// and [#channel] [index] exception mask by ... for +e.
		msg := strings.TrimSpace(appearance.Plain(line.Message))
		if !strings.HasPrefix(msg, "[") {
			continue
		}
		ch, rest, ok := strings.Cut(msg[1:], "]")
		if !ok || !r.Same(ch, l.Channel) {
			continue
		}
		if cmd == "368" || cmd == "347" || cmd == "349" {
			l.Finish("")
			return
		}
		rest = strings.TrimSpace(rest)
		if strings.HasPrefix(rest, "[") {
			if index, tail, ok := strings.Cut(rest[1:], "] "); ok {
				if _, err := strconv.Atoi(index); err == nil {
					rest = tail
				}
			}
		}
		if cmd == "348" {
			_, rest, _ = strings.Cut(rest, " ")
			rest = strings.TrimSpace(rest)
		}
		mask, detail, _ := strings.Cut(rest, " ")
		e := MaskEntry{Mask: mask}
		if cmd == "348" {
			detail = "exception " + detail
		}
		if _, by, found := strings.Cut(detail, " by "); found {
			e.Setter, e.When, _ = strings.Cut(by, " on ")
		}
		l.add(e)
		return
	}
}

type MaskRequest func(send func(irc.ToolAction) error) error

// Request validates before dispatch and reads back the server's list after
// changes. A queued MODE is not proof the server granted the change.
func (l *MaskList) Request(op, mask string) (MaskRequest, error) {
	query, err := irc.MaskAction(l.Channel, l.Mode, "", "")
	if err != nil {
		return nil, err
	}
	var change irc.ToolAction
	if op != "" {
		change, err = irc.MaskAction(l.Channel, l.Mode, op, strings.TrimSpace(mask))
		if err != nil {
			return nil, err
		}
	}
	return func(send func(irc.ToolAction) error) error {
		if op != "" {
			if err := send(change); err != nil {
				return err
			}
		}
		return send(query)
	}, nil
}
