package session

import (
	"strconv"
	"strings"

	"github.com/rnocx/irkki/internal/irc"
)

// ListedChannel is one line of a server's channel list.
type ListedChannel struct {
	Name, Topic string
	Users       int
}

// ChannelList collects the answer to LIST so a frontend can browse it. The
// replies are swallowed while a list is loading, instead of landing in the
// Server buffer one line each.
type ChannelList struct {
	Entries   map[string]ListedChannel
	Loading   bool
	Truncated bool
}

// maxListed bounds memory on networks with hundreds of thousands of channels.
const maxListed = 10000

// BeginList starts collecting. Call it before sending LIST.
func (n *Network) BeginList() *ChannelList {
	n.List = &ChannelList{Entries: map[string]ListedChannel{}, Loading: true}
	return n.List
}

// EndList stops collecting without dropping what was gathered, for a LIST that
// could not be sent.
func (n *Network) EndList() {
	if n.List != nil {
		n.List.Loading = false
	}
}

// listMessage files the numerics of a channel list. It reports whether the
// message was consumed.
func (n *Network) listMessage(m irc.Message) bool {
	l := n.List
	if l == nil {
		return false
	}
	p := m.Params
	switch m.Command {
	case "321":
		return true
	case "322":
		if !l.Loading || len(p) < 4 {
			return true
		}
		users, err := strconv.Atoi(p[2])
		if err != nil || users < 0 {
			return true
		}
		if len(l.Entries) >= maxListed {
			l.Truncated = true
		} else {
			l.Entries[n.State.Roster.Fold(p[1])] = ListedChannel{p[1], p[3], users}
		}
		return true
	case "323":
		l.Loading = false
		return true
	case "263", "416":
		l.Loading = false
	case "421":
		if len(p) > 1 && strings.EqualFold(p[1], "LIST") {
			l.Loading = false
		}
	}
	return false
}
