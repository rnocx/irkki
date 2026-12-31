package session

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/webbridge"
)

// guestFocusWait is how long a chat asked for may take to appear and still be
// switched to.
const guestFocusWait = 15 * time.Second

var errGuestUnavailable = errors.New("this is not available in the desktop app yet")

// ConfirmError is a long message the host wants approved. Send sends it to the
// same chat it was first written for.
type ConfirmError struct{ Send func() error }

func (e *ConfirmError) Error() string { return webbridge.ErrConfirm.Error() }
func (e *ConfirmError) Unwrap() error { return webbridge.ErrConfirm }

// guestClient is what a frontend can ask of a guest network. Its methods run
// off the manager lock, so it keeps its own view of the shared chats.
type guestClient struct {
	client *relayapi.Client
	// net is only touched under the manager lock.
	net *Network
	// owns is set on the relay connection itself, which closes it.
	owns bool

	mu    sync.Mutex
	chats map[string]guestTarget
	list  []remote.Chat
}

type guestTarget struct {
	binding relay.ID
	// host is the host's name for the chat.
	host             string
	writable, secret bool
}

// guestSettings is what was set for the buffers of a host network.
type guestSettings struct {
	settings core.BufferSettings
	hidden   map[string]bool
}

// share tells a network's client which chats it can send through. Caller holds
// the lock.
func (g *guest) share(child *Network) {
	c, ok := child.Client.(*guestClient)
	if !ok {
		return
	}
	chats := map[string]guestTarget{}
	var list []remote.Chat
	for _, b := range child.State.Buffers {
		chat := child.chatFor(b.Name)
		if chat == nil || b.Name == "Server" {
			continue
		}
		private := chat.last.Private
		chats[strings.ToLower(b.Name)] = guestTarget{binding: chat.binding, host: chat.host, writable: chat.writable, secret: private && remote.SecretChat(chat.host)}
		nicks := make([]string, 0, len(chat.last.Members))
		for _, m := range chat.last.Members {
			nicks = append(nicks, strings.ToLower(guestName(m.Nick)))
		}
		list = append(list, remote.Chat{ID: chat.binding, Writable: chat.writable, Channel: !private,
			Has: func(nick string) bool { return slices.Contains(nicks, strings.ToLower(nick)) }})
	}
	c.mu.Lock()
	c.chats, c.list = chats, list
	c.mu.Unlock()
}

func (c *guestClient) Close() error {
	if c.owns {
		c.client.Close()
	}
	return nil
}

func (c *guestClient) chat(name string) (guestTarget, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.chats[strings.ToLower(name)]
	return t, ok
}

// route picks the chat that carries a command of the whole network.
func (c *guestClient) route(command string) (relay.ID, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return remote.Route("", command, c.list)
}

// local runs fn on the network under the manager lock.
func (c *guestClient) local(fn func(n *Network)) {
	n := c.net
	n.m.Update(func() {
		if n.Client == c {
			fn(n)
		}
	})
}

// ExpectJoin has the frontend told when a channel the user asked for appears,
// if that is soon. Caller holds the lock.
func (n *Network) ExpectJoin(name string) {
	n.unhide(name)
	n.JoinFocus = name
	n.m.After(guestFocusWait, func() {
		if n.JoinFocus == name {
			n.JoinFocus = ""
		}
	})
}

// unhide brings back a chat that was hidden here.
func (n *Network) unhide(name string) { delete(n.Hidden, n.Fold(name)) }

// closeGuest asks the host to close a chat. The buffer goes when the host stops
// sharing it. Caller holds the lock.
func (n *Network) closeGuest(name string) {
	chat := n.chatFor(name)
	if chat == nil {
		// Opened here and never shared, so there is nothing to close there.
		delete(n.opened, n.Fold(name))
		n.removeBuffer(name)
		return
	}
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		n.Notice("Server", "Not connected, so "+name+" is still open on the host.")
		return
	}
	// A channel already left has no send target, and can still be closed.
	id := chat.binding
	go func() {
		if err := c.input(id, "/close", false); err != nil {
			c.local(func(n *Network) { n.Notice("Server", "Cannot close "+name+" on the host: "+err.Error()) })
		}
	}()
}

// openGuest opens a conversation from this side. The host decides which chats
// exist, so it is asked for one it doesn't share yet. Caller holds the lock.
func (n *Network) openGuest(name string) {
	n.unhide(name)
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready || IsChannel(name) || n.chatFor(name) != nil || name == "Server" {
		return
	}
	if n.opened == nil {
		n.opened = map[string]bool{}
	}
	n.opened[n.Fold(name)] = true
	n.State.Buffer(name)
	// A service's chat has nothing to show until it answers.
	if remote.SecretChat(name) {
		return
	}
	go func() {
		if err := c.command("/query " + name); err != nil {
			c.local(func(n *Network) { n.Notice(name, "Cannot open on the host: "+err.Error()) })
		}
	}()
}

// input runs one line on the host. Replies go to the server buffer.
func (c *guestClient) input(id relay.ID, text string, confirmed bool) error {
	send := c.client.InputReplies
	if confirmed {
		send = c.client.InputConfirmed
	}
	replies, err := send(id, text)
	if errors.Is(err, webbridge.ErrConfirm) && !confirmed {
		return &ConfirmError{Send: func() error { return c.input(id, text, true) }}
	}
	if err == nil && len(replies) > 0 {
		c.local(func(n *Network) {
			for _, reply := range replies {
				remote.AppendReply(n.State.Buffer("Server"), "[reply] "+guestText(reply))
			}
		})
	}
	return err
}

// command runs a command that belongs to no one chat.
func (c *guestClient) command(line string) error {
	id, err := c.route(line)
	if err != nil {
		return err
	}
	return c.input(id, line, false)
}

// prepare binds a message to the chat shared under this name now, so a change
// on the host can't move it to another one before it is sent.
// A want other than 0 refuses a chat that is no longer bound to it.
func (c *guestClient) prepare(target, text string, action bool, want relay.ID) (func() error, error) {
	// The host would run such a line as a command.
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		return nil, errors.New("a message to a relay chat can't start with a slash")
	}
	line := text
	if action {
		line = "/me " + text
	}
	t, open := c.chat(target)
	if want != 0 && (!open || t.binding != want) {
		return nil, errors.New("the chat changed on the host, so nothing more was sent")
	}
	if !open {
		if action {
			return nil, errors.New("open the conversation before sending an action")
		}
		if target == "" || strings.ContainsAny(target, " \t\r\n") {
			return nil, errors.New("invalid message target")
		}
		msg := "/msg " + target + " " + text
		return func() error {
			err := c.command(msg)
			if err == nil && remote.SecretChat(target) {
				c.sentSecret("Server", target)
			}
			return err
		}, nil
	}
	if !t.writable {
		return nil, errors.New("can't send to " + target + " right now")
	}
	var send func(bool) error
	send = func(confirmed bool) error {
		err := c.input(t.binding, line, confirmed)
		var confirm *ConfirmError
		if errors.As(err, &confirm) {
			return &ConfirmError{Send: func() error { return send(true) }}
		}
		if err == nil && t.secret {
			c.sentSecret(target, target)
		}
		return err
	}
	return func() error { return send(false) }, nil
}

// sentSecret notes a line to a service, which the host never sends back.
func (c *guestClient) sentSecret(buffer, peer string) {
	c.local(func(n *Network) {
		where := buffer
		if n.opened[n.Fold(peer)] {
			where = peer
		}
		remote.AppendReply(n.State.Buffer(where), "Sent to "+peer+" · the text isn't shown")
	})
}

// GuestSend prepares a message typed in a relay buffer. Caller holds the lock,
// and calls what is returned without it.
func (n *Network) GuestSend(target, text string, action bool) (func() error, error) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return nil, errors.New("not connected")
	}
	return c.prepare(target, text, action, 0)
}

// GuestSender is for sending several lines to one chat over time. It stops if
// the host changes what that name stands for. Caller holds the lock, and calls
// what is returned without it.
func (n *Network) GuestSender(target string) (func(line string) error, error) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return nil, errors.New("not connected")
	}
	t, open := c.chat(target)
	if !open {
		return nil, errors.New("open the conversation first")
	}
	return func(line string) error {
		send, err := c.prepare(target, line, false, t.binding)
		if err != nil {
			return err
		}
		return send()
	}, nil
}

// Guest reports whether the network is carried by an Irkki relay.
func (n *Network) Guest() bool { return n.Profile.Backend == guestBackend }

func (c *guestClient) SendChat(target, text string, action bool) (bool, error) {
	send, err := c.prepare(target, text, action, 0)
	if err != nil {
		return true, err
	}
	// The host's window shows what was sent.
	return true, send()
}

// inChat runs a command in the chat it is about.
func (c *guestClient) inChat(name, line string) error {
	t, open := c.chat(name)
	if !open || !t.writable {
		return fmt.Errorf("can't do that in %s right now", name)
	}
	return c.input(t.binding, line, false)
}

func (c *guestClient) Join(channel string) error { return c.JoinKey(channel, "") }
func (c *guestClient) JoinKey(channel, key string) error {
	return c.command(strings.TrimSpace("/join " + channel + " " + key))
}
func (c *guestClient) Part(channel, reason string) error {
	line := "/part"
	// The host reads a first word like "#rust" as the channel to leave, so the
	// channel is named ahead of any reason.
	if t, open := c.chat(channel); open && reason != "" {
		line = "/part " + t.host + " " + reason
	}
	return c.inChat(channel, line)
}
func (c *guestClient) Nick(nick string) error { return c.command("/nick " + nick) }
func (c *guestClient) Away(reason string) error {
	return c.command(strings.TrimSpace("/away " + reason))
}
func (c *guestClient) SetTopic(channel, text string) error {
	if text == "" {
		text = "-"
	}
	return c.inChat(channel, "/topic "+text)
}

func (c *guestClient) Whois(string) error                 { return errGuestUnavailable }
func (c *guestClient) Topic(string) error                 { return errGuestUnavailable }
func (c *guestClient) List() error                        { return errGuestUnavailable }
func (c *guestClient) Tool(irc.ToolAction) error          { return errGuestUnavailable }
func (c *guestClient) TypingSupported() bool              { return false }
func (c *guestClient) Typing(string, string) error        { return nil }
func (c *guestClient) ReadCommand() string                { return "" }
func (c *guestClient) ReadMarker(string, time.Time) error { return nil }

// HasChat reports whether the host shares a chat under this name.
func (n *Network) HasChat(name string) bool { return n.chatFor(name) != nil }

// GuestWritable reports whether a line typed in a buffer of a relay network can
// be sent. A conversation the host doesn't share yet can still be messaged.
func (n *Network) GuestWritable(name string) bool {
	c := n.chatFor(name)
	return n.Ready && (c == nil || c.writable)
}
