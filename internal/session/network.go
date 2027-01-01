package session

import (
	"context"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

// Client is what a frontend can ask of a connection, whichever protocol it
// speaks. *irc.Client satisfies most of it; relay sessions get an adapter.
type Client interface {
	Close() error
	Join(string) error
	JoinKey(channel, key string) error
	Part(channel, reason string) error
	Nick(string) error
	Whois(string) error
	Topic(string) error
	SetTopic(channel, text string) error
	List() error
	// Away marks the user away with a reason, or back when it is empty.
	Away(reason string) error
	SendChat(target, text string, action bool) (echo bool, err error)
	Tool(irc.ToolAction) error
	TypingSupported() bool
	Typing(target, state string) error
	ReadCommand() string
	ReadMarker(target string, at time.Time) error
}

// Network is one connection and everything shown for it. Every field is
// guarded by the Manager lock.
type Network struct {
	Masks *core.MaskList
	m     *Manager

	ID      string
	Profile core.Profile
	State   *core.State
	// Parent is the connection a bouncer child or relay group hangs under.
	Parent *Network

	Client Client
	IRC    *irc.Client // set for direct IRC sessions
	Relay  relay.Session

	Gen    int // bumped on every connect/disconnect; stale goroutines compare it
	Status string
	Ready  bool
	Closed core.ClosedBuffers
	Hidden map[string]bool
	Retry  core.Reconnector
	// Recovery tracks the lines missed during the last connection drop.
	Recovery  core.Recovery
	LastSpoke map[string]time.Time
	// JoinFocus, when set, is a channel the frontend wants shown once joined.
	JoinFocus string
	Secret    string
	// NeedTOTP is set when a WeeChat relay asked for a fresh authenticator code.
	NeedTOTP bool
	// Away is our own away state, as far as the server told us.
	Away bool
	// formerID is set on the groups of an Injected account; see FormerID.
	formerID string
	// UpstreamState is the state a bouncer reported for a child network.
	UpstreamState string
	// RetryAt is when the pending reconnect fires, for a countdown. It is
	// meaningful while Phase is PhaseReconnecting.
	RetryAt time.Time
	// retrying is set while a reconnect timer runs after an unexpected drop.
	retrying bool
	// retryPaused is set after CancelRetry, until a connect, a disconnect or
	// ResumeRetry.
	retryPaused bool
	// userOff is set when the user disconnected a bouncer child, so it stays
	// off until its parent connects again.
	userOff bool
	// askCert marks an attempt made by someone here, until it fails.
	askCert bool

	Typing *core.Typing
	sender core.TypingSender
	tick   bool

	read    map[string]time.Time
	syncs   map[string]*core.ReadSync
	hist    map[string]time.Time // history requests in flight, by folded buffer
	shift   map[string]int
	noOlder map[string]bool
	before  map[string]bool // history requests that asked for older lines
	joinKey map[string]string
	flags   saveState

	cancel context.CancelFunc
	relayS *relayState
	// guest is set while connected to an Irkki relay, on the connection and the
	// networks under it. The epoch and newest cursor outlast a reconnect.
	guest       *guest
	guestEpoch  string
	guestSeen   uint64
	guestAlerts bool
	// guestKept holds the settings of host networks that went away, by name.
	guestKept map[string]guestSettings
	// opened holds the folded names of chats opened on a guest's network that
	// the host doesn't share yet.
	opened map[string]bool
	// hostRow and hostGroup are the host's numbers for a network of its own.
	hostRow, hostGroup uint64
	// Diag records connection events and link statistics for /netstatus.
	Diag core.Diagnostics
	// List is the channel list being gathered by /list, or the last one.
	List  *ChannelList
	disco *discovery
	play  playbackState
	// detected is "soju" when a plain IRC profile turned out to be a soju
	// account. It stays out of the saved profile.
	detected string
	// identity is the account the current children belong to.
	identity string
	requests []*upstreamRequest
}

type saveState struct {
	dirty bool
	armed bool
}

// Label is the name shown for the network.
func (n *Network) Label() string {
	if n.Profile.Name != "" {
		return n.Profile.Name
	}
	return n.Profile.Address
}

// Fold folds a buffer name the way this server does.
func (n *Network) Fold(s string) string { return n.State.Roster.Fold(s) }

// Notice appends a local line to a buffer of the network.
func (n *Network) Notice(buffer, text string) {
	n.State.Buffer(buffer).Add(core.Entry{Text: text, At: time.Now()})
}

// Add lists a profile in the manager, offline, and returns its network.
func (m *Manager) Add(p core.Profile) *Network {
	if n := m.Network(p.ID); n != nil && p.ID != "" {
		return n
	}
	n := &Network{m: m, ID: p.ID, Hidden: map[string]bool{}}
	n.reset(p)
	n.Status = "Offline"
	m.Nets = append(m.Nets, n)
	return n
}

// reset prepares the network for a new session. Buffers and transcripts stay,
// so a reconnect keeps what was on screen; the roster starts over.
func (n *Network) reset(p core.Profile) {
	n.List = nil
	n.Masks = nil
	// A relay's own layout isn't saved, so a closed host window is carried over
	// a reconnect here.
	closed := n.Profile.Backend == guestBackend && n.State != nil && n.Hidden[n.Fold(HostWindow)]
	n.Profile = p
	if n.State == nil {
		n.State = core.NewState(p.Nick)
		n.State.Scrollback = n.m.Prefs.Scrollback
	} else {
		n.State.Roster = irc.NewRoster()
		n.State.Nick = p.Nick
	}
	n.LastSpoke = map[string]time.Time{}
	n.Closed = core.ClosedBuffers{}
	for k, v := range p.ClosedBuffers {
		if v {
			n.Closed[k] = true
		}
	}
	n.Hidden = map[string]bool{}
	for k, v := range p.HiddenBuffers {
		if v {
			n.Hidden[k] = true
		}
	}
	if closed {
		n.Hidden[n.Fold(HostWindow)] = true
	}
	n.read = map[string]time.Time{}
	for k, at := range p.ReadMarkers {
		n.read[k] = at
	}
	n.syncs = map[string]*core.ReadSync{}
	n.hist = map[string]time.Time{}
	n.shift = map[string]int{}
	n.noOlder = map[string]bool{}
	n.before = map[string]bool{}
	if n.joinKey == nil {
		n.joinKey = map[string]string{}
	}
	n.Typing = core.NewTyping(n.State.Roster.Fold)
	n.sender = core.TypingSender{}
	n.disco = nil
	n.detected = ""
	n.State.HighlightWords = append([]string(nil), n.m.Prefs.HighlightWords...)
	n.State.OnAlert = func(buffer string, e core.Entry) {
		if n.Muted(buffer) || !n.Profile.WeeChat.AllowsAlert(n.WeeChatMetadata(buffer), e.Highlight) {
			return
		}
		if n.m.OnAlert != nil {
			n.m.OnAlert(n, buffer, e)
		}
	}
	n.State.OnLine = nil
	if n.m.LogHistory && (p.Backend == "" || p.Backend == "irc") {
		id, roster := p.ID, n.State.Roster
		n.State.OnLine = func(buffer, msgID string, at time.Time, author, text string, highlight, action bool) {
			core.LogLine(id, roster, buffer, msgID, at, author, text, core.EventNone, highlight, action)
		}
	}
	if p.Backend == "weechat" || p.Backend == guestBackend || core.IsInjectedBackend(p.Backend) {
		n.State.Roster.Apply(irc.Message{Command: "005", Params: []string{p.Nick, "PREFIX=(qaohv)~&@%+", "supported"}}, p.Nick)
	}
	for _, b := range n.State.Buffers {
		n.applySavedRead(b)
	}
}

// IsRelay reports whether the network is carried over a relay session.
func (n *Network) IsRelay() bool {
	if n.Parent != nil && n.relayS == nil && strings.Contains(n.ID, "/relay/") {
		return true
	}
	return n.Profile.Backend == "weechat" || n.Profile.Backend == guestBackend || core.IsInjectedBackend(n.Profile.Backend)
}

// Buffers lists the visible buffers in display order.
func (n *Network) Buffers() []string {
	var names []string
	for _, b := range n.State.Buffers {
		if b.Name != "Server" && (n.Closed.Has(n.State.Roster, b.Name) || n.Hidden[n.Fold(b.Name)] || n.Profile.WeeChat.FollowHidden && n.WeeChatMetadata(b.Name).Hidden) {
			continue
		}
		names = append(names, b.Name)
	}
	return n.weeChatOrder(OrderBuffers(names, n.Profile.BufferOrder, n.State.Roster.Fold))
}

// AllBuffers lists hidden buffers too, for the buffer manager.
func (n *Network) AllBuffers() []string {
	var names []string
	for _, b := range n.State.Buffers {
		if b.Name != "Server" && n.Closed.Has(n.State.Roster, b.Name) {
			continue
		}
		names = append(names, b.Name)
	}
	return OrderBuffers(names, n.Profile.BufferOrder, n.State.Roster.Fold)
}

// IsHidden reports whether the buffer is hidden from the sidebar.
func (n *Network) IsHidden(buffer string) bool { return n.Hidden[n.Fold(buffer)] }

// SetHidden hides or shows a buffer and saves the layout.
func (n *Network) SetHidden(buffer string, hide bool) {
	if buffer == "Server" {
		return
	}
	if hide {
		n.Hidden[n.Fold(buffer)] = true
	} else {
		delete(n.Hidden, n.Fold(buffer))
	}
	n.saveLater()
}

// Muted reports the mute flag of a buffer.
func (n *Network) Muted(buffer string) bool {
	return n.Profile.BufferFlag(n.State.Roster, buffer, core.FlagMute)
}

// Quiet reports whether join/part/quit lines are hidden in the buffer.
func (n *Network) Quiet(buffer string) bool {
	return n.Profile.BufferFlag(n.State.Roster, buffer, core.FlagHideEvents)
}

// SetFlag turns a per-buffer flag (core.FlagMute, core.FlagHideEvents) on or
// off and saves it.
func (n *Network) SetFlag(buffer, flag string, on bool) {
	n.Profile.SetBufferFlag(n.State.Roster, buffer, flag, on)
	n.saveLater()
}

// Move puts a buffer at position pos (0 is first after Server) and saves the
// order.
func (n *Network) Move(buffer string, pos int) {
	order := n.Buffers()
	// MoveTo counts from 1 with Server as the first slot.
	n.Profile.BufferOrder = core.MoveTo(order, buffer, pos+2, 1, n.State.Roster.Same)
	n.saveLater()
}

// CloseBuffer hides a conversation locally on WeeChat. On other backends
// it parts a channel. Server disconnects the network. For an Injected account, Server only
// takes its group out of the sidebar, until Show or the account reconnects:
// closing a buffer must not disconnect anything for other clients.
func (n *Network) CloseBuffer(name string) {
	// Closing a chat closes it on the host, which leaves a channel. The server
	// buffer only takes the network out of the window here.
	if n.Guest() {
		switch {
		case n.IsHostWindow(name):
			// It is the host's, so closing it only takes it out of this window.
			n.SetHidden(name, true)
		case name != "Server":
			n.closeGuest(name)
		case n.relayChild():
			n.userOff = true
			n.Parent.Notice("Server", n.Label()+" is hidden. /remote reconnect "+n.Parent.Label()+" brings it back.")
		default:
			n.UserDisconnect()
		}
		return
	}
	if name == "Server" {
		if n.InjectedGroup() {
			n.userOff = true
			return
		}
		n.UserDisconnect()
		return
	}
	if IsChannel(name) && !core.IsWeeChatBackend(n.relayBackend()) && n.Client != nil && n.Ready {
		c := n.Client
		go func() {
			if err := c.Part(name, ""); err != nil {
				n.m.Update(func() {
					n.Notice("Server", "Could not leave "+name+", so you are still in it. /join "+name+" shows it again. "+err.Error())
				})
			}
		}()
	}
	if n.IRC != nil && !IsChannel(name) {
		n.monitor(name, false)
	}
	n.Closed = n.Closed.Close(n.State.Roster, name)
	n.Profile.ClosedBuffers = n.Closed
	n.saveLater()
}

// Reopen undoes CloseBuffer for a buffer the user opens again. It reports
// whether that brought back a buffer the backend already had.
func (n *Network) Reopen(name string) bool {
	if n.Closed.Reopen(n.State.Roster, name) {
		n.Profile.ClosedBuffers = n.Closed
		n.saveLater()
	}
	// The mark can be gone while the buffer is still held back.
	return n.unpark(name)
}

// Open creates a conversation buffer (a query) and starts watching its peer.
func (n *Network) Open(name string) {
	n.Reopen(name)
	// The host decides which chats exist. One it doesn't share yet appears
	// when it does.
	if n.Guest() {
		n.openGuest(name)
		return
	}
	n.State.Buffer(name)
	n.applySavedRead(n.State.Buffer(name))
	if !IsChannel(name) {
		n.monitor(name, true)
		// A relay only has, and only encrypts, the conversations it has open.
		if c, ok := n.Client.(*relayClient); ok && n.Ready {
			if _, open := c.buffer(name); !open {
				go func() { _ = c.openQuery(name) }()
			}
		}
	}
}

func (n *Network) monitor(nick string, on bool) {
	if nick == "Server" || IsChannel(nick) || n.IRC == nil || n.BouncerKind() != "" {
		return
	}
	c := n.IRC
	go c.Monitor(nick, on)
}

// SetJoinKey remembers a channel key for reconnects. It lives in memory only.
func (n *Network) SetJoinKey(channel, key string) {
	if key != "" {
		n.joinKey[n.Fold(channel)] = key
	}
}

// Members lists the nicks of a channel, most recent speakers first.
func (n *Network) Members(channel string) []string {
	members := n.State.Roster.Members(channel)
	nicks := make([]string, 0, len(members))
	for _, m := range members {
		if !n.State.Roster.Same(m.Nick, n.State.Nick) {
			nicks = append(nicks, m.Nick)
		}
	}
	sortBySpoke(nicks, func(s string) time.Time { return n.LastSpoke[n.Fold(s)] })
	return nicks
}

// InChannel finds an open channel of an Injected network and returns its name
// as the network spells it. Injected drops a channel's buffer once the account
// leaves, so an open one is a channel the account is in.
func (n *Network) InChannel(channel string) (string, bool) {
	c, ok := n.Client.(*relayClient)
	if !ok || !core.IsInjectedBackend(n.relayBackend()) || n.Closed.Has(n.State.Roster, channel) {
		return "", false
	}
	for _, b := range n.State.Buffers {
		if n.State.Roster.Same(b.Name, channel) {
			_, bound := c.buffer(b.Name)
			return b.Name, bound
		}
	}
	return "", false
}

// joinWait is how long an accepted join may take to show its channel.
const joinWait = 15 * time.Second

// ConfirmJoin says so in buffer when a join that was accepted has not brought
// up its channel after a while. Injected answers before the IRC server does, so
// a refused join is otherwise silent. It does nothing on other backends, and
// must be called without the Manager lock.
func (n *Network) ConfirmJoin(buffer, channel string) {
	n.m.Update(func() {
		if !IsChannel(channel) || !core.IsInjectedBackend(n.relayBackend()) {
			return
		}
		gen, wait := n.Gen, n.m.JoinWait
		if wait <= 0 {
			wait = joinWait
		}
		time.AfterFunc(wait, func() {
			n.m.Update(func() {
				if _, in := n.InChannel(channel); in || n.Gen != gen {
					return
				}
				if n.State.Roster.Same(n.JoinFocus, channel) {
					n.JoinFocus = ""
				}
				n.Notice(buffer, channel+" has not appeared. The server may have refused the join; look in the Server buffer.")
			})
		})
	})
}
