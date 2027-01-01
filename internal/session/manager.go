package session

import (
	"context"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/core"
)

// Prefs are the app-wide settings sessions consult. They are read under the
// Manager lock.
type Prefs struct {
	HighlightWords []string
	IgnoreRules    []string
	ShowTyping     bool
	SendTyping     bool
	// QuietEvents drops join, part, quit and nick lines for people who have
	// not spoken in the last QuietWindow. The roster is still kept up to date.
	QuietEvents bool
	// Scrollback is how many entries each buffer keeps; zero means
	// core.DefaultScrollback. Apply a change with Manager.SetScrollback.
	Scrollback int
}

// QuietWindow is how recently someone must have spoken for their membership
// events to show while QuietEvents is on.
const QuietWindow = 5 * time.Minute

// RelayBuffer resolves a relay buffer id to the network and buffer it shows.
type RelayBuffer func(relay.ID) (netID, name string, ok bool)

// Hooks lets a frontend's scripting engine see traffic. It is optional and must
// be set before any network connects.
type Hooks interface {
	// FilterIRC sees a live line before it is filed, on the connection's
	// reader goroutine and without the manager lock, so a slow script cannot
	// freeze the window. It returns the (possibly rewritten) message and
	// whether to drop it.
	FilterIRC(netID, network string, m irc.Message) (irc.Message, bool)
	// FilterRelay is FilterIRC for a live line from a WeeChat relay or
	// Injected session. buffer finds the network id and buffer name of a relay
	// buffer; it is safe to call from the reader goroutine.
	FilterRelay(buffer RelayBuffer, r relay.Response) (relay.Response, bool)
	// Emit reports a notification event such as "connect" or "disconnect". It
	// may be called with the lock held and must not block.
	Emit(event string, fields map[string]any)
}

// Manager holds every network of a running client. One mutex guards the
// manager, its networks and everything reachable from them; frontends take it
// for the length of a frame, and background goroutines use Update.
type Manager struct {
	mu sync.Mutex

	Nets  []*Network
	Prefs Prefs
	// Hooks, when set, connects a scripting engine.
	Hooks Hooks

	// Focused says whether the window has focus. Lines that arrive in the
	// buffer on screen only count as read while it does.
	Focused bool
	// ViewingHeld is set by a frontend while the reader is scrolled up in the
	// buffer on screen. A relay guest then doesn't report it as read.
	ViewingHeld bool

	// Notify asks the frontend for a new frame. It is called without the lock
	// held, from any goroutine.
	Notify func()
	// OnOwnJoin runs, with the lock held, when we join a channel.
	OnOwnJoin      func(n *Network, channel string)
	OnCommandError func(*Network, string)
	// OnCertificate runs, with the lock held, after a connection was refused
	// over its certificate. asked is set for an attempt someone here made.
	OnCertificate func(n *Network, report certpin.Report, asked bool)
	// JoinWait is how long ConfirmJoin waits for the channel. Zero means
	// joinWait.
	JoinWait time.Duration
	// OnAlert runs, with the lock held, for each new unread mention or private
	// message in a buffer that is not muted.
	OnAlert func(n *Network, buffer string, e core.Entry)
	// OnRelayState runs after a guest connection has taken in the host's state.
	OnRelayState func(owner *Network)
	// OnRelayClosing runs before a remote buffer disappears, under the manager lock.
	OnRelayClosing func(n *Network, buffer string)
	OnRelayRename  func(n *Network, oldName, newName string)
	// OnNetworkRemoved runs, with the lock held, after a child network that a
	// bouncer or relay withdrew has been dropped.
	OnNetworkRemoved func(n *Network)

	// Persist writes layout, flags and read markers to config.toml, and
	// LogHistory feeds chat lines to the on-disk log. Tests and the demo leave
	// both off.
	Persist    bool
	LogHistory bool

	viewing       *Network
	viewingBuffer string
	ctx           context.Context
	cancel        context.CancelFunc
	dismissed     map[string]bool
}

// NewManager returns an empty manager that treats the window as focused.
func NewManager() *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{Focused: true, ctx: ctx, cancel: cancel, dismissed: map[string]bool{}, Prefs: Prefs{ShowTyping: true}}
}

// Lock and Unlock guard all state reachable from the manager.
func (m *Manager) Lock()   { m.mu.Lock() }
func (m *Manager) Unlock() { m.mu.Unlock() }

// Update runs fn under the lock and asks for a new frame. It is the only way
// background goroutines reach shared state.
func (m *Manager) Update(fn func()) {
	m.mu.Lock()
	fn()
	m.mu.Unlock()
	m.notify()
}

func (m *Manager) notify() {
	if m.Notify != nil {
		m.Notify()
	}
}

// After runs fn under the lock after d, unless the manager shuts down first.
func (m *Manager) After(d time.Duration, fn func()) {
	time.AfterFunc(d, func() {
		if m.ctx.Err() == nil {
			m.Update(fn)
		}
	})
}

// SetViewing tells the manager which buffer is on screen. Caller holds the lock.
func (m *Manager) SetViewing(n *Network, buffer string) {
	m.viewing, m.viewingBuffer = n, buffer
}

// Viewing returns the buffer on screen.
func (m *Manager) Viewing() (*Network, string) { return m.viewing, m.viewingBuffer }

// SetFocused records window focus. Regaining it reads the buffer on screen.
// Caller holds the lock.
func (m *Manager) SetFocused(on bool) {
	if m.Focused == on {
		return
	}
	m.Focused = on
	if on && m.viewing != nil {
		m.viewing.MarkRead(m.viewingBuffer)
	}
}

// isViewed reports whether lines arriving in the buffer are being read now.
func (m *Manager) isViewed(n *Network, buffer string) bool {
	return m.Focused && m.viewing == n && n != nil && n.State.Roster.Same(m.viewingBuffer, buffer)
}

// Network returns the network of a profile ID.
// SetScrollback sets how many entries each buffer keeps (core.ClampScrollback
// applies) and trims the buffers that hold more. Caller holds the lock.
func (m *Manager) SetScrollback(n int) {
	n = core.ClampScrollback(n)
	m.Prefs.Scrollback = n
	for _, net := range m.Nets {
		if net.State != nil {
			net.State.SetScrollback(n)
		}
	}
}

func (m *Manager) Network(id string) *Network {
	for _, n := range m.Nets {
		if n.ID == id {
			return n
		}
	}
	return nil
}

// Children lists the networks derived from parent (bouncer or relay groups).
func (m *Manager) Children(parent *Network) []*Network {
	var out []*Network
	for _, n := range m.Nets {
		if n.Parent == parent {
			out = append(out, n)
		}
	}
	return out
}

// Shutdown closes every connection and flushes pending layout writes.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cancel()
	for _, n := range m.Nets {
		n.flush()
		n.savePlayback()
		n.Disconnect()
	}
}

// OrderBuffers puts Server first, then channels, then private conversations.
// Inside each group buffers are sorted by name, ignoring case and the channel
// sigil, and then the saved order (if any) is applied on top.
func OrderBuffers(names, saved []string, fold func(string) string) []string {
	group := func(n string) int {
		switch {
		case n == "Server":
			return 0
		case IsChannel(n):
			return 1
		}
		return 2
	}
	key := func(n string) string { return strings.TrimLeft(fold(n), "#&") }
	out := append([]string(nil), names...)
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := group(out[i]), group(out[j])
		if gi != gj {
			return gi < gj
		}
		return key(out[i]) < key(out[j])
	})
	if len(saved) > 0 {
		out = core.ApplyOrder(out, saved, fold)
		// Server always leads, whatever a saved order says.
		sort.SliceStable(out, func(i, j int) bool { return out[i] == "Server" && out[j] != "Server" })
	}
	return out
}

// IsChannel reports whether a buffer name is a channel.
func IsChannel(s string) bool { return strings.HasPrefix(s, "#") || strings.HasPrefix(s, "&") }

func sortBySpoke(nicks []string, at func(string) time.Time) {
	sort.SliceStable(nicks, func(i, j int) bool { return at(nicks[i]).After(at(nicks[j])) })
}
