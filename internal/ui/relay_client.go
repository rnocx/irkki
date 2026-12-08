package ui

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/script"
)

type relayCommands struct {
	session relay.Session
	mu      sync.RWMutex
	buffers map[string]relay.Buffer
	owns    bool
	deliver func(relay.Response)
}

func (c *relayCommands) bind(target string, b relay.Buffer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buffers[target] = b
}
func (c *relayCommands) buffer(target string) (relay.Buffer, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	b, ok := c.buffers[target]
	return b, ok
}
func (c *relayCommands) input(target, text string) error {
	b, ok := c.buffer(target)
	if !ok {
		return errors.New("wait for the relay buffer to appear")
	}
	return c.session.Input(b.ID, text)
}

// otr gives scripts the encryption the session offers: Injected has it, WeeChat
// has its own plugin instead, so there is nothing for Irkki to drive.
func (c *relayCommands) otr() script.OTRSession {
	s, ok := c.session.(relay.OTRBuffers)
	if !ok {
		return nil
	}
	return relay.OTRByName{Session: s, Find: func(name string) (relay.ID, error) {
		c.mu.RLock()
		ids := make(map[string]relay.ID, len(c.buffers))
		for target, b := range c.buffers {
			ids[target] = b.ID
		}
		c.mu.RUnlock()
		return relay.PickBuffer(name, ids)
	}}
}
func (c *relayCommands) Close() error {
	if c.owns {
		return c.session.Close()
	}
	return nil
}
func (c *relayCommands) SendChat(target, text string, action bool) (bool, error) {
	if text == "" || strings.ContainsAny(text, "\r\n\x00") {
		return true, errors.New("invalid relay message")
	}
	if _, ok := c.buffer(target); !ok {
		if strings.ContainsAny(target, " \r\n\x00:") {
			return true, errors.New("invalid message target")
		}
		if action {
			return true, errors.New("open the relay conversation before sending an action")
		}
		return true, c.input("Server", "/msg "+target+" "+text)
	}
	if action {
		if strings.ContainsRune(text, '\x01') {
			return true, errors.New("invalid action")
		}
		text = "/me " + text
	} else if strings.HasPrefix(text, "/") {
		text = "/" + text
	}
	return true, c.input(target, text)
}
func (c *relayCommands) Privmsg(target, text string) error {
	_, e := c.SendChat(target, text, false)
	return e
}
func (c *relayCommands) Join(ch string) error {
	if !isChannel(ch) || strings.ContainsAny(ch, " \r\n\x00,") {
		return errors.New("invalid channel")
	}
	return c.input("Server", "/join "+ch)
}
func (c *relayCommands) JoinKey(ch, key string) error {
	if key == "" {
		return c.Join(ch)
	}
	if strings.ContainsAny(key, " \r\n\x00,") {
		return errors.New("invalid channel key")
	}
	if !isChannel(ch) || strings.ContainsAny(ch, " \r\n\x00,") {
		return errors.New("invalid channel")
	}
	return c.input("Server", "/join "+ch+" "+key)
}
func (c *relayCommands) Part(ch, reason string) error { return c.input(ch, "/part "+reason) }
func (c *relayCommands) Nick(n string) error {
	if strings.ContainsAny(n, " \r\n\x00:") || n == "" {
		return errors.New("invalid nickname")
	}
	return c.input("Server", "/nick "+n)
}
func (c *relayCommands) Whois(n string) error {
	if strings.ContainsAny(n, " \r\n\x00:") || n == "" {
		return errors.New("invalid nickname")
	}
	return c.input("Server", "/whois "+n)
}
func (c *relayCommands) Topic(ch string) error          { return c.input(ch, "/topic") }
func (c *relayCommands) SetTopic(ch, text string) error { return c.input(ch, "/topic "+text) }
func (c *relayCommands) List() error                    { return c.input("Server", "/list") }
func (c *relayCommands) HasCapability(name string) bool { return name == "echo-message" }

// Typing notifications work where the session can carry them: Injected, and
// WeeChat Relay when the server is API 0.7.0 or later (WeeChat 5.0).
func (c *relayCommands) TypingSupported() bool {
	if _, ok := c.session.(relay.Typer); !ok {
		return false
	}
	if gate, ok := c.session.(relay.TypingGate); ok {
		return gate.TypingAvailable()
	}
	return true
}
func (c *relayCommands) Typing(target, state string) error {
	typer, ok := c.session.(relay.Typer)
	if !ok {
		return nil
	}
	b, known := c.buffer(target)
	if !known {
		return nil
	}
	return typer.Typing(b.ID, state)
}
func (c *relayCommands) Capabilities() []string {
	return []string{"WeeChat API relay", "server-owned echoes, buffers, history and nicklists"}
}
func (c *relayCommands) HasHistory() bool { return false } // Relay pages use line IDs, not IRC CHATHISTORY.
func (c *relayCommands) HistoryReference(string, time.Time) (string, error) {
	return "", errors.New("relay uses its own line IDs")
}
func (c *relayCommands) History(string, string, string, int) error {
	return errors.New("use the relay older control")
}
func (c *relayCommands) HistoryTargets() error { return nil }
func (c *relayCommands) ReadCommand() string   { return "relay-read" }
func (c *relayCommands) ReadMarker(target string, at time.Time) error {
	if at.IsZero() {
		return nil
	}
	b, ok := c.buffer(target)
	if !ok {
		return nil
	}
	return relay.ReadAt(c.session, b.ID, at)
}
func (c *relayCommands) BouncerNetworks() error   { return errors.New("this is a relay connection") }
func (c *relayCommands) ZNCNetworks(string) error { return errors.New("this is a relay connection") }
func (c *relayCommands) Playback() error          { return nil }
func (c *relayCommands) older(target string, count int) error {
	b, ok := c.buffer(target)
	if !ok {
		return errors.New("unknown relay buffer")
	}
	response, err := c.session.Fetch(b.ID, count)
	if err == nil {
		response.BufferID = b.ID
		response.RequestID = "older:" + strconv.Itoa(count)
		c.deliver(response)
	}
	return err
}

func (c *relayCommands) Tool(a irc.ToolAction) error {
	return c.input(a.Channel, a.RelayCommand())
}
