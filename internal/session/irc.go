package session

import (
	"strings"
	"time"
	"unicode"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// handleIRC folds one server event into the network. Caller holds the lock.
func (n *Network) handleIRC(gen int, e irc.Event) {
	switch {
	case e.Err != nil:
		n.lost(gen, e.Err)
		return
	case e.Status != "":
		target := "Server"
		if e.StatusPeer != "" {
			for _, b := range n.State.Buffers {
				if n.State.Roster.Same(b.Name, e.StatusPeer) {
					target = b.Name
				}
			}
		}
		n.State.Buffer(target).Append(e.Status)
	}
	if e.History != nil {
		n.historyBatch(e.History)
	}
	m := e.Message
	if m.Command == "" {
		return
	}
	if m.Command == "CHATHISTORY" && len(m.Params) >= 2 && m.Params[0] == "TARGETS" {
		// A conversation with lines we have not seen, such as a private
		// message the bouncer took while we were away.
		if target := m.Params[1]; !n.Closed.Has(n.State.Roster, target) {
			n.applySavedRead(n.State.Buffer(target))
			n.RequestHistory(target, false)
		}
		return
	}
	if n.playbackDone(m) {
		return
	}
	n.Masks.Accept(n.State.Roster, m)
	if n.listMessage(m) {
		return
	}
	if n.bouncerMessage(m) || n.presenceMessage(m) || n.typingMessage(m) {
		return
	}
	if m.Command == "MARKREAD" || m.Command == "READ" {
		n.remoteRead(m)
		return
	}
	roster := n.State.Roster
	chat := m.Command == "PRIVMSG" || m.Command == "NOTICE"
	own := roster.Same(m.Nick(), n.State.Nick)
	if chat {
		n.sawServerTime(m)
		// Without the batch capability a replay arrives as ordinary lines.
		if n.play.Pending() && len(m.Params) > 1 {
			target := m.Params[0]
			if roster.Same(target, n.State.Nick) {
				target = m.Nick()
			}
			if m.HasServerTime() && !n.Closed.Has(roster, target) && n.play.Duplicate(n.State, target, m) {
				return
			}
		}
	}
	if chat && !own && len(n.m.Prefs.IgnoreRules) > 0 && core.Ignored(roster, n.m.Prefs.IgnoreRules, m.Prefix) {
		return
	}
	if chat && len(m.Params) > 1 {
		n.LastSpoke[roster.Fold(m.Nick())] = time.Now()
		if roster.Same(m.Params[0], n.State.Nick) {
			n.Reopen(m.Nick())
		}
	}
	if n.Closed.Swallows(roster, n.State.Nick, m) {
		roster.Apply(m, n.State.Nick)
		return
	}
	if n.m.Prefs.QuietEvents && !own && n.quietEvent(m) {
		roster.Apply(m, n.State.Nick)
		return
	}
	switch m.Command {
	case "353", "366", "332", "331", "333":
		// Membership and topic replies feed the nicklist and the header only.
		roster.Apply(m, n.State.Nick)
		if target, topic, ok := core.TopicChange(m); ok {
			n.State.Buffer(target).Topic = topic
		}
		return
	}
	n.State.Apply(m)
	if chat && len(m.Params) > 0 {
		target := m.Params[0]
		if roster.Same(target, n.State.Nick) {
			target = m.Nick()
		}
		n.applySavedRead(n.State.Buffer(target))
		if n.m.isViewed(n, target) {
			n.MarkRead(target)
		}
	}
	switch m.Command {
	case "001":
		n.registered(gen)
	case "NICK":
		if own && len(m.Params) > 0 {
			n.Status = "Connected as " + n.State.Nick
		}
	case "305", "306":
		n.Away = m.Command == "306"
	case "JOIN":
		if own && len(m.Params) > 0 {
			ch := m.Params[0]
			n.Reopen(ch)
			n.RequestHistory(ch, false)
			if n.m.OnOwnJoin != nil {
				n.m.OnOwnJoin(n, ch)
			}
		}
	}
}

// registered runs once the server accepts us.
func (n *Network) registered(gen int) {
	retried := n.Retry.Attempts > 0
	n.Ready, n.askCert = true, false
	n.Diag.Connected(n.IRC)
	n.emit("connect")
	n.Retry.Reset()
	if p := n.Profile; n.IRC != nil && p.Bouncer == "" && p.NetworkID == "" &&
		(n.IRC.HasCapability("soju.im/bouncer-networks") || n.IRC.HasCapability("draft/bouncer-networks")) {
		n.detected = "soju"
	}
	n.Status = "Connected as " + n.State.Nick
	n.finishRecovery(n.Gen)
	if retried {
		n.Notice("Server", "Reconnected to "+n.Label())
	} else {
		n.Notice("Server", "Connected to "+n.Label())
	}
	for _, b := range n.State.Buffers {
		n.applySavedRead(b)
		if !IsChannel(b.Name) && b.Name != "Server" {
			n.monitor(b.Name, true)
		}
		// A reconnect must resend the acknowledged read boundary.
		n.syncRead(b)
	}
	if n.control() {
		if n.BouncerKind() == "znc" {
			n.discoverZNC()
		} else {
			n.discoverSoju()
		}
		return
	}
	n.requestMissed(gen)
	n.autojoin(gen)
}

// requestMissed asks for what was said while we were away: the list of
// conversations with chathistory, or a replay from ZNC's playback module.
func (n *Network) requestMissed(gen int) {
	c := n.IRC
	if c == nil {
		return
	}
	if !c.HasHistory() {
		if c.HasCapability("znc.in/playback") {
			n.requestPlayback(c)
		}
		return
	}
	go func() {
		if err := c.HistoryTargets(); err != nil {
			n.m.Update(func() {
				if n.Gen == gen {
					n.Notice("Server", "History: "+err.Error())
				}
			})
		}
	}()
}

// autojoin joins the profile's channels plus the ones open from last time, one
// every 600ms to stay polite.
func (n *Network) autojoin(gen int) {
	client := n.Client
	channels := append([]string(nil), n.Profile.Channels...)
	for _, b := range n.State.Buffers {
		if IsChannel(b.Name) {
			found := false
			for _, c := range channels {
				found = found || n.State.Roster.Same(c, b.Name)
			}
			if !found && !n.Hidden[n.Fold(b.Name)] {
				channels = append(channels, b.Name)
			}
		}
	}
	var todo []string
	for _, ch := range channels {
		if !n.Closed.Has(n.State.Roster, ch) {
			todo = append(todo, ch)
		}
	}
	if client == nil || len(todo) == 0 {
		return
	}
	keys := map[string]string{}
	for _, ch := range todo {
		keys[ch] = n.joinKey[n.Fold(ch)]
	}
	go func() {
		for i, ch := range todo {
			if i > 0 {
				time.Sleep(600 * time.Millisecond)
			}
			stop := false
			n.m.Update(func() { stop = n.Gen != gen })
			if stop {
				return
			}
			if err := client.JoinKey(ch, keys[ch]); err != nil {
				n.m.Update(func() { n.Notice("Server", err.Error()) })
				return
			}
		}
	}()
}

// presenceMessage turns MONITOR replies into lines in the private chat.
func (n *Network) presenceMessage(m irc.Message) bool {
	if m.Command != "730" && m.Command != "731" {
		return false
	}
	if len(m.Params) < 2 {
		return true
	}
	state := "offline"
	if m.Command == "730" {
		state = "online"
	}
	for _, mask := range strings.Split(m.Params[1], ",") {
		nick, _, _ := strings.Cut(mask, "!")
		for _, b := range n.State.Buffers {
			if b.Name != "Server" && !IsChannel(b.Name) && n.State.Roster.Same(b.Name, nick) {
				b.Add(core.Entry{Text: nick + " is " + state, At: time.Now()})
			}
		}
	}
	return true
}

// typingMessage keeps the typing tracker current. It reports true for a typing
// notification, which is never a chat line.
func (n *Network) typingMessage(m irc.Message) bool {
	roster := n.State.Roster
	switch m.Command {
	case "TAGMSG":
		target, nick, state, ok := irc.TypingOf(m)
		if !ok {
			return false
		}
		if roster.Same(nick, n.State.Nick) || !n.m.Prefs.ShowTyping {
			return true
		}
		if roster.Same(target, n.State.Nick) {
			target = nick
		}
		n.Typing.Set(target, nick, state, time.Now())
		n.typingSchedule()
		return true
	case "PRIVMSG", "NOTICE":
		if len(m.Params) > 0 {
			target := m.Params[0]
			if roster.Same(target, n.State.Nick) {
				target = m.Nick()
			}
			n.Typing.Clear(target, m.Nick())
		}
	case "PART":
		if len(m.Params) > 0 {
			n.Typing.Clear(m.Params[0], m.Nick())
		}
	case "QUIT", "NICK":
		n.Typing.ClearNick(m.Nick())
	}
	return false
}

// TypingLine says who is typing in a buffer, or "".
func (n *Network) TypingLine(buffer string, now time.Time) string {
	if !n.m.Prefs.ShowTyping {
		return ""
	}
	// A relay host sends a finished sentence.
	if n.Guest() {
		if chat := n.chatFor(buffer); chat != nil && n.Ready {
			return strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return -1
				}
				return r
			}, guestClean(chat.last.Typing, maxGuestName))
		}
		return ""
	}
	return core.TypingText(n.Typing.Who(buffer, now))
}

// typingSchedule keeps a one-second clock running while something waits to
// expire or send, so an idle client runs no timer.
func (n *Network) typingSchedule() {
	if n.tick {
		return
	}
	n.tick = true
	gen := n.Gen
	n.m.After(time.Second, func() {
		n.tick = false
		if n.Gen != gen {
			return
		}
		n.emitTyping(n.sender.Idle(time.Now()))
		if n.sender.Pending() || n.Typing.Any(n.m.viewingBuffer, time.Now()) {
			n.typingSchedule()
		}
	})
}

// TypingInput is called when the composer text changes in a buffer.
func (n *Network) TypingInput(buffer, text string) {
	if !n.m.Prefs.SendTyping || n.Client == nil || !n.Ready || !n.Client.TypingSupported() || buffer == "" || buffer == "Server" {
		n.emitTyping(n.sender.Stop())
		return
	}
	n.emitTyping(n.sender.Input(buffer, text, time.Now()))
	n.typingSchedule()
}

// TypingStop ends our typing notification, for example when a line is sent.
func (n *Network) TypingStop() { n.emitTyping(n.sender.Stop()) }

func (n *Network) emitTyping(actions []core.TypingAction) {
	c := n.Client
	if c == nil || len(actions) == 0 {
		return
	}
	// Best effort: a failed typing notification is not worth interrupting anyone.
	go func() {
		for _, a := range actions {
			if c.Typing(a.Buffer, a.State) != nil {
				return
			}
		}
	}()
}

// SetAway marks us away with a reason, or back with an empty one.
func (n *Network) SetAway(reason string) error {
	if n.IRC == nil || !n.Ready {
		return errNotConnected
	}
	c := n.IRC
	go func() { _ = c.Away(reason) }()
	return nil
}

// quietEvent reports whether a membership line should be dropped under
// Prefs.QuietEvents: someone joining, leaving or renaming who has not spoken
// lately.
func (n *Network) quietEvent(m irc.Message) bool {
	switch m.Command {
	case "JOIN", "PART", "QUIT", "NICK":
	default:
		return false
	}
	at, ok := n.LastSpoke[n.Fold(m.Nick())]
	return !ok || time.Since(at) > QuietWindow
}
