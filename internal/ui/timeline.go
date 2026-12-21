package ui

import (
	"encoding/json"
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"sort"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
)

type historyRequest struct {
	before  bool
	started time.Time
}
type timelineState struct {
	readTimes    map[string]time.Time
	pending      map[string]historyRequest
	exhausted    map[string]bool
	initialized  map[string]bool
	readSequence map[string]int
	readSync     map[string]*core.ReadSync
	merging      bool
}

func (v *view) initTimeline() {
	if v.timeline.readTimes == nil {
		v.timeline.readTimes = map[string]time.Time{}
		_ = json.Unmarshal([]byte(v.app.Preferences().String("readMarkers."+v.profile.ID)), &v.timeline.readTimes)
		if v.timeline.readTimes == nil {
			v.timeline.readTimes = map[string]time.Time{}
		}
		// Positions saved by the terminal frontend count too; the later one wins.
		if shared, ok := v.sharedSettings(); ok {
			for key, at := range shared.Read {
				if at.After(v.timeline.readTimes[key]) {
					v.timeline.readTimes[key] = at
				}
			}
		}
	}
	if v.timeline.pending == nil {
		v.timeline.pending = map[string]historyRequest{}
	}
	if v.timeline.exhausted == nil {
		v.timeline.exhausted = map[string]bool{}
	}
	if v.timeline.initialized == nil {
		v.timeline.initialized = map[string]bool{}
	}
	if v.timeline.readSync == nil {
		v.timeline.readSync = map[string]*core.ReadSync{}
	}
	if v.timeline.readSequence == nil {
		v.timeline.readSequence = map[string]int{}
	}
}
func (v *view) saveReadTimes() {
	if v.profile.ID != "" {
		data, _ := json.Marshal(v.timeline.readTimes)
		v.app.Preferences().SetString("readMarkers."+v.profile.ID, string(data))
		v.queueSharedSettings()
	}
}

// queueSharedSettings coalesces read-marker writes to the shared profile file.
func (v *view) queueSharedSettings() {
	if v.sharedRepository() == nil || v.sharedTimer != nil {
		return
	}
	v.sharedTimer = time.AfterFunc(time.Second, func() {
		fyne.Do(func() {
			v.sharedTimer = nil
			v.flushSharedSettings()
		})
	})
}
func (v *view) protocolOperation(operation func(chatClient) error) {
	v.protocolOperationResult(operation, nil)
}
func (v *view) protocolOperationResult(operation func(chatClient) error, complete func(error)) {
	c, gen, ctx := v.client, v.generation, v.connectionContext
	if c == nil || !v.ready || ctx == nil || ctx.Err() != nil {
		return
	}
	go func() {
		if ctx.Err() != nil {
			return
		}
		err := operation(c)
		if err != nil || complete != nil {
			fyne.Do(func() {
				if gen != v.generation {
					return
				}
				if err != nil {
					v.append("Server", err.Error())
				}
				if complete != nil {
					complete(err)
				}
			})
		}
	}()
}
func (v *view) advanceReadMarker(target string, lines []chatLine) {
	if v.timeline.merging || target == "Server" {
		return
	}
	v.initTimeline()
	key := v.roster.Fold(target)
	at := v.timeline.readTimes[key]
	for _, line := range lines {
		if line.ServerTime && line.At.After(at) {
			at = line.At
		}
	}
	if at.After(v.timeline.readTimes[key]) {
		v.timeline.readTimes[key] = at
		v.saveReadTimes()
	}
	// A persisted local position does not mean this connection has sent it.
	// Keep acknowledgment state separate so reconnects and failed writes retry.
	sync := v.timeline.readSync[key]
	if sync == nil {
		sync = &core.ReadSync{}
		v.timeline.readSync[key] = sync
	}
	if !sync.Due(v.generation, at, time.Now()) || v.client == nil || v.client.ReadCommand() == "" || !v.ready {
		return
	}
	v.timeline.readSequence[key]++
	seq := v.timeline.readSequence[key]
	gen := v.generation
	timerContext := v.connectionContext
	time.AfterFunc(300*time.Millisecond, func() {
		if timerContext != nil && timerContext.Err() != nil {
			return
		}
		fyne.Do(func() {
			if gen != v.generation || v.timeline.readSequence[key] != seq || !sync.Due(gen, at, time.Now()) {
				return
			}
			sync.Begin()
			v.protocolOperationResult(func(c chatClient) error { return c.ReadMarker(target, at) }, func(err error) {
				sync.Done(at, time.Now(), err)
				if err == nil {
					// Reads made during the request still need sending.
					v.advanceReadMarker(target, nil)
				}
			})
		})
	})
}
func (v *view) registeredTimeline() {
	v.initTimeline()
	v.timeline.pending = map[string]historyRequest{}
	v.timeline.initialized = map[string]bool{}
	v.timeline.exhausted = map[string]bool{}
	if v.profile.Bouncer == "" && v.client != nil && (v.client.HasCapability("soju.im/bouncer-networks") || v.client.HasCapability("draft/bouncer-networks")) {
		v.profile.Bouncer = "soju"
	}
	v.bouncerControl = v.profile.Bouncer != "" && v.profile.NetworkID == ""
	if v.bouncerControl {
		v.refreshNetworks()
		return
	}
	if v.client != nil && v.client.HasHistory() {
		v.protocolOperation(func(c chatClient) error { return c.HistoryTargets() })
	} else if v.client != nil && v.client.HasCapability("znc.in/playback") {
		v.protocolOperation(func(c chatClient) error { return c.Playback() })
	}
}
func (v *view) requestHistory(target string, before bool) {
	if client, ok := v.client.(*relayCommands); ok {
		if before {
			v.requestRelayOlder(client, target)
		}
		return
	}
	if v.client == nil || !v.ready || !v.client.HasHistory() || target == "Server" || v.bouncerControl {
		if before {
			v.append(target, "History is unavailable on this connection.")
		}
		return
	}
	v.initTimeline()
	target = v.canonical(target)
	key := v.roster.Fold(target)
	if _, busy := v.timeline.pending[key]; busy {
		return
	}
	if before && (v.timeline.exhausted[key] || len(v.history[target]) >= historyLimit) {
		return
	}
	if !before && v.timeline.initialized[key] {
		return
	}
	reference := "*"
	mode := "LATEST"
	if before {
		mode = "BEFORE"
		for _, line := range v.history[target] {
			if line.Author != "" && line.ServerTime {
				var err error
				reference, err = v.client.HistoryReference(line.MessageID, line.At)
				if err != nil {
					v.append("Server", err.Error())
					return
				}
				break
			}
		}
		if reference == "*" {
			mode = "LATEST"
		}
	}
	started := time.Now()
	v.timeline.pending[key] = historyRequest{before: before, started: started}
	v.timeline.initialized[key] = true
	v.updateHistoryButton()
	limit := min(100, historyLimit-len(v.history[target]))
	if !before {
		limit = 100
	}
	gen := v.generation
	// Read markers precede the query on the same socket, including DM targets.
	v.protocolOperationResult(func(c chatClient) error {
		if err := c.ReadMarker(target, time.Time{}); err != nil {
			return err
		}
		return c.History(target, mode, reference, limit)
	}, func(err error) {
		if err != nil {
			delete(v.timeline.pending, key)
			delete(v.timeline.initialized, key)
			v.historyFailed(key)
			v.updateHistoryButton()
		}
	})
	timerContext := v.connectionContext
	time.AfterFunc(20*time.Second, func() {
		if timerContext != nil && timerContext.Err() != nil {
			return
		}
		fyne.Do(func() {
			if gen == v.generation {
				if request, ok := v.timeline.pending[key]; ok && request.started == started {
					delete(v.timeline.pending, key)
					delete(v.timeline.initialized, key)
					v.historyFailed(key)
					v.updateHistoryButton()
					v.append("Server", "History request timed out for "+target)
				}
			}
		})
	})
}
func (v *view) atTop() bool { return v.scroll == nil || v.scroll.Offset.Y <= 12 }

// updateHistoryButton decides whether "load earlier" is relevant, and shows it
// only once the reader has scrolled to the top of the buffer.
func (v *view) updateHistoryButton() {
	if v.olderButton == nil {
		return
	}
	v.refreshHistoryButton()
	if !v.atTop() {
		v.olderButton.Hide()
	}
}

func (v *view) refreshHistoryButton() {
	if _, ok := v.client.(*relayCommands); ok && v.ready {
		v.olderButton.Show()
		v.olderButton.Enable()
		v.olderButton.SetText("Load earlier messages")
		if len(v.history[v.target]) >= historyLimit {
			v.olderButton.Disable()
			v.olderButton.SetText("History limit reached")
		}
		if _, pending := v.timeline.pending[v.roster.Fold(v.target)]; pending {
			v.olderButton.Disable()
			v.olderButton.SetText("Loading…")
		}
		return
	}
	if v.client == nil || !v.ready || !v.client.HasHistory() || v.target == "Server" || v.bouncerControl {
		v.olderButton.Hide()
		return
	}
	v.olderButton.Show()
	v.olderButton.Enable()
	v.olderButton.SetText("Load earlier messages")
	key := v.roster.Fold(v.target)
	if _, pending := v.timeline.pending[key]; pending {
		v.olderButton.SetText("Loading…")
		v.olderButton.Disable()
	} else if v.timeline.exhausted[key] {
		v.olderButton.SetText("Start of history")
		v.olderButton.Disable()
	} else if len(v.history[v.target]) >= historyLimit {
		v.olderButton.SetText("History limit reached")
		v.olderButton.Disable()
	}
}
func (v *view) timelineMessage(m irc.Message) bool {
	if m.Command == "MARKREAD" || m.Command == "READ" {
		if len(m.Params) < 2 {
			return true
		}
		raw, ok := strings.CutPrefix(m.Params[1], "timestamp=")
		if !ok {
			return true
		}
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return true
		}
		v.initTimeline()
		target := v.canonical(m.Params[0])
		key := v.roster.Fold(target)
		if !at.After(v.timeline.readTimes[key]) {
			return true
		}
		v.timeline.readTimes[key] = at
		v.saveReadTimes()
		v.recountUnread(target)
		if target == v.target {
			v.divider = 0
			for _, line := range v.history[target] {
				if line.Unread {
					v.divider = line.ID
					break
				}
			}
			if v.counts.Unread(target) == 0 {
				v.newMessages.Hide()
			}
			v.renderLines()
		}
		return true
	}
	if m.Command == "CHATHISTORY" && len(m.Params) >= 2 && m.Params[0] == "TARGETS" {
		target := m.Params[1]
		if v.closedBuffers.Has(v.roster, target) {
			return true
		}
		v.ensureBuffer(target, false)
		v.requestHistory(target, false)
		return true
	}
	if m.Command == "FAIL" && len(m.Params) > 0 && m.Params[0] == "CHATHISTORY" {
		single := len(v.timeline.pending) == 1
		for key := range v.timeline.pending {
			matches := single
			for _, param := range m.Params {
				matches = matches || v.roster.Fold(param) == key
			}
			if matches {
				delete(v.timeline.pending, key)
				delete(v.timeline.initialized, key)
				v.historyFailed(key)
			}
		}
		v.updateHistoryButton()
	}
	return false
}
func (v *view) recountUnread(target string) {
	v.initTimeline()
	key := v.roster.Fold(target)
	at := v.timeline.readTimes[key]
	unread, highlights := 0, 0
	for i := range v.history[target] {
		line := &v.history[target][i]
		if !at.IsZero() && !line.At.After(at) {
			line.Unread = false
		}
		if line.Unread {
			unread++
			if line.Highlight {
				highlights++
			}
		}
	}
	v.counts.Set(target, unread, highlights)
	v.updateMentionButton()
	v.sidebar.Refresh()
	if v.workspace != nil {
		v.workspace.refreshTab(v)
	}
}
func historyFingerprint(line chatLine) string {
	return fmt.Sprintf("%d\x00%s\x00%t\x00%s", line.At.UnixNano(), strings.ToLower(line.Author), line.Action, line.Text)
}
func (v *view) receiveHistory(batch *irc.HistoryBatch) {
	v.initTimeline()
	grouped := map[string][]chatLine{}
	for _, m := range batch.Messages {
		if (m.Command != "PRIVMSG" && m.Command != "NOTICE") || len(m.Params) < 2 {
			continue
		}
		if v.bouncerControl {
			continue
		}
		target := m.Params[0]
		self := v.roster.Same(m.Nick(), v.nick)
		if v.roster.Same(target, v.nick) && !self {
			target = m.Nick()
		}
		if batch.Target != "" {
			target = batch.Target
		}
		if v.ignored(m.Prefix) && !self {
			continue
		}
		text := m.Params[1]
		action := strings.HasPrefix(text, "\x01ACTION ") && strings.HasSuffix(text, "\x01")
		if action {
			text = strings.TrimSuffix(strings.TrimPrefix(text, "\x01ACTION "), "\x01")
		} else if strings.HasPrefix(text, "\x01") {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, m.Tags["time"])
		if err != nil {
			continue
		}
		kind, _ := strconv.Atoi(m.Tags["irkki/event"])
		line := chatLine{Kind: core.EventKind(kind), At: at.Local(), Author: m.Nick(), Text: text, Action: action, Account: m.Tags["account"], MessageID: m.Tags["msgid"], Historical: true, ServerTime: true, Lock: otr.ParseLock(m.Tags[otr.LockTag]), Highlight: m.Tags["irkki/relay-highlight"] == "1" || v.isHighlight(m.Nick(), text)}
		target = v.canonical(target)
		grouped[target] = append(grouped[target], line)
	}
	if batch.Target != "" && grouped[v.canonical(batch.Target)] == nil {
		grouped[v.canonical(batch.Target)] = nil
	}
	v.timeline.merging = true
	readTargets := []string{}
	defer func() {
		v.timeline.merging = false
		v.updateHistoryButton()
		for _, target := range readTargets {
			v.markRead(target)
		}
	}()
	for target, incoming := range grouped {
		if v.closedBuffers.Has(v.roster, target) {
			continue
		}
		v.ensureBuffer(target, false)
		key := v.roster.Fold(target)
		request := v.timeline.pending[key]
		delete(v.timeline.pending, key)
		if batch.Exhausted || (len(incoming) == 0 && batch.Kind == "chathistory") {
			v.timeline.exhausted[key] = true
		}
		wasBottom := v.atBottom()
		offset := v.scroll.Offset
		oldHeight := v.feed.MinSize().Height
		previous := v.nextID
		merged := append([]chatLine(nil), v.history[target]...)
		ids := map[string]bool{}
		counts := map[string]int{}
		for _, line := range merged {
			if line.MessageID != "" {
				ids[line.MessageID] = true
			}
			counts[historyFingerprint(line)]++
		}
		for _, line := range incoming {
			if line.MessageID != "" {
				if ids[line.MessageID] {
					continue
				}
				ids[line.MessageID] = true
			} else {
				fp := historyFingerprint(line)
				if counts[fp] > 0 {
					counts[fp]--
					continue
				}
			}
			v.nextID++
			line.ID = v.nextID
			read := v.timeline.readTimes[key]
			line.Unread = !request.before && !read.IsZero() && line.At.After(read) && !v.roster.Same(line.Author, v.nick)
			merged = append(merged, line)
			if line.Highlight {
				v.mentions = append(v.mentions, mentionRef{Buffer: target, ID: line.ID})
			}
		}
		sort.SliceStable(merged, func(i, j int) bool { return merged[i].At.Before(merged[j].At) })
		if len(merged) > historyLimit {
			if request.before {
				merged = merged[:historyLimit]
			} else {
				merged = merged[len(merged)-historyLimit:]
			}
		}
		v.history[target] = merged
		if !request.before {
			v.recovered(target, merged, previous, len(incoming) >= 100 && !batch.Exhausted)
		}
		if v.nextID > previous {
			v.workspace.emitScript("history_restored", map[string]any{"network": v.profile.Name, "buffer": target, "count": int(v.nextID - previous)})
		}
		v.recountUnread(target)
		if v.target == target {
			v.renderLines()
			if request.before {
				offset.Y += max(0, v.feed.MinSize().Height-oldHeight)
				v.scroll.ScrollToOffset(offset)
			} else if wasBottom {
				v.scroll.ScrollToBottom()
				if v.transcriptVisible() && v.search.Text == "" {
					readTargets = append(readTargets, target)
				}
			}
		}
	}
}
