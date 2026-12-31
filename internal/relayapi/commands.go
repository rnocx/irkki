package relayapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

// A legacy host may ignore unknown JSON fields. Never send a peer or action
// field unless the host explicitly advertised that form of delivery.
func (c *Client) Supports(feature string) bool {
	if c.capabilities == nil {
		return feature == "send" || feature == "query" || feature == "history" || feature == "read"
	}
	return slices.Contains(c.capabilities, feature)
}

func (c *Client) Capabilities() []string { return slices.Clone(c.capabilities) }

func (c *Client) writable(id relay.ID) (Message, error) {
	c.mu.Lock()
	m, ok := c.targets[id]
	c.mu.Unlock()
	if !ok {
		return m, errors.New("relay buffer changed · select the channel again")
	}
	if m.Target == 0 || c.Supports("read-only") {
		return m, errors.New("this relay buffer is read-only")
	}
	return m, nil
}

func (c *Client) Input(id relay.ID, text string) error {
	_, err := c.InputReplies(id, text)
	return err
}

// InputReplies is Input that also returns the server's answers to a command.
func (c *Client) InputReplies(id relay.ID, text string) ([]string, error) {
	return c.input(id, text, false)
}

// InputConfirmed is InputReplies for a long message the user has approved,
// after InputReplies returned webbridge.ErrConfirm.
func (c *Client) InputConfirmed(id relay.ID, text string) ([]string, error) {
	return c.input(id, text, true)
}

func (c *Client) input(id relay.ID, text string, confirmed bool) ([]string, error) {
	m, err := c.writable(id)
	// A parted channel can't be written to, but it can still be closed.
	if strings.EqualFold(strings.TrimSpace(text), "/close") && m.Target == 0 && m.Close != 0 && !c.Supports("read-only") {
		m.Target, err = m.Close, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" || len(text) > 4608 || strings.ContainsFunc(text, unicode.IsControl) || strings.ContainsAny(text, "\u2028\u2029") {
		return nil, errors.New("enter one line of relay input")
	}
	m.Text, m.Confirmed = text, confirmed
	if strings.HasPrefix(text, "/") {
		command, args, _ := strings.Cut(text[1:], " ")
		command, args = strings.ToLower(command), strings.TrimSpace(args)
		if !c.Supports(command) {
			// A channel filter withholds the network-wide commands.
			if (command == "nick" || command == "away" || command == "whois") && c.Supports("join") {
				return nil, fmt.Errorf("relay does not allow /%s with a channel filter", command)
			}
			if flag := hostFlag(command); flag != "" {
				return nil, fmt.Errorf("relay does not allow /%s · the host needs %s", command, flag)
			}
			return nil, fmt.Errorf("/%s is not available over the relay", command)
		}
		switch command {
		case "me":
			m.Text, m.Action = args, true
		case "msg":
			m.Peer, m.Text, _ = strings.Cut(args, " ")
			// Services aren't channel members, so they have their own route.
			if strings.HasSuffix(strings.ToLower(m.Peer), "serv") && c.Supports("service") && strings.TrimSpace(m.Text) != "" {
				return c.submitReplies("service", operation{Network: m.Network, Buffer: m.Buffer, Target: m.Target, Name: m.Peer, Args: strings.TrimSpace(m.Text)})
			}
			if m.Peer == "" {
				return nil, errors.New("use /msg NICK TEXT")
			}
		case "part", "join", "query", "topic", "nick", "op", "deop", "voice", "devoice", "kick",
			"away", "invite", "mode", "notice", "ban", "unban", "ctcp", "otr", "close":
			op, err := parseOperation(command, args)
			if err != nil {
				return nil, err
			}
			// A host without "args" would reject the unknown field.
			if (command == "join" && op.Args != "" || command == "kick" && op.Args != "" || command == "part" && op.Args+op.Name != "") && !c.Supports("args") {
				return nil, fmt.Errorf("update the relay host to pass more to /%s", command)
			}
			op.Network, op.Buffer, op.Target = m.Network, m.Buffer, m.Target
			if !webbridge.Replies(command) {
				return nil, c.submit(command, op)
			}
			return c.submitReplies(command, op)
		default:
			return nil, errors.New("unsupported relay command")
		}
	}
	if !c.Supports("send") || len(m.Text) > 4096 || strings.TrimSpace(m.Text) == "" || strings.HasPrefix(strings.TrimSpace(m.Text), "/") {
		return nil, errors.New("send plain text of up to 4096 bytes")
	}
	return nil, c.submit("send", m)
}

func hostFlag(command string) string {
	switch command {
	case "join", "part", "topic", "nick", "whois", "away", "invite":
		return "-commands"
	case "op", "deop", "voice", "devoice", "kick", "ban", "unban", "mode":
		return "-moderate"
	case "query", "msg", "notice", "ctcp":
		return "-queries"
	case "otr":
		return "-otr, and a build with libotr"
	}
	return ""
}

// parseOperation splits a command's arguments. The host validates the values.
func parseOperation(command, args string) (operation, error) {
	var op operation
	first, rest, _ := strings.Cut(args, " ")
	rest = strings.TrimSpace(rest)
	ok := true
	switch command {
	case "away":
		op.Args = args
	case "otr":
		switch first {
		case "":
			op.Name = "status"
		case "status", "start", "verify":
			op.Name, op.Args = first, rest
		default:
			return op, errors.New("relay guests can use /otr status, start and verify · run trust, stop and off on the host")
		}
	case "topic":
		op.Name, ok = args, args != ""
	case "join", "kick", "invite":
		op.Name, op.Args, ok = first, rest, first != ""
	case "notice", "ctcp":
		op.Name, op.Args, ok = first, rest, rest != ""
		if command == "ctcp" {
			op.Args = strings.ToUpper(rest)
		}
	case "close":
		ok = args == ""
	case "part":
		if first != "" && strings.ContainsAny(first[:1], "#&") {
			op.Name, op.Args = first, rest
		} else {
			op.Args = args
		}
	case "mode":
		if first != "" && !strings.ContainsAny(first[:1], "+-") {
			op.Name, op.Args = first, rest
		} else {
			op.Args = args
		}
	default:
		op.Name, ok = args, args != "" && rest == ""
	}
	if !ok {
		return op, fmt.Errorf("check the arguments to /%s", command)
	}
	return op, nil
}

func (c *Client) Whois(id relay.ID, nick string) ([]string, error) {
	m, err := c.writable(id)
	if err != nil {
		return nil, err
	}
	if !c.Supports("whois") {
		return nil, errors.New("WHOIS unavailable on this relay")
	}
	data, err := c.post("whois", operation{Network: m.Network, Buffer: m.Buffer, Target: m.Target, Name: nick}, 200, 64<<10)
	if err != nil {
		return nil, err
	}
	var lines []string
	if json.Unmarshal(data, &lines) != nil || len(lines) > 32 {
		return nil, errors.New("invalid relay WHOIS response")
	}
	return lines, nil
}

func (c *Client) submitReplies(path string, m any) ([]string, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequestWithContext(c.ctx, "POST", c.base+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(repliesHeader, repliesVersion)
	return c.replies(req)
}

func (c *Client) replies(req *http.Request) ([]string, error) {
	data, err := c.do(req, 200, 64<<10)
	if err != nil || len(data) == 0 {
		return nil, uncertain(err)
	}
	var lines []string
	if json.Unmarshal(data, &lines) != nil || len(lines) > maxReplies {
		return nil, errors.New("invalid relay reply")
	}
	return lines, nil
}
