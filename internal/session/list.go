package session

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

// ListedChannel is one line of a server's channel list.
type ListedChannel struct {
	Name, Topic string
	Users       int
}

// ChannelList collects one network's live LIST replies.
type ChannelList struct {
	Entries            map[string]ListedChannel
	Loading, Truncated bool
	Error              string
	last               time.Time
}

const maxListed = 10000

// ChannelBrowserNetwork resolves a relay or bouncer account only when there
// is a single unambiguous IRC server. Never send LIST to core.weechat.
func (n *Network) ChannelBrowserNetwork() (*Network, error) {
	if n.Parent != nil || (!n.IsRelay() && !n.control()) {
		return n, nil
	}
	children := n.m.Children(n)
	if !n.IsRelay() && len(children) == 0 {
		return n, nil
	}
	var found *Network
	for _, child := range children {
		if child.Client == nil || !child.Ready {
			continue
		}
		if c, ok := child.Client.(*relayClient); ok {
			if _, bound := c.channelCommandBuffer(); !bound {
				continue
			}
		}
		if found != nil {
			return nil, errors.New("Select a server or channel on the network you want to browse.")
		}
		found = child
	}
	if found == nil {
		return nil, errors.New("No IRC server is available on this account. Connect an IRC network first.")
	}
	return found, nil
}

func (n *Network) BeginList() *ChannelList {
	n.List = &ChannelList{Entries: map[string]ListedChannel{}, Loading: true, last: time.Now()}
	return n.List
}

// Expire bounds idle time, not the total duration of a large network's list.
func (l *ChannelList) Expire(now time.Time) {
	if l.Loading && now.Sub(l.last) >= 30*time.Second {
		l.Fail("Channel list timed out. Use Fetch again to retry.")
	}
}

func (l *ChannelList) Fail(message string) {
	l.Loading = false
	l.Error = message
}

func (l *ChannelList) add(n *Network, name, count, topic string) {
	users, err := strconv.Atoi(count)
	if err != nil || users < 0 || !IsChannel(name) || len(name) < 2 || strings.ContainsAny(name, " ,\x00\r\n\t\a") {
		return
	}
	l.last = time.Now()
	key := n.Fold(name)
	if _, known := l.Entries[key]; !known && len(l.Entries) >= maxListed {
		l.Truncated = true
		return
	}
	l.Entries[key] = ListedChannel{name, appearance.Plain(topic), users}
}

func (n *Network) listMessage(m irc.Message) bool {
	l := n.List
	if l == nil || !l.Loading {
		return false
	}
	p := m.Params
	switch m.Command {
	case "321":
		l.last = time.Now()
		return true
	case "322":
		if len(p) >= 3 {
			l.add(n, p[1], p[2], strings.Join(p[3:], " "))
		}
		return true
	case "323":
		l.Loading = false
		return true
	case "263", "416", "421", "461", "481":
		// Other commands may be in flight on the same connection.
		if len(p) > 1 && (strings.EqualFold(p[1], "LIST") || m.Command == "416" || m.Command == "481") {
			l.Fail("Server declined LIST. " + appearance.Plain(strings.Join(p[1:], " ")))
		}
	}
	return false
}

// Only live tagged numerics can populate the browser. WeeChat's /list -raw *
// prints "#name(count): topic", while Injected emits "322 #name count topic".
func (n *Network) relayListLine(line relay.Line) bool {
	l := n.List
	if l == nil || !l.Loading {
		return false
	}
	for _, tag := range line.Tags {
		cmd, ok := strings.CutPrefix(tag, "irc_")
		if !ok {
			continue
		}
		switch cmd {
		case "321", "323":
			return n.listMessage(irc.Message{Command: cmd})
		case "322":
			text := strings.TrimSpace(appearance.Plain(line.Message))
			if core.IsInjectedBackend(n.Profile.Backend) {
				row, ok := strings.CutPrefix(text, "322 ")
				if !ok {
					return false
				}
				name, rest, _ := strings.Cut(row, " ")
				count, topic, _ := strings.Cut(rest, " ")
				l.add(n, name, count, topic)
			} else {
				head, topic, _ := strings.Cut(text, "): ")
				head = strings.TrimSuffix(head, ")")
				if i := strings.LastIndexByte(head, '('); i > 0 {
					l.add(n, strings.TrimSpace(head[:i]), head[i+1:], topic)
				}
			}
			return true
		case "263", "416", "421", "461", "481":
			msg := appearance.Plain(line.Message)
			if strings.Contains(strings.ToUpper(msg), "LIST") || cmd == "416" || cmd == "481" {
				l.Fail("Server declined LIST. " + msg)
			}
			return false
		}
	}
	return false
}
