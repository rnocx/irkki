package irc

import (
	"errors"
	"strings"

	"github.com/rnocx/irkki/internal/otr"
)

// These commands stay out of the command registry so that scripts can still
// claim the names. WeeChat handles them itself. Direct IRC and Injected send
// the line built here.

// IsServerCommand reports whether ServerLine knows name, which has its slash.
func IsServerCommand(name string) bool {
	return name == "/mode" || name == "/invite" || name == "/notice"
}

// ServerLine turns /mode, /invite or /notice into an IRC line. current is the
// buffer on screen, used when a channel is left out.
func ServerLine(current, name, rest string) (string, error) {
	if strings.ContainsAny(rest, "\r\n\x00\x01") {
		return "", errors.New("invalid control character")
	}
	fields := strings.Fields(rest)
	switch name {
	case "/mode":
		if len(fields) == 0 || strings.ContainsAny(fields[0][:1], "+-") {
			if !validChannel(current) {
				return "", errors.New("usage: /mode target [modes]")
			}
			fields = append([]string{current}, fields...)
		}
		return "MODE " + strings.Join(fields, " "), nil
	case "/invite":
		if len(fields) == 1 {
			fields = append(fields, current)
		}
		if len(fields) != 2 || !token(fields[0]) || !validChannel(fields[1]) {
			return "", errors.New("usage: /invite nickname [#channel]")
		}
		return "INVITE " + fields[0] + " " + fields[1], nil
	case "/notice":
		target, body, _ := strings.Cut(strings.TrimSpace(rest), " ")
		if !token(target) || strings.Contains(target, ",") || body == "" {
			return "", errors.New("usage: /notice target message")
		}
		return "NOTICE " + target + " :" + body, nil
	}
	return "", errors.New("unknown command " + name)
}

// ServerCommand sends /mode, /invite or /notice. A notice can't be encrypted,
// so it is refused for anyone OTR is required with.
func (c *Client) ServerCommand(current, name, rest string) error {
	line, err := ServerLine(current, name, rest)
	if err != nil {
		return err
	}
	if name == "/notice" {
		if err := c.checkNotice(strings.Fields(line)[1]); err != nil {
			return err
		}
	}
	return c.write(line)
}

// checkNotice picks out targets the same way sendOTR does, so that a form such
// as nick@server can't slip past the requirement set for nick.
func (c *Client) checkNotice(target string) error {
	if c.otr == nil || c.config.Bouncer != "" && strings.HasPrefix(target, "*") {
		return nil
	}
	if !otr.Peer(target) {
		if strings.HasPrefix(target, "#") || strings.HasPrefix(target, "&") {
			return nil
		}
		return errors.New("OTR-enabled connections require a plain nickname or channel target")
	}
	required, err := c.otr.Required(target)
	if err != nil {
		return err
	}
	if required && !c.otr.Stopped(target) {
		return errors.New("OTR is required for " + target + "; this would be sent as plaintext")
	}
	return nil
}
