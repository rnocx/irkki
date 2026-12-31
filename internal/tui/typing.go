package tui

import (
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func (n *network) typingTracker() *core.Typing {
	if n.typing == nil {
		n.typing = core.NewTyping(n.state.Roster.Fold)
	}
	return n.typing
}

// typingMessage keeps the typing tracker current. It returns true for a typing
// notification, which is never a chat line; every other message passes through
// after the tracker has noted who just spoke or left.
func (a *app) typingMessage(n *network, m irc.Message) bool {
	roster := n.state.Roster
	switch m.Command {
	case "TAGMSG":
		target, nick, state, ok := irc.TypingOf(m)
		if !ok {
			return false
		}
		if roster.Same(nick, n.state.Nick) || !a.visual.ShowTyping {
			return true
		}
		if roster.Same(target, n.state.Nick) {
			target = nick
		}
		n.typingTracker().Set(target, nick, state, time.Now())
		a.refreshTyping()
	case "PRIVMSG", "NOTICE":
		if n.typing != nil && len(m.Params) > 0 {
			target := m.Params[0]
			if roster.Same(target, n.state.Nick) {
				target = m.Nick()
			}
			n.typing.Clear(target, m.Nick())
			a.refreshTyping()
		}
	case "PART":
		if n.typing != nil && len(m.Params) > 0 {
			n.typing.Clear(m.Params[0], m.Nick())
			a.refreshTyping()
		}
	case "QUIT":
		if n.typing != nil {
			n.typing.ClearNick(m.Nick())
			a.refreshTyping()
		}
	case "NICK":
		if n.typing != nil {
			n.typing.ClearNick(m.Nick())
			a.refreshTyping()
		}
	}
	return false
}

// typingLine is what to show for the selected buffer.
func (a *app) typingLine(now time.Time) string {
	n := a.selected.n
	if n != nil && n.profile.Backend == "irkki" && a.visual.ShowTyping {
		return n.remoteTyping[a.selected.name]
	}
	if n == nil || n.typing == nil || !a.visual.ShowTyping {
		return ""
	}
	return core.TypingText(n.typing.Who(a.selected.name, now))
}

// messageHold is how long a status message keeps the bar before a typing
// indicator may take it over, so errors and confirmations are never hidden.
const messageHold = 4 * time.Second

// refreshTyping shows who is typing in the status bar and puts the previous
// text back when they stop. The chat area keeps all its rows.
func (a *app) refreshTyping() {
	now := time.Now()
	line := a.typingLine(now)
	switch {
	case line != "" && (a.typingShown || now.Sub(a.statusAt) >= messageHold):
		a.status.SetText(line)
		a.typingShown = true
	case line == "" && a.typingShown:
		a.status.SetText(a.statusLine())
		a.typingShown = false
	}
	if (a.web != nil || a.nativeView != nil) && !a.posting {
		a.publishWebView()
	}
	a.typingWatch.Store(line != "" || a.typingPending() || a.web != nil && a.web.typing || a.nativeView != nil && a.nativeView.typing)
}

func (a *app) typingPending() bool { return a.typingSender.Pending() }

// typingTicker expires stale notifications and turns a typing pause into a
// "paused" notification. It only wakes the UI when there is something to do.
func (a *app) typingTicker() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
			if a.retryWatch.Load() {
				a.post(func() { a.refreshConnectionBanner() })
			}
			if !a.typingWatch.Load() {
				continue
			}
			a.post(func() {
				a.sendTyping(a.typingNet, a.typingSender.Idle(time.Now()))
				a.refreshTyping()
			})
		}
	}
}

// typingBuffer is the target for our own notifications, or "" when the selected
// buffer can't receive them.
func (a *app) typingBuffer() string {
	n := a.selected.n
	if !a.visual.SendTyping || n == nil || n.status != "connected" {
		return ""
	}
	name := a.selected.name
	if name == "" || name == "Server" || isVirtual(a.selected) {
		return ""
	}
	switch {
	case n.irc != nil && n.irc.TypingSupported():
		return name
	case n.relay != nil:
		if _, ok := n.relay.(relay.Typer); ok {
			if gate, ok := n.relay.(relay.TypingGate); ok && !gate.TypingAvailable() {
				return ""
			}
			if _, known := n.remote[name]; known {
				return name
			}
		}
	}
	return ""
}

// typingChanged runs when the composer text changes.
func (a *app) typingChanged() {
	if a.typingQuiet {
		return
	}
	if isHelp(a.selected) {
		a.render() // the composer filters the list
		return
	}
	if s := a.selected; s.n != nil && !isVirtual(s) && s.name != "Server" {
		if a.input.GetText() == "" {
			a.view(s).rebound = false
		}
		if s.n.recovery.Active {
			a.view(s).heldDraft = plainDraft(a.input.GetText())
		} else if a.input.GetText() == "" {
			a.view(s).heldDraft = false
		}
	}
	if a.typingNet != nil && a.typingNet != a.selected.n {
		a.sendTyping(a.typingNet, a.typingSender.Stop())
	}
	buffer := a.typingBuffer()
	if buffer == "" {
		a.sendTyping(a.typingNet, a.typingSender.Stop())
		return
	}
	a.typingNet = a.selected.n
	a.sendTyping(a.typingNet, a.typingSender.Input(buffer, a.input.GetText(), time.Now()))
	a.typingWatch.Store(true)
}

// typingStop ends our notification before the selection changes.
func (a *app) typingStop() {
	a.sendTyping(a.typingNet, a.typingSender.Stop())
}

func (a *app) sendTyping(n *network, actions []core.TypingAction) {
	if n == nil || len(actions) == 0 {
		return
	}
	gen := n.generation
	var send func(buffer, state string) error
	switch {
	case n.irc != nil:
		client := n.irc
		send = client.Typing
	case n.relay != nil:
		typer, ok := n.relay.(relay.Typer)
		if !ok {
			return
		}
		ids := map[string]relay.ID{}
		for _, act := range actions {
			if id, known := n.remote[act.Buffer]; known {
				ids[act.Buffer] = id
			}
		}
		send = func(buffer, state string) error {
			id, known := ids[buffer]
			if !known {
				return nil
			}
			return typer.Typing(id, state)
		}
	default:
		return
	}
	go func() {
		for _, act := range actions {
			if err := send(act.Buffer, act.State); err != nil {
				a.post(func() {
					if gen == n.generation {
						a.message(err.Error())
					}
				})
				return
			}
		}
	}()
}

// setTyping applies the two settings, ending any notification in flight when
// sending is turned off.
func (a *app) setTyping(show, send bool) {
	a.applyTyping(show, send)
	a.saveVisual()
}

// applyTyping is setTyping without the write to disk, for screens that save
// once when they close.
func (a *app) applyTyping(show, send bool) {
	if !send {
		a.typingStop()
	}
	a.visual.ShowTyping, a.visual.SendTyping = show, send
	a.refreshTyping()
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// typingCommand handles /typing [show|send] [on|off].
func (a *app) typingCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "/typing") {
		return false
	}
	show, send := a.visual.ShowTyping, a.visual.SendTyping
	if len(fields) == 1 {
		a.message("Typing: showing " + onOff(show) + ", sending " + onOff(send) + a.typingSupport())
		return true
	}
	arg := ""
	if len(fields) > 2 {
		arg = fields[2]
	}
	switch strings.ToLower(fields[1]) {
	case "show":
		v, ok := core.ParseToggle(arg, show)
		if !ok || len(fields) > 3 {
			break
		}
		a.setTyping(v, send)
		a.message("Typing: showing " + onOff(v) + ", sending " + onOff(send))
		return true
	case "send":
		v, ok := core.ParseToggle(arg, send)
		if !ok || len(fields) > 3 {
			break
		}
		a.setTyping(show, v)
		a.message("Typing: showing " + onOff(show) + ", sending " + onOff(v))
		return true
	}
	a.message("Usage: /typing [show|send] [on|off]")
	return true
}

// typingSupport says whether the selected connection can carry typing
// notifications, since a server that doesn't offer message-tags silently drops
// them.
func (a *app) typingSupport() string {
	n := a.selected.n
	switch {
	case n == nil:
		return ""
	case n.relay != nil:
		if _, ok := n.relay.(relay.Typer); ok {
			return " · this network: Injected typing on"
		}
		if n.profile.Backend == "irkki" {
			return " · this network: not supported over the Irkki relay yet"
		}
		return " · this network: not supported over WeeChat Relay yet"
	case n.irc == nil:
		return " · this network: not connected"
	case !n.irc.TypingSupported():
		return " · this network: message-tags was not negotiated, so nothing is sent or received (see /cap offered)"
	}
	return " · this network: message-tags on"
}
