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
	// replies collects what the server says about a command instead of a WHOIS.
	replies       bool
	kind, channel string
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
		if q.replies || q.n != n || q.dest.generation != n.generation || q.dest.server != server || !n.state.Roster.Same(nick, q.nick) {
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
	v.replyIRC(n, m)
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

// replyWindow is how long a command's answers are collected.
const replyWindow = 3 * time.Second

// Numerics that answer mode, ban, invite and moderation commands, or refuse them.
var replyNumerics = map[string]bool{
	"221": true, "324": true, "341": true, "346": true, "347": true, "348": true, "349": true,
	"367": true, "368": true, "401": true, "403": true, "404": true, "421": true, "441": true,
	"442": true, "443": true, "461": true, "467": true, "472": true, "473": true, "474": true,
	"475": true, "477": true, "478": true, "481": true, "482": true, "501": true, "502": true,
}

// replyIRC collects command answers, service notices and CTCP replies.
func (v *webView) replyIRC(n *network, m irc.Message) {
	p := m.Params
	// Each kind of command collects only its own sort of answer.
	kind, line := "", ""
	switch {
	case replyNumerics[m.Command]:
		fields := p[1:]
		// Mode arguments include the channel key, which guests don't see.
		if m.Command == "324" && len(fields) > 2 {
			fields = fields[:2]
		}
		line = strings.Join(fields, " ")
	case m.Command == "NOTICE" && strings.Contains(m.Prefix, "!"):
		switch {
		case strings.HasPrefix(p[1], "\x01"):
			kind = "ctcp"
		case strings.HasSuffix(strings.ToLower(m.Nick()), "serv"):
			kind = "service"
		default:
			return
		}
		line = m.Nick() + ": " + strings.Trim(p[1], "\x01")
	default:
		return
	}
	for q := range v.lookups {
		if !q.replies || q.n != n || q.dest.generation != n.generation || len(q.lines) >= 100 {
			continue
		}
		if kind != "" && q.kind != kind || kind == "" && (q.kind == "ctcp" || q.kind == "service") {
			continue
		}
		// A numeric that names another channel answers someone else's command.
		if kind == "" && slices.ContainsFunc(p[1:], func(s string) bool {
			return len(s) > 1 && strings.ContainsRune("#&", rune(s[0])) && !strings.ContainsRune(s, ' ') && !n.state.Roster.Same(s, q.channel)
		}) {
			continue
		}
		q.lines = append(q.lines, clean(appearance.Plain(line)))
	}
}

// ActReplies runs m and returns the answers that arrive shortly after it. Only
// direct IRC reports any.
func (v *webView) ActReplies(ctx context.Context, m webbridge.Action) ([]string, error) {
	q := &webLookup{replies: true, kind: m.Kind}
	a := v.app
	a.post(func() {
		for n, id := range v.networks {
			if id == m.Network && webDirect(n) {
				q.n, q.dest.generation = n, n.generation
				for _, row := range v.previous {
					for _, b := range row.Buffers {
						if row.ID == id && b.ID == m.Buffer {
							q.channel = b.Label
						}
					}
				}
				if v.lookups == nil {
					v.lookups = make(map[*webLookup]bool)
				}
				v.lookups[q] = true
			}
		}
	})
	defer a.post(func() { delete(v.lookups, q) })
	if err := v.Act(ctx, m); err != nil {
		return nil, err
	}
	var lines []string
	if q.n == nil {
		return lines, nil
	}
	select {
	case <-time.After(replyWindow):
	case <-ctx.Done():
		return lines, nil // the command was sent
	case <-a.ctx.Done():
		return nil, webbridge.ErrTarget
	}
	a.post(func() { lines = append(lines, q.lines...) })
	return lines, nil
}
