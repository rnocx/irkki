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
	// With the link down every chat is unknown, so nothing can be told apart.
	if (!n.Ready || n.guest == nil) && !n.opened[n.Fold(name)] {
		n.Notice("Server", "Not connected, so "+name+" is still open on the host.")
		return
	}
	if chat == nil {
		// Opened here and never shared, so there is nothing to close there.
		delete(n.opened, n.Fold(name))
		n.removeBuffer(name)
		return
	}
	c, ok := n.Client.(*guestClient)
	if !ok {
		return
	}
	// A channel already left has no send target, and can still be closed.
	id := chat.binding
	go func() {
		if err := c.input(id, "/close", false, ""); err != nil {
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

// input runs one line on the host. Replies go to the buffer named where, or to
// the server buffer once that has gone.
func (c *guestClient) input(id relay.ID, text string, confirmed bool, where string) error {
	send := c.client.InputReplies
	if confirmed {
		send = c.client.InputConfirmed
	}
	replies, err := send(id, text)
	if errors.Is(err, webbridge.ErrConfirm) && !confirmed {
		return &ConfirmError{Send: func() error { return c.input(id, text, true, where) }}
	}
	if err == nil && len(replies) > 0 {
		c.local(func(n *Network) {
			if where == "" || !n.HasChat(where) {
				where = "Server"
			}
			for _, reply := range replies {
				remote.AppendReply(n.State.Buffer(where), "[reply] "+guestText(reply))
			}
			n.readIfViewed(where)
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
	return c.input(id, line, false, "")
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
		err := c.input(t.binding, line, confirmed, target)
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

// GuestBinding is what a name stands for on the host now, or 0 if the host
// shares no such chat. Take it when a line is written and give it back when the
// line is sent, so a rename in between can't move it. Caller holds the lock.
func (n *Network) GuestBinding(name string) relay.ID {
	if chat := n.chatFor(name); chat != nil {
		return chat.binding
	}
	return 0
}

// GuestChatKey identifies the chat behind a name apart from how it is sent to.
// It is false when the link is down or the host shares no such chat.
func (n *Network) GuestChatKey(name string) (uint64, bool) {
	if chat := n.chatFor(name); chat != nil {
		return chat.last.ID, true
	}
	return 0, false
}

// GuestSend prepares a message typed in a relay buffer. A want other than 0 is
// the binding the message was written for. Caller holds the lock, and calls
// what is returned without it.
func (n *Network) GuestSend(target, text string, action bool, want relay.ID) (func() error, error) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return nil, errors.New("not connected")
	}
	return c.prepare(target, text, action, want)
}

// GuestPart and GuestTopic bind to the chat now, and run without the lock.
func (n *Network) GuestPart(channel, reason string) (func() error, error) {
	line := "/part"
	// The host reads a first word like "#rust" as the channel to leave, so the
	// channel is named ahead of any reason.
	if chat := n.chatFor(channel); chat != nil && reason != "" {
		line = "/part " + chat.host + " " + reason
	}
	return n.guestLine(channel, line)
}

func (n *Network) GuestTopic(channel, text string) (func() error, error) {
	if text == "" {
		text = "-"
	}
	return n.guestLine(channel, "/topic "+text)
}

func (n *Network) guestLine(name, line string) (func() error, error) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return nil, errors.New("not connected")
	}
	chat := n.chatFor(name)
	if chat == nil || !chat.writable {
		return nil, fmt.Errorf("can't do that in %s right now", name)
	}
	id := chat.binding
	return func() error { return c.input(id, line, false, name) }, nil
}

// GuestSender is for sending several lines to one chat over time. It stops if
// the host changes what that name stands for. Caller holds the lock, and calls
// what is returned without it.
func (n *Network) GuestSender(target string, want relay.ID) (func(line string) error, error) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return nil, errors.New("not connected")
	}
	t, open := c.chat(target)
	if !open || want != 0 && t.binding != want {
		return nil, errors.New("open the conversation first, the chat may have changed on the host")
	}
	return func(line string) error {
		send, err := c.prepare(target, line, false, t.binding)
		if err != nil {
			return err
		}
		return send()
	}, nil
}

// GuestCommand prepares a typed command for the host. From a channel or chat
// it goes to that chat, and from a server buffer to whichever shared chat can
// carry it. Caller holds the lock, and calls what is returned without it.
func (n *Network) GuestCommand(buffer, line string) (func() error, error) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return nil, errors.New("not connected")
	}
	line = n.memberSpelling(buffer, line)
	var id relay.ID
	if buffer == "Server" {
		var err error
		if id, err = c.route(line); err != nil {
			return nil, err
		}
	} else {
		chat := n.chatFor(buffer)
		if chat == nil || !chat.writable {
			return nil, fmt.Errorf("can't do that in %s right now", buffer)
		}
		id = chat.binding
	}
	var run func(bool) error
	run = func(confirmed bool) error {
		err := c.input(id, line, confirmed, buffer)
		var confirm *ConfirmError
		if errors.As(err, &confirm) {
			return &ConfirmError{Send: func() error { return run(true) }}
		}
		return err
	}
	return func() error { return run(false) }, nil
}

// memberSpelling writes a moderated nickname the way the member list does,
// since the host matches it exactly.
func (n *Network) memberSpelling(buffer, line string) string {
	fields := strings.Fields(line)
	if len(fields) < 2 || !IsChannel(buffer) {
		return line
	}
	switch strings.ToLower(fields[0]) {
	case "/op", "/deop", "/voice", "/devoice", "/kick":
	default:
		return line
	}
	for _, m := range n.State.Roster.Members(buffer) {
		if n.State.Roster.Same(m.Nick, fields[1]) {
			// Not in the command word, which may hold the same letters.
			command, rest, _ := strings.Cut(line, " ")
			return command + " " + strings.Replace(rest, fields[1], m.Nick, 1)
		}
	}
	return line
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
	return c.input(t.binding, line, false, name)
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

// GuestNickActions are what the host allows for a member of a shared channel.
// Caller holds the lock.
func (n *Network) GuestNickActions(buffer, nick string) []string {
	c, ok := n.Client.(*guestClient)
	chat := n.chatFor(buffer)
	if !ok || !n.Ready || chat == nil || !chat.writable {
		return nil
	}
	r := n.State.Roster
	return remote.NickActions(remote.Member{
		Shared:   IsChannel(buffer) && slices.ContainsFunc(r.Members(buffer), func(m irc.Member) bool { return r.Same(m.Nick, nick) }),
		Other:    !r.Same(nick, n.State.Nick),
		Operator: strings.ContainsAny(r.Prefix(buffer, n.State.Nick), "~&@"),
		Service:  remote.IsService(nick),
	}, c.client.Supports)
}

// GuestWhois looks a nickname up through a channel it is in, and lists the
// answer in the buffer it was asked from. Caller holds the lock, and calls what
// is returned without it.
func (n *Network) GuestWhois(buffer, nick string) (func() error, error) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return nil, errors.New("not connected")
	}
	var id relay.ID
	r := n.State.Roster
	if chat := n.chatFor(buffer); chat != nil && chat.writable && IsChannel(buffer) {
		for _, m := range r.Members(buffer) {
			if r.Same(m.Nick, nick) {
				id, nick = chat.binding, m.Nick
			}
		}
	}
	if id == 0 {
		var err error
		if id, err = c.route("/whois " + nick); err != nil {
			return nil, err
		}
	}
	return func() error {
		lines, err := c.client.Whois(id, nick)
		if err != nil {
			return err
		}
		c.local(func(n *Network) {
			where := buffer
			if !n.HasChat(where) {
				where = "Server"
			}
			for _, entry := range lines {
				for _, line := range strings.Split(entry, "\n") {
					remote.AppendReply(n.State.Buffer(where), "[whois] "+guestText(line))
				}
			}
			n.readIfViewed(where)
		})
		return nil
	}, nil
}

// GuestAccess says what the host lets this guest do. Caller holds the lock.
func (n *Network) GuestAccess() string {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return ""
	}
	if c.client.Capabilities() == nil {
		return "older host, abilities unknown"
	}
	var can []string
	for _, ability := range []string{"send", "history", "me", "query", "msg", "read", "join", "part", "nick", "topic", "whois", "away", "invite", "notice", "ctcp", "op", "deop", "voice", "devoice", "kick", "ban", "unban", "mode", "close", "otr", "service", "status-v1", "host-v1"} {
		if c.client.Supports(ability) {
			can = append(can, ability)
		}
	}
	if c.client.Supports("read-only") {
		can = append([]string{"read-only"}, can...)
	}
	return strings.Join(can, " ")
}

// readIfViewed keeps an answer in the open buffer from counting as unread.
func (n *Network) readIfViewed(buffer string) {
	if n.m.isViewed(n, buffer) && !n.m.ViewingHeld {
		n.MarkRead(buffer)
	}
}

// GuestOTR reports whether the host takes OTR commands for this chat from a
// guest. It does so only for private conversations with people.
func (n *Network) GuestOTR(buffer string) bool {
	c, ok := n.Client.(*guestClient)
	chat := n.chatFor(buffer)
	return ok && n.Ready && chat != nil && chat.writable && chat.last.Private &&
		!remote.IsService(chat.host) && c.client.Supports("otr")
}

// HostLink is the connection a request to the host goes over. current reports,
// under the lock, whether it is still the one, so that nothing prepared for one
// host reaches another. Caller holds the lock.
func (n *Network) HostLink() (client *relayapi.Client, current func() bool, ok bool) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready {
		return nil, nil, false
	}
	return c.client, func() bool { return n.Client == c && n.Ready && n.m.Network(n.ID) == n }, true
}

// HostJoinTarget is set for a network of the host's own connections that shares
// no chat a /join could be typed in, so the host has to be asked directly.
// Caller holds the lock.
func (n *Network) HostJoinTarget() (uint64, bool) {
	c, ok := n.Client.(*guestClient)
	if !ok || !n.Ready || n.Parent == nil || n.hostRow == 0 || n.hostGroup != 0 {
		return 0, false
	}
	if _, err := c.route("/join #x"); err == nil {
		return 0, false
	}
	return n.hostRow, true
}

// HostSay writes an answer about the host where it was asked. Caller holds the
// lock.
func (n *Network) HostSay(buffer string, lines ...string) {
	if !n.HasBuffer(buffer) {
		buffer = "Server"
	}
	for _, line := range lines {
		remote.AppendReply(n.State.Buffer(buffer), line)
	}
	n.readIfViewed(buffer)
}

// HasBuffer reports whether a buffer exists. Caller holds the lock.
func (n *Network) HasBuffer(name string) bool {
	return slices.ContainsFunc(n.State.Buffers, func(b *core.Buffer) bool { return n.State.Roster.Same(b.Name, name) })
}
