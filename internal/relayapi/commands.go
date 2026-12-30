package relayapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/rnocx/irkki/internal/relay"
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
	m, err := c.writable(id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" || len(text) > 4608 || strings.ContainsFunc(text, unicode.IsControl) || strings.ContainsAny(text, "\u2028\u2029") {
		return errors.New("enter one line of relay input")
	}
	m.Text = text
	if strings.HasPrefix(text, "/") {
		command, args, _ := strings.Cut(text[1:], " ")
		command, args = strings.ToLower(command), strings.TrimSpace(args)
		if !c.Supports(command) {
			return fmt.Errorf("relay does not allow /%s · check /remote status", command)
		}
		switch command {
		case "me":
			m.Text, m.Action = args, true
		case "msg":
			m.Peer, m.Text, _ = strings.Cut(args, " ")
			if m.Peer == "" {
				return errors.New("use /msg NICK TEXT")
			}
		case "part", "join", "query", "topic", "nick", "op", "deop", "voice", "devoice", "kick":
			if (command == "part" && args != "") || (command != "part" && args == "") || (command != "topic" && strings.Contains(args, " ")) {
				return errors.New("use /part in the selected channel or supply a single target")
			}
			return c.submit(command, operation{Network: m.Network, Buffer: m.Buffer, Target: m.Target, Name: args})
		default:
			return errors.New("unsupported relay command")
		}
	}
	if !c.Supports("send") || len(m.Text) > 4096 || strings.TrimSpace(m.Text) == "" || strings.HasPrefix(strings.TrimSpace(m.Text), "/") {
		return errors.New("send plain text of up to 4096 bytes")
	}
	return c.submit("send", m)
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
