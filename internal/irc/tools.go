package irc

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ToolAction is validated before either IRC serialization or relay input.
type ToolAction struct{ Kind, Channel, Target, Text string }

func ParseTool(channel, input string) (ToolAction, bool, error) {
	name, args, _ := strings.Cut(strings.TrimPrefix(input, "/"), " ")
	a := ToolAction{Kind: strings.ToLower(name), Channel: channel}
	if !strings.HasPrefix(input, "/") {
		return a, false, nil
	}
	switch a.Kind {
	case "op", "deop", "voice", "devoice", "kick", "ban", "unban", "ctcp":
	default:
		return a, false, nil
	}
	if strings.ContainsAny(input, "\r\n\x00\x01") {
		return a, true, errors.New("invalid control character")
	}
	a.Target, a.Text, _ = strings.Cut(strings.TrimSpace(args), " ")
	if !token(a.Target) || strings.Contains(a.Target, ",") {
		return a, true, errors.New("enter one nickname or ban mask")
	}
	if a.Kind == "ctcp" {
		a.Text = strings.ToUpper(strings.TrimSpace(a.Text))
		switch a.Text {
		case "VERSION", "TIME":
		case "PING":
			a.Text += " " + strconv.FormatInt(time.Now().UnixMilli(), 10)
		default:
			return a, true, errors.New("usage: /ctcp nick VERSION|PING|TIME")
		}
	} else {
		if !validChannel(channel) {
			return a, true, errors.New("select a channel first")
		}
		if a.Kind != "kick" && a.Text != "" {
			return a, true, errors.New("enter one nickname or ban mask")
		}
	}
	return a, true, nil
}
func (a ToolAction) Wire() string {
	switch a.Kind {
	case "ctcp":
		return "PRIVMSG " + a.Target + " :\x01" + a.Text + "\x01"
	case "kick":
		return "KICK " + a.Channel + " " + a.Target + " :" + a.Text
	default:
		mode := map[string]string{"op": "+o", "deop": "-o", "voice": "+v", "devoice": "-v", "ban": "+b", "unban": "-b"}[a.Kind]
		return "MODE " + a.Channel + " " + mode + " " + a.Target
	}
}
func (a ToolAction) RelayCommand() string {
	switch a.Kind {
	case "ctcp":
		return "/ctcp " + a.Target + " " + a.Text
	case "kick":
		// /kick takes the reason as plain text, without the wire colon.
		return strings.TrimSpace("/kick " + a.Channel + " " + a.Target + " " + a.Text)
	}
	command, args, _ := strings.Cut(a.Wire(), " ")
	return "/" + strings.ToLower(command) + " " + args
}
func (c *Client) Tool(a ToolAction) error {
	if strings.ContainsAny(a.Kind+a.Channel+a.Target+a.Text, "\r\n\x00\x01") {
		return errors.New("invalid control character in action")
	}

	// Revalidate even if called outside a frontend. PING timestamps are generated
	// locally; arbitrary CTCP payloads and generic raw commands are not accepted.
	input := "/" + a.Kind + " " + a.Target
	if a.Kind == "ctcp" {
		fields := strings.Fields(a.Text)
		if len(fields) == 0 {
			return errors.New("missing CTCP query")
		}
		if len(fields) > 1 {
			if fields[0] != "PING" || len(fields) != 2 {
				return errors.New("invalid CTCP query")
			}
			if _, err := strconv.ParseInt(fields[1], 10, 64); err != nil {
				return errors.New("invalid CTCP ping token")
			}
		}
		input += " " + fields[0]
	} else if a.Text != "" {
		input += " " + a.Text
	}
	checked, ok, err := ParseTool(a.Channel, input)
	if !ok {
		return errors.New("unsupported moderation/CTCP action")
	}
	if err != nil {
		return fmt.Errorf("invalid IRC action: %w", err)
	}
	if checked.Kind == "ctcp" {
		return c.Privmsg(checked.Target, "\x01"+checked.Text+"\x01")
	}
	return c.write(checked.Wire())
}
