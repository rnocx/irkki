package script

import "strings"

// BufferRef names a buffer on a network.
type BufferRef struct {
	Network string
	Name    string
}

// Member is one person in a channel, as scripts see them.
type Member struct {
	Nick   string
	Prefix string // highest status symbol, such as "@" or "+", empty for none
	Away   bool
}

// BufferInfo is what a script can read about one buffer without asking the
// window: the topic, the unread counts and, for a channel, who is in it.
type BufferInfo struct {
	Topic      string
	Unread     int
	Highlights int
	Members    []Member
}

// NetContext is a read-only snapshot of one network.
type NetContext struct {
	// OTR is a host-only handle; it is never converted into Lua data.
	OTR     OTRSession
	ID      string
	Name    string
	Nick    string
	Words   []string // extra highlight words
	Buffers []string
	// Flags holds the per-buffer settings that are on, by buffer name: "mute"
	// and "hide_events".
	Flags map[string]map[string]bool
	// Info is keyed by buffer name. A buffer with nothing to report may be
	// missing.
	Info      map[string]BufferInfo
	Away      bool
	Connected bool
}

// Context is the snapshot scripts read from. The host builds a fresh one on the
// UI goroutine whenever something changes and publishes it; script goroutines
// only read it, so they never touch UI state.
type Context struct {
	Selected BufferRef
	Networks []NetContext
	Ignores  []string // ignore rules in force, for irkki.ignores()
}

// Net finds a network by ID.
func (c *Context) Net(id string) *NetContext {
	if c == nil {
		return nil
	}
	for i := range c.Networks {
		if c.Networks[i].ID == id {
			return &c.Networks[i]
		}
	}
	return nil
}

// Current is the network of the selected buffer.
func (c *Context) Current() *NetContext {
	if c == nil {
		return nil
	}
	for i := range c.Networks {
		if strings.EqualFold(c.Networks[i].Name, c.Selected.Network) {
			return &c.Networks[i]
		}
	}
	return nil
}

// Host is what the engine needs from the frontend. Every method must return
// quickly and must not wait on the UI goroutine: a script holds its own lock
// while it calls these, and the UI goroutine may be waiting for that lock.
type Host interface {
	Context() *Context
	Send(network, name, text string, action bool)
	Print(text string)
	Notify(text string)
}

// Windower is what a frontend adds to give scripts read-only windows: a place
// in the buffer list that only the script writes to. Nothing typed in one is
// ever sent. A window is named by its script and title, so a script can reach
// only its own. Like Controller, methods return quickly.
type Windower interface {
	WindowOpen(script, title string)
	WindowPrint(script, title, text string)
	WindowClear(script, title string)
	WindowShow(script, title string)
	WindowClose(script, title string)
	// WindowsClosed drops every window of a script that was unloaded.
	WindowsClosed(script string)
}

// Controller is what a frontend adds so scripts can steer the client. A Host
// that does not implement it makes those calls fail with a clear message. The
// same rule applies: return quickly and never wait on the UI goroutine.
type Controller interface {
	// Switch shows an existing buffer.
	Switch(network, name string)
	// Ignore adds an ignore rule, or removes it when remove is set.
	Ignore(mask string, remove bool)
	// SetFlag turns a per-buffer setting ("mute" or "hide_events") on or off.
	SetFlag(network, name, flag string, on bool)
}

// Rooms is what a frontend adds so scripts can join and leave channels, open
// a conversation and set an away message. The same rules as Controller apply:
// return quickly, never wait on the UI goroutine, and reach the network through
// the code behind the matching slash commands so bouncers and relays keep
// working. Arguments are already checked when these are called.
type Rooms interface {
	Join(network, channel, key string)
	Part(network, channel, reason string)
	// Query opens a conversation with nick and shows it.
	Query(network, nick string)
	// Away sets an away message, or clears it when reason is empty.
	Away(network, reason string)
}

// OTRSession is the core encryption handle published in read-only snapshots.
// Require returns immediately. Control runs only on the host's output worker.
type OTRSession interface {
	OTRRequire(peer string)
	OTRControl(peer, operation, fingerprint string) ([]string, error)
}

// OTRController queues encryption controls without blocking a Lua handler.
type OTRController interface {
	OTR(network, name, operation, fingerprint string)
}

// OTRTarget returns a snapshot handle. It can safely be used off the UI thread.
func OTRTarget(c *Context, network string) OTRSession {
	if c != nil {
		for _, n := range c.Networks {
			if strings.EqualFold(n.Name, network) {
				return n.OTR
			}
		}
	}
	return nil
}
