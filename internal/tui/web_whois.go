//go:build !noweb

package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

func (v *webView) hasLookups() bool {
	return v != nil && len(v.lookups) > 0
}

// Collect only replies to this browser request. Never publish the server
// buffer or its WHOIS traffic to other sessions.
type webLookup struct {
	n     *network
	dest  webBinding
	nick  string
	lines []string
	done  chan []string
}

func (v *webView) Whois(ctx context.Context, m webbridge.Action) ([]string, error) {
	q := &webLookup{done: make(chan []string, 1)}
	defer v.app.post(func() { delete(v.lookups, q) })
	if err := v.act(ctx, m, q); err != nil {
		return nil, err
	}
	select {
	case lines := <-q.done:
		return lines, nil
	case <-time.After(7 * time.Second):
		return []string{"No matching WHOIS reply received. Check the network status buffer in the terminal."}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-v.app.ctx.Done():
		return nil, webbridge.ErrTarget
	}
}

func (v *webView) whoisLine(n *network, server, nick, line string, done bool) {
	for q := range v.lookups {
		if q.n != n || q.dest.generation != n.generation || q.dest.server != server || !n.state.Roster.Same(nick, q.nick) {
			continue
		}
		if line != "" && len(q.lines) < 32 {
			q.lines = append(q.lines, appearance.Plain(line))
		}
		if done {
			if len(q.lines) == 0 {
				q.lines = []string{"No details returned."}
			}
			delete(v.lookups, q)
			q.done <- q.lines
		}
	}
}

func (v *webView) whoisIRC(n *network, m irc.Message) {
	p := m.Params
	if len(p) < 2 {
		return
	}
	line := ""
	switch m.Command {
	case "311":
		if len(p) < 6 {
			return
		}
		line = p[2] + "@" + p[3] + " · " + p[5]
	case "312", "319", "330", "301", "317", "671", "313", "401", "406":
		if len(p) < 3 {
			return
		}
		label := map[string]string{"312": "Server", "319": "Channels", "330": "Account", "301": "Away", "317": "Idle seconds"}[m.Command]
		line = p[2]
		if label != "" {
			line = label + " · " + line
		}
	case "318":
	default:
		return
	}
	v.whoisLine(n, "", p[1], line, m.Command == "318" || m.Command == "401" || m.Command == "406")
}

func (v *webView) whoisInjected(n *network, server, nick string, info irc.UserInfo) {
	lines := []string{info.User + "@" + info.Host + " · " + info.RealName}
	if info.Server != "" {
		lines = append(lines, "Server · "+info.Server)
	}
	if info.Account != "" {
		lines = append(lines, "Account · "+info.Account)
	}
	if info.Channels != "" {
		lines = append(lines, "Channels · "+info.Channels)
	}
	if info.Away {
		lines = append(lines, "Away · "+info.AwayMessage)
	}
	if info.IdleKnown {
		lines = append(lines, fmt.Sprintf("Idle seconds · %d", info.IdleSeconds))
	}
	if info.Secure {
		lines = append(lines, "Secure connection")
	}
	v.whoisLine(n, server, nick, strings.Join(lines, "\n"), true)
}

func (v *webView) whoisRelay(n *network, server string, line relay.Line) {
	if server == "" || !line.Displayed {
		return
	}
	for _, code := range []string{"311", "312", "319", "330", "301", "317", "671", "313", "401", "318"} {
		if !slices.Contains(line.Tags, "irc_"+code) {
			continue
		}
		text := strings.TrimSpace(appearance.Plain(line.Message))
		fields := strings.Fields(text)
		if len(fields) == 0 {
			return
		}
		nick := strings.Trim(fields[0], "[]():")
		for _, tag := range line.Tags {
			if strings.HasPrefix(tag, "nick_") {
				nick = strings.TrimPrefix(tag, "nick_")
				break
			}
		}
		v.whoisLine(n, server, nick, text, code == "318" || code == "401")
		return
	}
}
