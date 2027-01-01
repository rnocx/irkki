package tui

import (
	"errors"
	"fmt"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
	"slices"
	"strings"
	"time"
)

func (a *app) pauseChildren(parent *network) {
	if parent.profile.ID == "" {
		return
	}
	for _, child := range a.networks {
		if child.profile.ParentID != parent.profile.ID {
			continue
		}
		child.diagnostics.End(child.irc, nil)
		child.generation++
		if child.cancel != nil {
			child.cancel()
		}
		if child.irc != nil {
			child.irc.Close()
		}
		child.irc = nil
		child.status = "waiting for bouncer"
		if a.classic() {
			child.recovery.Begin(time.Now())
		}
		a.suspendConnectionBuffers(child)
	}
}
func (a *app) lost(n *network, generation int, err error) {
	if n.generation != generation || a.ctx.Err() != nil || n.ctx == nil || n.ctx.Err() != nil {
		return
	}
	// Invalidate queued events immediately; repeated failures from the same
	// session must not schedule multiple retries or apply stale messages.
	n.diagnostics.End(n.irc, err)
	n.generation++
	if n.irc != nil {
		n.irc.Close()
	}
	if n.relay != nil {
		a.restoreFSet(n)
		n.relay.Close()
	}
	n.irc = nil
	n.relay = nil
	n.pending = nil
	n.connectionError = err.Error()
	if a.classic() {
		n.recovery.Begin(time.Now())
	}
	a.suspendConnectionBuffers(n)
	a.pauseChildren(n)
	// Other errors can name local addresses or proxies. Only the server's own
	// closing message is shared with relay guests.
	n.state.Buffer("Server").Add(core.Entry{Text: "Connection lost: " + err.Error(), Unread: true,
		Upstream: strings.HasPrefix(err.Error(), "server closed the connection")})
	n.status = "disconnected"
	asked := n.askCert
	n.askCert = false
	a.certificateFailed(n, err, asked)
	a.emit("disconnect", map[string]any{"network": n.profile.Name})
	oversized := n.profile.Backend == "irkki" && errors.Is(err, relayapi.ErrSnapshotTooLarge)
	decision, delay := n.retry.Next(err, n.profile.Reconnect && !oversized)
	if oversized {
		n.status = "reconnect stopped"
	}
	if decision == core.ReconnectDenied {
		n.status = "authentication failed · reconnect stopped"
		if n.profile.Backend == "irkki" {
			n.status = "reconnect stopped"
		}
	}
	core.Debugf("reconnect: network=%q err=%q enabled=%t decision=%d delay=%s attempts=%d", n.profile.Name, err, n.profile.Reconnect, decision, delay, n.retry.Attempts)
	if decision != core.ReconnectRetry {
		if errors.Is(err, relayapi.ErrPassword) {
			command := "/remote add " + n.displayName() + " " + clean(n.profile.Address)
			if _, e := relayapi.Endpoint(n.profile.Address, false); e != nil {
				command += " -allow-plain"
			}
			a.message(n.displayName() + " refused the relay password · " + command + " to enter it again, autoconnect turns off")
		} else {
			a.message(err.Error())
		}
		a.render()
		return
	}
	a.scheduleRetry(n, delay)
}

func (a *app) scheduleRetry(n *network, delay time.Duration) {
	generation := n.generation
	n.recovery.RetryPaused = false
	a.emit("reconnecting", map[string]any{"network": n.profile.Name, "attempt": n.retry.Attempts, "delay": delay.Seconds()})
	n.diagnostics.Retry(delay)
	n.status = fmt.Sprintf("retry in %s", delay)
	n.recovery.RetryAt = time.Now().Add(delay)
	a.retryWatch.Store(true)
	ctx := n.ctx
	time.AfterFunc(delay, func() {
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			if n.generation != generation || ctx.Err() != nil {
				core.Debugf("reconnect: network=%q timer dropped (stale generation or cancelled)", n.profile.Name)
				return
			}
			core.Debugf("reconnect: network=%q dialing again", n.profile.Name)
			a.connectNetwork(n.profile, n.secret, "", false)
		})
	})
	if n.profile.Backend == "irkki" {
		a.message(n.profile.Name + " · " + remoteStatus(n, true))
	} else {
		a.message(n.profile.Name + ": " + n.status)
	}
	a.render()
}
func (a *app) ircMessage(n *network, m irc.Message) {
	for _, view := range []*webView{a.web, a.nativeView} {
		if view.hasLookups() {
			view.whoisIRC(n, m)
		}
	}
	a.emitMembership(n, m)
	switch m.Command {
	case "AWAY":
		a.emit("away_changed", map[string]any{"network": n.profile.Name, "nick": m.Nick(), "away": len(m.Params) > 0 && m.Params[0] != ""})
	case "305", "306":
		n.away = m.Command == "306"
		a.emit("away_changed", map[string]any{"network": n.profile.Name, "nick": n.state.Nick, "away": m.Command == "306"})
	}
	if a.typingMessage(n, m) {
		return
	}
	if m.Command == "MARKREAD" || m.Command == "READ" {
		if len(m.Params) > 1 && !n.closed.Has(n.state.Roster, m.Params[0]) {
			raw := strings.TrimPrefix(m.Params[1], "timestamp=")
			if at, e := time.Parse(time.RFC3339Nano, raw); e == nil {
				b := n.state.Buffer(m.Params[0])
				// The server echoes our own marker. One that doesn't move the
				// position must not clear a later line with the same timestamp.
				if at.After(b.ReadAt) {
					b.MarkRead(at)
				}
				a.saveRead(n, b)
			}
		}
		return
	}
	if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(a.visual.IgnoreRules) > 0 && !n.state.Roster.Same(m.Nick(), n.state.Nick) && core.Ignored(n.state.Roster, a.visual.IgnoreRules, m.Prefix) {
		return
	}
	if n.closed.Swallows(n.state.Roster, n.state.Nick, m) {
		n.state.Roster.Apply(m, n.state.Nick)
		return
	}
	if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(m.Params) > 1 && n.state.Roster.Same(m.Nick(), n.state.Nick) {
		if a.reconcilePending(n, m) {
			return
		}
	}
	if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(m.Params) > 0 && n.state.Roster.Same(m.Params[0], n.state.Nick) {
		a.reopenClosedBuffer(n, m.Nick())
	}
	n.state.Apply(m)
	a.answerTopicQuery(n, m)
	for _, b := range n.state.Buffers {
		if at := n.profile.ReadMarkers[n.state.Roster.Fold(b.Name)]; at.After(b.ReadAt) {
			b.MarkRead(at)
		}
	}
	if m.Command == "001" {
		retried := n.retry.Attempts > 0 || n.recovery.Active
		n.retry.Reset()
		n.status = "connected"
		n.askCert = false
		n.diagnostics.Connected(n.irc)
		n.connectionError = ""
		a.announceConnected(n)
		a.restoreConnectionBuffers(n)
		// Reconnect must resend the acknowledged read boundary even when the
		// user is scrolled back and no transcript frame is painted yet.
		for _, b := range n.state.Buffers {
			a.syncRead(n, b)
		}
		a.emit("connect", map[string]any{"network": n.profile.Name})
		if retried {
			a.emit("reconnected", map[string]any{"network": n.profile.Name})
		}
		if n.irc != nil && (n.profile.Bouncer == "" || n.profile.NetworkID != "") {
			channels := append([]string(nil), n.profile.Channels...)
			for _, b := range n.state.Buffers {
				if strings.HasPrefix(b.Name, "#") {
					found := false
					for _, c := range channels {
						if n.state.Roster.Same(c, b.Name) {
							found = true
						}
					}
					if !found {
						channels = append(channels, b.Name)
					}
				}
			}
			client := n.irc
			for _, channel := range channels {
				if n.closed.Has(n.state.Roster, channel) {
					continue
				}
				go client.JoinKey(channel, n.joinKey(channel))
			}
		}
	}
	if m.Command == "JOIN" && len(m.Params) > 0 && n.state.Roster.Same(m.Nick(), n.state.Nick) {
		a.requestHistory(n, m.Params[0], false)
	}
}

func (a *app) reconcilePending(n *network, m irc.Message) bool {
	target := m.Params[0]
	if n.state.Roster.Same(target, n.state.Nick) {
		target = m.Nick()
	}
	action := strings.HasPrefix(m.Params[1], "\x01ACTION ")
	text := m.Params[1]
	if action {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "\x01ACTION "), "\x01")
	}
	key := n.state.Roster.Fold(target)
	queue := n.pending[key]
	for i, p := range queue {
		if !echoMatches(p.text, text) || p.action != action {
			continue
		}
		n.pending[key] = append(queue[:i], queue[i+1:]...)
		at := m.Time(time.Now())
		if at.IsZero() {
			at = time.Now()
		}
		line := "<" + m.Nick() + "> " + text
		if action {
			line = "* " + m.Nick() + " " + text
		}
		id := m.Tags["msgid"]
		if id == "" && m.HasServerTime() {
			id = at.UTC().Format(time.RFC3339Nano) + ":" + m.Prefix + ":" + strings.Join(m.Params, "|")
		}
		n.state.Buffer(target).Replace(p.lineID, core.Entry{ID: id, Text: line, At: at, Live: true, Lock: otr.ParseLock(m.Tags[otr.LockTag])})
		return true
	}
	return false
}

func echoMatches(sent, echo string) bool { return irc.EchoMatches(sent, echo) }

func (a *app) queuePending(n *network, target, text string, action bool) string {
	if n.pending == nil {
		n.pending = map[string][]pendingEcho{}
	}
	n.pendingSeq++
	id := fmt.Sprintf("pending:%d", n.pendingSeq)
	n.pending[n.state.Roster.Fold(target)] = append(n.pending[n.state.Roster.Fold(target)], pendingEcho{target: target, text: text, action: action, created: time.Now(), lineID: id})
	created := n.pending[n.state.Roster.Fold(target)][len(n.pending[n.state.Roster.Fold(target)])-1].created
	gen := n.generation
	time.AfterFunc(10*time.Second, func() {
		a.post(func() {
			if n.generation == gen {
				a.expirePending(n, target, text, action, created)
			}
		})
	})
	return id
}

func (a *app) expirePending(n *network, target, text string, action bool, created time.Time) {
	key := n.state.Roster.Fold(target)
	queue := n.pending[key]
	for i, p := range queue {
		if p.text != text || p.action != action || !p.created.Equal(created) {
			continue
		}
		n.pending[key] = append(queue[:i], queue[i+1:]...)
		b := n.state.Buffer(target)
		for j := range b.Entries {
			if b.Entries[j].ID == p.lineID {
				e := b.Entries[j]
				e.Text += " [timed out]"
				b.Replace(p.lineID, e)
				return
			}
		}
		return
	}
}

// confirmPending settles a sent line on a server that will not echo it: there
// is nothing to wait for. The line keeps its "pending:" id, which lets a later
// replay of it be recognized.
func (a *app) confirmPending(n *network, target, text string, action bool) {
	key := n.state.Roster.Fold(target)
	queue := n.pending[key]
	for i, p := range queue {
		if p.text == text && p.action == action {
			n.pending[key] = append(queue[:i], queue[i+1:]...)
			return
		}
	}
}

func (a *app) failPending(n *network, target, text string, action bool) {
	key := n.state.Roster.Fold(target)
	queue := n.pending[key]
	for i, p := range queue {
		if p.text != text || p.action != action {
			continue
		}
		n.pending[key] = append(queue[:i], queue[i+1:]...)
		b := n.state.Buffer(target)
		for j := range b.Entries {
			if b.Entries[j].ID == p.lineID {
				e := b.Entries[j]
				e.Text += " [failed]"
				e.Lock = otr.LockNone // it never went out encrypted
				b.Replace(p.lineID, e)
				return
			}
		}
		return
	}
}
func (a *app) older() {
	if a.selected.n == nil {
		return
	}
	v := a.view(a.selected)
	v.Row, v.Column = a.chat.GetScrollOffset()
	v.Hold = true
	a.requestHistory(a.selected.n, a.selected.name, true)
}
func (a *app) requestHistory(n *network, target string, before bool) {
	if n.closed.Has(n.state.Roster, target) {
		return
	}
	if n.relay == nil && n.irc != nil && !n.irc.HasHistory() && !before {
		return
	}
	if n.historyPending == nil {
		n.historyPending = map[string]bool{}
	}
	key := n.state.Roster.Fold(target)
	if id := n.remote[target]; n.windows.Deferred(id) || n.loadingUnread[id] != nil {
		return
	}
	if n.historyPending[key] {
		a.message("History request already pending")
		return
	}
	b := n.state.Buffer(target)
	if t := n.recovery.Targets[key]; len(b.Entries) >= 1000 && (before || t == nil || !t.Waiting) {
		a.message("History limit reached (1000 lines)")
		return
	}
	if n.profile.Backend == "irkki" {
		a.loadRemotePage(n, b, key)
		return
	}
	gen := n.generation
	n.historyPending[key] = true
	finish := func(err error) {
		a.post(func() {
			if gen != n.generation {
				return
			}
			if err != nil {
				delete(n.historyPending, key)
				a.historyUnavailable(n, key)
				a.message(err.Error())
			}
		})
	}
	time.AfterFunc(15*time.Second, func() {
		a.post(func() {
			if gen == n.generation && n.historyPending[key] {
				a.historyUnavailable(n, key)
				delete(n.historyPending, key)
			}
		})
	})
	if n.relay != nil {
		client := n.relay
		id, ok := n.remote[target]
		if !ok {
			delete(n.historyPending, key)
			a.message("Select a relay buffer")
			return
		}
		count := min(1000, len(b.Entries)+100)
		go func() {
			response, err := relay.FetchPart(client, id, count)
			a.post(func() {
				if gen != n.generation {
					return
				}
				delete(n.historyPending, key)
				if err != nil {
					a.message(err.Error())
					return
				}
				anchor := ""
				if len(b.Entries) > 0 {
					anchor = entryKey(b.Entries[0])
				}
				if response.Type == "lines" {
					if n.remote[target] != id {
						return
					}
					part, err := relay.MergePart(response, n.metadata[target])
					if err != nil {
						a.message(err.Error())
						return
					}
					a.relayBuffer(n, part)
				} else {
					a.relayEvent(n, response)
				}
				if a.selected.n == n && a.selected.name == target {
					v := a.view(a.selected)
					if v.Hold {
						v.Row += a.historyShift(b, anchor)
						a.rendered = selection{}
					}
				}
				a.render()
			})
		}()
		return
	}
	if n.irc == nil {
		delete(n.historyPending, key)
		a.message("Not connected")
		return
	}
	client := n.irc
	mode, reference := "LATEST", "*"
	if before && len(b.Entries) > 0 {
		mode = "BEFORE"
		e := b.Entries[0]
		var err error
		reference, err = client.HistoryReference(e.ID, e.At)
		if err != nil {
			delete(n.historyPending, key)
			a.message(err.Error())
			return
		}
	}
	go func() { finish(client.History(target, mode, reference, 100)) }()
}
func (a *app) historyBatch(n *network, batch *irc.HistoryBatch) {
	if batch.Target != "" {
		defer func() {
			if t := n.recovery.Targets[n.state.Roster.Fold(batch.Target)]; t != nil && t.Waiting {
				t.Waiting = false
			}
		}()
		delete(n.historyPending, n.state.Roster.Fold(batch.Target))
	}
	// Playback batches can span channels and private chats. Route and check
	// each conversation independently before creating any local buffer.
	grouped := map[string][]irc.Message{}
	for _, m := range batch.Messages {
		if (m.Command != "PRIVMSG" && m.Command != "NOTICE") || len(m.Params) < 2 {
			continue
		}
		target := m.Params[0]
		if n.state.Roster.Same(target, n.state.Nick) {
			target = m.Nick()
		}
		if batch.Target != "" {
			target = batch.Target
			m.Params = append([]string(nil), m.Params...)
			m.Params[0] = target
		}
		if target == "" || n.closed.Has(n.state.Roster, target) {
			continue
		}
		if batch.Kind == "znc.in/playback" && n.play.Saw(m) {
			a.playbackMoved(n)
		}
		grouped[target] = append(grouped[target], m)
	}
	for target, messages := range grouped {
		delete(n.historyPending, n.state.Roster.Fold(target))
		b := n.state.Buffer(target)
		anchor := ""
		if len(b.Entries) > 0 {
			anchor = entryKey(b.Entries[0])
		}
		t := n.recovery.Targets[n.state.Roster.Fold(target)]
		var prior []core.Entry
		if t != nil && t.Waiting {
			prior = append(prior, b.Entries...)
		}
		playback := batch.Kind == "znc.in/playback"
		// Playback holds what was said while we were away, so lines past the
		// read position are unread. A replay raises no desktop notifications.
		missed := false
		if playback {
			if at := n.profile.ReadMarkers[n.state.Roster.Fold(target)]; at.After(b.ReadAt) {
				b.MarkRead(at)
			}
			missed = !b.ReadAt.IsZero()
		}
		alert := n.state.OnAlert
		n.state.OnAlert = nil
		for _, m := range messages {
			if !n.play.Duplicate(n.state, target, m) {
				n.state.PlaybackMessage(m, missed)
			}
		}
		n.state.OnAlert = alert
		if t != nil && t.Waiting {
			t.Finish(prior, b.Entries, !playback && len(messages) >= 100)
			n.diagnostics.Restored(t.Count)
			a.chatCache = nil
		}
		a.emit("history_restored", map[string]any{"network": n.profile.Name, "buffer": target, "count": len(messages)})
		if a.selected.n == n && n.state.Roster.Same(a.selected.name, target) {
			v := a.view(a.selected)
			if v.Hold {
				v.Row += a.historyShift(b, anchor)
				a.rendered = selection{}
			}
		}
	}
}

func relayEntry(line relay.Line, live bool, nick string) core.Entry {
	return relayEntryWithHighlights(line, live, nick, nil)
}

func relayEntryWithHighlights(line relay.Line, live bool, nick string, words []string) core.Entry {
	at, err := time.Parse(time.RFC3339Nano, line.Date)
	if err != nil {
		at = time.Now()
	}
	// With colors=ansi the relay colors the prefix (\x1b[95m...) and may add a
	// nick mode character (@, +), so compare and classify the plain nick.
	prefix := strings.TrimSpace(appearance.Plain(line.Prefix))
	own := strings.EqualFold(strings.TrimLeft(prefix, "~&@%+"), nick)
	for _, tag := range line.Tags {
		if tag == "self_msg" {
			own = true
		}
	}
	if core.DebugOn() {
		core.Debugf("relayEntry id=%s author=%q comparedWith=%q own=%t tags=%v highlight=%t live=%t", line.ID, line.Prefix, nick, own, line.Tags, line.Highlight, live)
	}
	text := line.Prefix + " " + line.Message
	if prefix != "*" && prefix != "--" && prefix != "-->" && prefix != "<--" {
		for _, tag := range line.Tags {
			if who, ok := strings.CutPrefix(tag, "nick_"); ok && who != "" {
				text = "<" + who + "> " + line.Message
				break
			}
		}
	}
	motd := slices.Contains(line.Tags, "irc_372")
	if motd {
		text = line.Message
	}
	kind := core.KindFromTags(line.Tags)
	// The relay flags mentions itself (highlight, notify_highlight); fall back to
	// our own word match for chat lines in case it did not.
	highlight := line.Highlight
	chat := false
	for _, tag := range line.Tags {
		switch tag {
		case "notify_highlight":
			highlight = true
		case "irc_privmsg", "irc_action", "irc_notice":
			chat = true
		}
	}
	if chat && !own && nick != "" && core.Mention(appearance.Plain(line.Message), nick) {
		highlight = true
	}
	if chat && !own {
		for _, word := range words {
			if core.ContainsWord(line.Message, strings.TrimSpace(word)) {
				highlight = true
				break
			}
		}
	}
	highlight = highlight && !own && kind == core.EventNone
	// A line in our own name is ours even without self_msg.
	author := ""
	for _, tag := range line.Tags {
		if who, ok := strings.CutPrefix(tag, "nick_"); ok && !own && !strings.EqualFold(who, nick) {
			author = who
		} else if ok {
			author = ""
		}
	}
	upstream, personal := core.RelayUpstream(line.Tags, line.Prefix, line.Message)
	mine := own || slices.ContainsFunc(line.Tags, func(tag string) bool { return nick != "" && strings.EqualFold(tag, "nick_"+nick) })
	upstream = upstream && !mine
	return core.Entry{ID: "relay:" + line.ID.String(), Text: text, MOTD: motd, At: at, Unread: live && !own && kind == core.EventNone, Highlight: highlight, Kind: kind, Live: live, Upstream: upstream, Personal: personal, Author: author}
}

func (a *app) historyShift(b *core.Buffer, anchor string) int {
	if anchor == "" {
		return 0
	}
	_, _, width, _ := a.chat.GetInnerRect()
	if width < 1 {
		width = 80
	}
	a.nickCtx = a.selected
	a.prepareRows(b.Entries, a.chat)
	rows := 0
	for _, e := range b.Entries {
		if entryKey(e) == anchor {
			return rows
		}
		rows += max(1, len(tview.WordWrap(a.entryText(e), width)))
	}
	return 0
}

// rememberJoinKeys notes the keys a /join used, matched to its channels by
// position, so a reconnect can rejoin them. They live in memory only.
func (a *app) rememberJoinKeys(n *network, channels, keys string) {
	if n.joinKeys == nil {
		n.joinKeys = map[string]string{}
	}
	ks := strings.Split(keys, ",")
	for i, ch := range strings.Split(channels, ",") {
		if i < len(ks) && ks[i] != "" {
			n.joinKeys[n.state.Roster.Fold(ch)] = ks[i]
		}
	}
}

// joinKey is the key remembered for channel, or "".
func (n *network) joinKey(channel string) string {
	return n.joinKeys[n.state.Roster.Fold(channel)]
}
