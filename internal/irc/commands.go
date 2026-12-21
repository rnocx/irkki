package irc

import (
	"errors"
	"strings"
)

func validChannel(channel string) bool {
	return token(channel) && strings.ContainsAny(channel[:1], "#&") && !strings.Contains(channel, ",")
}
func (c *Client) Part(channel, reason string) error {
	if !validChannel(channel) {
		return errors.New("invalid channel")
	}
	line := "PART " + channel
	if reason != "" {
		line += " :" + reason
	}
	return c.write(line)
}
func (c *Client) Nick(nick string) error {
	if !token(nick) || strings.Contains(nick, ",") {
		return errors.New("invalid nickname")
	}
	return c.write("NICK " + nick)
}
func (c *Client) Whois(nick string) error {
	if !token(nick) || strings.Contains(nick, ",") {
		return errors.New("invalid nickname")
	}
	return c.write("WHOIS " + nick)
}
func (c *Client) Topic(channel string) error {
	if !validChannel(channel) {
		return errors.New("invalid channel")
	}
	return c.write("TOPIC " + channel)
}
func (c *Client) SetTopic(channel, text string) error {
	if !validChannel(channel) {
		return errors.New("invalid channel")
	}
	return c.write("TOPIC " + channel + " :" + text)
}
func (c *Client) Action(target, text string) error {
	_, err := c.SendChat(target, text, true)
	return err
}

func (c *Client) List() error { return c.write("LIST") }

// Away marks the user away with reason, or back when reason is empty.
func (c *Client) Away(reason string) error {
	if strings.ContainsAny(reason, "\r\n\x00") {
		return errors.New("invalid away message")
	}
	if reason == "" {
		return c.write("AWAY")
	}
	return c.write("AWAY :" + reason)
}
