package injected

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

var ircFold = strings.NewReplacer("[", "{", "]", "}", "\\", "|", "^", "~")

func fold(s string) string { return ircFold.Replace(strings.ToLower(s)) }

func (c *Client) open(server, target string) *buffer {
	if target == "" || len(target) > 512 || strings.ContainsAny(target, "\r\n\x00") {
		return nil
	}
	key := server + "\x00" + fold(target)
	if id, ok := c.keys[key]; ok {
		return c.buffers[id]
	}
	// Loading that was under way for a removed network must not bring it back.
	if c.gone[server] {
		return nil
	}
	if len(c.buffers) >= 512 {
		return nil
	}
	name := c.serverName(server)
	kind := "private"
	if target == "@status" {
		kind = "server"
	} else if strings.ContainsAny(target[:1], "#&!+") {
		kind = "channel"
	}
	bufferHash := sha256.Sum256([]byte(server + "\x00" + fold(target)))
	bufferID := relay.ID(binary.BigEndian.Uint64(bufferHash[:8]) & ((1 << 48) - 1))
	if bufferID == 0 {
		bufferID = 1
	}
	b := &buffer{server: server, target: target, seen: map[string]relay.ID{}, wire: relay.Buffer{ID: bufferID, Name: "injected." + server + "." + fold(target), ShortName: name + " / " + target, Local: map[string]string{"plugin": "irc", "server": name, "server_id": server, "nick": c.nicks[server], "channel": target, "type": kind}}}
	c.buffers[b.wire.ID] = b
	c.keys[key] = b.wire.ID
	if kind == "private" && otr.Peer(target) {
		c.privates.Store(b.wire.ID, privateRef{server: server, peer: target, nick: c.nicks[server]})
	}
	c.queue(wireResponse("buffer", b.wire.ID, b.wire, "buffer_opened"))
	return b
}

// serverName is what a network is called here. Networks that share a name are
// told apart by their ID, so each keeps its own group of buffers. The caller
// holds c.mu.
func (c *Client) serverName(server string) string {
	config := map[string]json.RawMessage{}
	json.Unmarshal(c.servers[server], &config)
	name := str(config, "name")
	if name == "" {
		for _, key := range []string{"network", "host", "hostname", "server"} {
			if value := str(config, key); value != "" {
				name = value
				break
			}
		}
	}
	if name == "" || len(name) > 256 {
		name = server
	}
	duplicates := 0
	for _, raw := range c.servers {
		var v map[string]json.RawMessage
		json.Unmarshal(raw, &v)
		if str(v, "name") == name {
			duplicates++
		}
	}
	if duplicates > 1 {
		name += " [" + server + "]"
	}
	return name
}
func (c *Client) snapshot(b *buffer) relay.Buffer {
	result := b.wire
	result.Local = maps.Clone(b.wire.Local)
	result.Root.Nicks = slices.Clone(b.wire.Root.Nicks)
	result.Lines = append([]relay.Line(nil), b.wire.Lines...)
	return result
}
func timestamp(v map[string]json.RawMessage) time.Time {
	if ms := number(v, "timestamp"); ms > 0 {
		return time.UnixMilli(ms).UTC()
	}
	// Use IRCv3 server time only if Injected omitted its own timestamp.
	var tags struct {
		Time string `json:"time"`
	}
	if len(v["tags"]) != 0 && json.Unmarshal(v["tags"], &tags) == nil {
		if at, err := time.Parse(time.RFC3339Nano, tags.Time); err == nil {
			return at.UTC()
		}
	}
	return time.Now().UTC()
}
func (c *Client) line(b *buffer, v map[string]json.RawMessage, history bool) (relay.Line, bool) {
	return c.mergeLine(b, v, history, nil)
}

// Count equal MOTD rows within a history fetch. A repeated row is part of
// the picture, but receiving the same page twice must not draw it twice.
type motdOccurrences map[string]int

func motdFingerprint(at time.Time, text string) string {
	return fmt.Sprintf("motd:%d:%x", at.UnixMilli(), sha256.Sum256([]byte(text)))
}

// Injected can store the entire MOTD under one history ID. Split before
// parsing formatting so each physical line starts at column zero with a
// fresh colour state, exactly like a live 372. Keep the original API ID in
// metadata, but give each row a distinct, replayable local identity.
func (c *Client) mergeLine(b *buffer, v map[string]json.RawMessage, history bool, rows motdOccurrences) (relay.Line, bool) {
	at := timestamp(v)
	text := str(v, "message")
	if history {
		text = str(v, "text")
	}
	if len(text) > 65536 {
		text = text[:65536]
	}
	if history && strings.EqualFold(str(v, "type"), "motd") {
		text = strings.ReplaceAll(text, "\r\n", "\n")
		text = strings.ReplaceAll(text, "\r", "\n")
		if strings.Contains(text, "\n") {
			if rows == nil {
				rows = motdOccurrences{}
			}
			var last relay.Line
			var added bool
			for i, row := range strings.SplitN(text, "\n", historyLimit+1) {
				if i == historyLimit {
					break
				}
				line, fresh := c.mergeRow(b, v, true, rows, at, row, i)
				last, added = line, added || fresh
			}
			return last, added
		}
	}
	return c.mergeRow(b, v, history, rows, at, text, -1)
}

func (c *Client) mergeRow(b *buffer, v map[string]json.RawMessage, history bool, rows motdOccurrences, at time.Time, text string, row int) (relay.Line, bool) {
	who := str(v, "nick")
	kind := str(v, "type")
	motd := history && strings.EqualFold(kind, "motd")
	if motd {
		text = strings.TrimPrefix(text, "- ")
	} else if history && otr.IsFrame(text) {
		text = otrHistoryNote // stored ciphertext can't be decrypted or replayed
	} else if strings.HasPrefix(text, "?IJE1") {
		text = injectedEncryptedNote // Injected's own end-to-end chats, readable only in its apps
	}
	action := kind == "action" || string(v["isAction"]) == "true"
	own := fold(who) == fold(c.nicks[b.server]) || string(v["self"]) == "true"
	localEcho := string(v["irkkiLocalEcho"]) == "true"
	if own && !history {
		for i, echo := range c.echoes {
			if echo.buffer == b.wire.ID && echo.sender == fold(who) && echo.text == text && echo.action == action && echo.local != localEcho && at.Sub(echo.at).Abs() < 10*time.Second {
				c.echoes = append(c.echoes[:i], c.echoes[i+1:]...)
				return echo.line, false
			}
		}
	}

	key := fmt.Sprintf("%d|%s|%s|%t", at.UnixMilli(), fold(who), text, action)
	digest := sha256.Sum256([]byte(key))
	key = hex.EncodeToString(digest[:])
	primary, metadata := messageMetadata(v, history)
	// Some relays reuse a placeholder msgid across unrelated messages.
	if strings.HasPrefix(primary, "msgid:") {
		primary += ":" + key
	}
	if motd {
		// A raw 372 has no history nick. Match on the literal row instead.
		key = motdFingerprint(at, text)
		if rows != nil {
			rows[key]++
			if !strings.HasPrefix(primary, "history:") {
				primary = key + ":" + strconv.Itoa(rows[key])
			} else if row >= 0 {
				primary = "motd-row:" + strconv.Itoa(row) + ":" + primary
			}
		}
	}
	if old, ok := b.matchMessage(primary, key, metadata); ok {
		return old, false
	}
	fingerprint := key
	if primary != "" {
		key = primary
	}
	hash := sha256.Sum256([]byte(b.server + "|" + fold(b.target) + "|" + key))
	id := relay.ID(binary.BigEndian.Uint64(hash[:8]) & ((1 << 48) - 1))
	if id == 0 {
		id = 1
	}
	line := relay.Line{ID: id, Date: at.Format(time.RFC3339Nano), Prefix: who, Message: text, Displayed: true, Highlight: !own && (b.wire.Local["type"] == "private" || core.Mention(text, c.nicks[b.server])), Tags: []string{"nick_" + who}}
	if own {
		line.Tags = append(line.Tags, "self_msg")
	}
	if lock := otr.ParseLock(str(v, lockField)); lock != otr.LockNone {
		line.Tags = append(line.Tags, otr.LockLineTag(lock))
	}
	if action {
		line.Prefix = "*"
		line.Message = who + " " + text
	}
	if history && kind != "" && kind != "privmsg" && kind != "action" && kind != "notice" {
		line.Prefix = "--"
	}
	if history {
		if tag := eventTag(kind); tag != "" {
			line.Tags = append(line.Tags, tag)
		}
	}
	if history {
		switch {
		case !messageKind(kind):
			// Kicks, nick changes, topics and MOTD lines are history, not mail.
			line.Tags = append(line.Tags, "irkki_event")
		case !own && !c.readPending[b.server]:
			if marker := c.lastseen[b.server+":"+strings.ToLower(b.target)]; (marker > 0 || c.api != nil && c.api.countUnmarked) && at.UnixMilli() > marker {
				line.Tags = append(line.Tags, "unread")
			}
		}
	}
	line.Tags = append(line.Tags, metadata...)
	if b.fingerprints == nil {
		b.fingerprints = map[relay.ID]string{}
	}
	b.fingerprints[id] = fingerprint
	b.remember(fingerprint, id)
	if primary != "" {
		b.remember(primary, id)
	}

	if own && !history {
		c.echoes = append(c.echoes, echoRecord{buffer: b.wire.ID, sender: fold(who), text: text, action: action, local: localEcho, at: at, line: line})
		if len(c.echoes) > 256 {
			c.echoes = c.echoes[len(c.echoes)-256:]
		}
	}
	b.latest = max(b.latest, at.UnixMilli())
	b.wire.Lines = append(b.wire.Lines, line)
	if !history {
		b.trimHistory()
	}
	return line, true
}

// eventTag maps an Injected message type to the WeeChat-style tag that marks
// join/part/quit/mode lines, so frontends colour and hide them.
// messageKind reports whether a history entry is something a person wrote.
func messageKind(kind string) bool {
	switch strings.ToLower(kind) {
	case "", "privmsg", "action", "notice":
		return true
	}
	return false
}

func eventTag(kind string) string {
	switch strings.ToLower(kind) {
	case "motd":
		return "irc_372"
	case "join":
		return "irc_join"
	case "part":
		return "irc_part"
	case "quit":
		return "irc_quit"
	case "mode":
		return "irc_mode"
	}
	return ""
}

// eventLine records a live join/part/quit/mode as a status line in the buffer.
func (c *Client) eventLine(b *buffer, tag, text string, v map[string]json.RawMessage) {
	at := timestamp(v)
	key := fmt.Sprintf("%s|%d|%s", tag, at.UnixMilli(), text)
	// A single burst can contain identical rows in the same millisecond.
	if tag == "irc_372" {
		c.lineSequence++
		key += fmt.Sprintf("|%d", c.lineSequence)
	}
	digest := sha256.Sum256([]byte(b.server + "|" + fold(b.target) + "|" + key))
	id := relay.ID(binary.BigEndian.Uint64(digest[:8]) & ((1 << 48) - 1))
	if id == 0 {
		id = 1
	}
	if _, dup := b.seen[key]; dup {
		return
	}
	line := relay.Line{ID: id, Date: at.Format(time.RFC3339Nano), Prefix: "--", Message: text, Displayed: true, Tags: []string{tag}}
	b.remember(key, id)
	if tag == "irc_372" {
		if b.fingerprints == nil {
			b.fingerprints = map[relay.ID]string{}
		}
		fingerprint := motdFingerprint(at, text)
		b.fingerprints[id] = fingerprint
		b.remember(fingerprint, id)
	}

	// LIST is a live command response. Keeping it in a snapshot replays
	// browser rows into Server on the next connection-state update.
	if tag != "irc_321" && tag != "irc_322" && tag != "irc_323" {
		b.latest = max(b.latest, at.UnixMilli())
		b.wire.Lines = append(b.wire.Lines, line)
		b.trimHistory()
	}
	c.queue(wireResponse("line", b.wire.ID, line, "buffer_line_added"))
}
func (c *Client) hotlist() {
	items := []map[string]any{}
	for _, b := range c.buffers {
		unread, highlights := 0, 0
		at := c.lastseen[b.server+":"+strings.ToLower(b.target)]
		if at == 0 {
			at = b.floor
		}
		for _, line := range b.wire.Lines {
			if c.readPending[b.server] {
				break // counts would be measured against markers we haven't read yet
			}
			t, _ := time.Parse(time.RFC3339Nano, line.Date)
			own := false
			for _, tag := range line.Tags {
				if tag == "self_msg" || tag == "irkki_event" || tag == noticeTag || tag == otrTag || strings.HasPrefix(tag, "irc_") {
					own = true // own lines and join/part/quit/mode never count as unread
				}
			}
			if !own && t.UnixMilli() > at {
				if line.Highlight {
					highlights++
				} else {
					unread++
				}
			}
		}
		core.Debugf("injected hotlist %s:%s lastseen=%d lines=%d -> unread=%d highlights=%d", b.server, b.target, at, len(b.wire.Lines), unread, highlights)
		items = append(items, map[string]any{"buffer_id": b.wire.ID, "count": []int{0, 0, unread, highlights}})
	}
	c.queue(wireResponse("hotlist", 0, items, ""))
}
func (c *Client) users(b *buffer, raw json.RawMessage) {
	users, ok := memberList(raw)
	if !ok {
		return
	}
	c.setMembers(b, users)
}

// setMembers replaces a channel's member list. The caller holds c.mu.
func (c *Client) setMembers(b *buffer, users []member) {
	nicks := []relay.Nick{}
	b.memberModes = map[string]string{}
	for _, u := range users {
		if len(nicks) >= 10000 {
			break
		}
		if u.modes != nil {
			b.memberModes[fold(u.nick)] = *u.modes
		}
		nicks = append(nicks, relay.Nick{Name: u.nick, Prefix: u.prefix, Visible: true})
	}
	b.wire.Root = relay.Group{ID: b.wire.ID, Nicks: nicks}
	c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "nicklist_changed"))
}
func (c *Client) remove(b *buffer) {
	delete(c.keys, b.server+"\x00"+fold(b.target))
	delete(c.buffers, b.wire.ID)
	c.privates.Delete(b.wire.ID)
	c.queue(wireResponse("buffer", b.wire.ID, b.wire, "buffer_closed"))
}

// removeLeft drops a channel the server says the account is no longer in, and
// marks the event so a frontend can tell that from any other close. The caller
// holds c.mu.
func (c *Client) removeLeft(b *buffer) {
	b.wire.Local["left"] = "1"
	c.remove(b)
}

// deliverMessage turns a live message event into a line. The caller holds c.mu.
func (c *Client) deliverMessage(b *buffer, v map[string]json.RawMessage) {
	if line, added := c.line(b, v, false); added {
		c.queue(wireResponse("line", b.wire.ID, line, "buffer_line_added"))
	}
}

func (c *Client) handle(name string, raw json.RawMessage) {
	var v map[string]json.RawMessage
	if json.Unmarshal(raw, &v) != nil {
		return
	}
	delete(v, lockField) // only our own OTR layer may say a line was encrypted
	server := str(v, "serverId")
	if _, ok := c.servers[server]; !ok {
		if c.api != nil {
			c.discoverNetwork(server, name, raw)
		}
		return
	}
	target := str(v, "channel")
	if target == "" {
		target = str(v, "target")
	}
	switch name {
	case "irc:event:connection-state":
		if c.api != nil && c.moved(server, v) {
			c.refreshNetworks()
		}
		if nick := str(v, "nickname"); nick != "" {
			if previous := c.nicks[server]; previous != "" && fold(previous) != fold(nick) {
				c.otrNick(server, previous, nick)
			}
			c.nicks[server] = nick
			for _, b := range c.buffers {
				if b.server == server {
					b.wire.Local["nick"] = nick
					c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
				}
			}
		}
		b := c.open(server, "@status")
		if b != nil {
			b.wire.Local["nick"] = c.nicks[server]
			b.wire.Title = "Network " + str(v, "status")
			c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
			update := NetworkUpdate{ID: server, Status: str(v, "status"), Nickname: str(v, "nickname"), Error: str(v, "error")}
			_ = json.Unmarshal(v["isOper"], &update.IsOper)
			if raw, ok := v["modes"]; ok {
				modes := text(raw)
				update.Modes = &modes
			}
			c.queue(wireResponse("network-state", 0, update, ""))
			if reason := str(v, "error"); reason != "" {
				c.eventLine(b, "irc_error", "Network "+str(v, "status")+": "+reason, v)
			}
		}
	case "irc:event:read-state":
		target := str(v, "target")
		if target != "" {
			key := server + ":" + strings.ToLower(target)
			c.lastseen[key] = max(c.lastseen[key], number(v, "lastReadTimestamp"))
			c.hotlist()
		}
	case "irc:event:channels-sync":
		channels, listed := namedList(v["channels"])
		var users, topics, modes map[string]json.RawMessage
		json.Unmarshal(v["users"], &users)
		json.Unmarshal(v["topics"], &topics)
		json.Unmarshal(v["modes"], &modes)
		current := map[string]bool{}
		for _, channel := range channels {
			b := c.open(server, channel.name)
			if b == nil {
				continue
			}
			current[fold(channel.name)] = true
			c.users(b, lookupName(users, channel.name))
			b.channelInfo(channel.fields)
			fields := map[string]json.RawMessage{}
			if raw := lookupName(topics, channel.name); raw != nil {
				if json.Unmarshal(raw, &fields) != nil || fields == nil {
					fields = map[string]json.RawMessage{"topic": raw}
				}
			}
			if raw := lookupName(modes, channel.name); raw != nil {
				fields["modes"] = raw
			}
			b.channelInfo(fields)
			c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
			id := b.wire.ID
			go func() {
				r, e := c.apiHistory(id, 100)
				if e == nil {
					c.queue(r)
				}
			}()
		}
		// Only a list we understood may close channels.
		if !listed {
			return
		}
		count := len(channels)
		c.queue(wireResponse("network-state", 0, NetworkUpdate{ID: server, ChannelCount: &count}, ""))
		for _, b := range c.buffers {
			if b.server == server && b.wire.Local["type"] == "channel" && !current[fold(b.target)] {
				c.removeLeft(b)
			}
		}
	case "irc:event:message", "irc:event:notice":
		// Injected uses channel for messages, but target for notices. History
		// has neither routing field: it is already scoped to a buffer. Reading
		// target for both silently drops live chat until a history refresh.
		primary, fallback := "channel", "target"
		if name == "irc:event:notice" {
			primary, fallback = fallback, primary
		}
		target = str(v, primary)
		if target == "" {
			target = str(v, fallback)
		}
		if own := c.nicks[server]; own != "" && fold(target) == fold(own) {
			target = str(v, "nick")
		}
		// Server notices go to the status buffer. Without this you get a
		// "conversation" named after the server.
		if name == "irc:event:notice" && target != "@status" && str(v, "ident") == "" && str(v, "hostname") == "" && str(v, "nick") != "" && strings.Contains(str(v, "nick"), ".") {
			target = "@status"
		}
		if target == "" {
			target = "@status"
		}
		if name == "irc:event:message" && c.otrIntercept(server, target, v) {
			return
		}
		if b := c.open(server, target); b != nil {
			c.deliverMessage(b, v)
		}
	case "irc:event:typing":
		c.typingEvent(server, str(v, "target"), str(v, "nick"), str(v, "state"))
	case "irc:event:raw":
		c.learnPrefix(server, v)
		// A real IRCv3 +typing tag relayed as a raw TAGMSG.
		if strings.EqualFold(str(v, "command"), "TAGMSG") {
			if m, err := irc.Parse(str(v, "line")); err == nil {
				if target, nick, state, ok := irc.TypingOf(m); ok {
					c.typingEvent(server, target, nick, state)
				}
			}
		}
		// The message event leaves OTR frames out, so they only arrive here,
		// as the raw line the server sent.
		if strings.EqualFold(str(v, "command"), "PRIVMSG") && c.otrRaw(server, v) {
			return
		}
		c.statusFromRaw(server, v)
	case "irc:event:user-list":
		b := c.open(server, target)
		if b != nil {
			c.users(b, v["users"])
		}
	case "irc:event:topic", "irc:event:channel-info":
		if target == "" {
			return
		}
		b := c.open(server, target)
		if b != nil {
			if name == "irc:event:topic" {
				v["topicSetBy"] = v["nick"]
				v["topicSetAt"] = v["timestamp"]
			}
			b.channelInfo(v)
			c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
		}
	case "irc:event:join":
		if target == "" {
			return
		}
		b := c.open(server, target)
		if b == nil {
			return
		}
		nick := str(v, "nick")
		c.eventLine(b, "irc_join", nick+" joined "+b.target, v)
		found := false
		for _, u := range b.wire.Root.Nicks {
			if fold(u.Name) == fold(nick) {
				found = true
			}
		}
		if !found {
			b.wire.Root.Nicks = append(b.wire.Root.Nicks, relay.Nick{Name: nick, Prefix: str(v, "prefix"), Visible: true})
		}
		update := c.snapshot(b)
		if fold(nick) == fold(c.nicks[server]) {
			update.Local["joined"] = "1"
			c.reportChannelCount(server)
		}
		c.queue(wireResponse("buffer", b.wire.ID, update, "nicklist_changed"))
		if fold(nick) == fold(c.nicks[server]) {
			id := b.wire.ID
			channel := b.target
			go func() {
				r, e := c.apiHistory(id, 100)
				if e == nil {
					c.queue(r)
				}
			}()
			go c.apiMembers(server, channel)
		}

	case "irc:event:part", "irc:event:kick":
		if target == "" {
			return
		}
		b := c.open(server, target)
		if b == nil {
			return
		}
		nick := str(v, "nick")
		if name == "irc:event:kick" {
			nick = str(v, "kicked")
			if nick == "" {
				nick = str(v, "kickedNick")
			}
		}
		if name == "irc:event:kick" {
			c.eventLine(b, "irc_kick", nick+" was kicked by "+str(v, "nick")+": "+str(v, "reason"), v)
		}
		delete(b.memberModes, fold(nick))
		if name == "irc:event:part" {
			text := nick + " left " + b.target
			reason := str(v, "reason")
			if reason == "" {
				reason = str(v, "message")
			}
			if reason != "" {
				text += " (" + reason + ")"
			}
			c.eventLine(b, "irc_part", text, v)
		}
		if fold(nick) == fold(c.nicks[server]) {
			c.removeLeft(b)
			c.reportChannelCount(server)
			return
		}
		members := []relay.Nick{}
		for _, u := range b.wire.Root.Nicks {
			if fold(u.Name) != fold(nick) {
				members = append(members, u)
			}
		}
		b.wire.Root.Nicks = members
		c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "nicklist_changed"))
	case "irc:event:quit", "irc:event:nick":
		old := str(v, "nick")
		if str(v, "oldNick") != "" {
			old = str(v, "oldNick")
		}
		newNick := str(v, "newNick")
		if name == "irc:event:nick" {
			c.otrNick(server, old, newNick)
		}
		if name == "irc:event:nick" && fold(old) == fold(c.nicks[server]) {
			c.nicks[server] = newNick
			c.queue(wireResponse("network-state", 0, NetworkUpdate{ID: server, Nickname: newNick}, ""))
		}
		for _, b := range c.buffers {
			if b.server != server {
				continue
			}
			b.wire.Local["nick"] = c.nicks[server]
			members := []relay.Nick{}
			for _, u := range b.wire.Root.Nicks {
				if fold(u.Name) == fold(old) {
					if name == "irc:event:quit" {
						c.eventLine(b, "irc_quit", old+" quit", v)
						continue
					}
					if modes, ok := b.memberModes[fold(old)]; ok {
						delete(b.memberModes, fold(old))
						b.memberModes[fold(newNick)] = modes
					}
					u.Name = newNick
				}
				members = append(members, u)
			}
			b.wire.Root.Nicks = members
			c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "nicklist_changed"))
		}
	case "irc:event:mode":
		if target == "" {
			return
		}
		modes := text(v["modes"])
		for _, key := range []string{"mode", "modeString"} {
			if modes == "" {
				modes = str(v, key)
			}
		}
		if modes == "" {
			return
		}
		var params []string
		_ = json.Unmarshal(v["params"], &params)
		modeChanges := modes
		if len(params) > 0 {
			modes += " " + strings.Join(params, " ")
		} else if args := str(v, "args"); args != "" {
			modes += " " + args
			params = strings.Fields(args)
		}
		// A mode on our own nickname is a user mode, not a conversation.
		if own := c.nicks[server]; own != "" && fold(target) == fold(own) {
			target = "@status"
		}
		if b := c.open(server, target); b != nil {
			who := str(v, "nick")
			if who == "" {
				who = "server"
			}
			c.eventLine(b, "irc_mode", who+" sets mode "+modes, v)
			c.applyMemberModes(b, modeChanges, params)
			if b.wire.Local["type"] == "channel" {
				previous := b.wire.Local["channel_modes"]
				b.changeModes(modeChanges)
				if previous != b.wire.Local["channel_modes"] {
					c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
				}
			}
		}
	case "irc:event:invite":
		if b := c.open(server, "@status"); b != nil {
			c.eventLine(b, "irc_invite", str(v, "nick")+" invited you to "+target, v)
		}
	case "irc:event:whois":
		if b := c.open(server, "@status"); b != nil && str(v, "nick") != "" {
			c.queue(wireResponse("injected-whois", b.wire.ID, parseWhois(v), ""))
		}
	case "irc:event:ctcp", "irc:event:wallops", "irc:event:snotice", "irc:event:motd", "irc:event:list", "irc:event:ban-list", "irc:event:invite-list", "irc:event:except-list":
		// Raw numerics already render WHOIS, lists and MOTD. These dedicated events
		// carry the remaining traffic without duplicating the numeric replies.
		if name == "irc:event:ctcp" || name == "irc:event:wallops" || name == "irc:event:snotice" {
			text := str(v, "message")
			if text == "" {
				text = str(v, "text")
			}
			if text == "" {
				data, _ := json.Marshal(v)
				text = string(data)
			}
			if b := c.open(server, "@status"); b != nil {
				// ctcp, wallops or snotice. A CTCP is from a person.
				c.eventLine(b, "irc_"+strings.TrimPrefix(name, "irc:event:"), str(v, "nick")+" "+text, v)
			}
		}

	case "irc:event:error":
		b := c.open(server, "@status")
		if b != nil {
			message := str(v, "error")
			if target == "" {
				target = str(v, "nick")
			}
			if reason := str(v, "reason"); reason != "" && reason != message {
				message += ": " + reason
			}
			if target != "" {
				message = target + ": " + message
			}
			c.eventLine(b, "irc_error", message, v)
			c.queue(wireResponse("injected-error", b.wire.ID, CommandError{Target: target, Message: message}, ""))
		}
	}
}
func (c *Client) Fetch(id relay.ID, count int) (relay.Response, error) {
	if count <= 1 {
		c.mu.Lock()
		defer c.mu.Unlock()
		if b := c.buffers[id]; b != nil {
			return wireResponse("buffer", id, c.snapshot(b), ""), nil
		}
		return relay.Response{}, errors.New("Injected buffer no longer exists")
	}
	return c.apiHistoryPage(id, min(100, count), true)
}
func (c *Client) Read(id relay.ID) error { return c.ReadAt(id, time.Time{}) }

// ReadAt records only messages actually displayed when the read was requested.
// A delayed write must not read newer messages received after changing buffers.
func (c *Client) ReadAt(id relay.ID, at time.Time) error {
	return c.apiReadAt(id, at)
}
func (c *Client) Input(id relay.ID, text string) error {
	return c.apiInput(id, text)
}
func (c *Client) Request(path string, body any) (relay.Response, error) {
	if strings.HasPrefix(path, "GET /api/buffers/") {
		raw := strings.TrimPrefix(path, "GET /api/buffers/")
		idPart, _, _ := strings.Cut(raw, "?")
		id, err := strconv.ParseInt(idPart, 10, 64)
		if err != nil {
			return relay.Response{}, errors.New("invalid buffer ID")
		}
		return c.Fetch(relay.ID(id), 100)
	}
	return relay.Response{}, errors.New("this WeeChat API operation is not supported by Injected")
}

// typingEvent forwards a typing notification for a buffer that is already open.
// It never opens one: someone typing to us before the first message has no
// buffer yet, and our own echo is dropped.
func (c *Client) typingEvent(server, target, nick, state string) {
	own := c.nicks[server]
	if nick == "" || target == "" || (own != "" && fold(nick) == fold(own)) {
		return
	}
	if own != "" && fold(target) == fold(own) {
		target = nick
	}
	id, ok := c.keys[server+"\x00"+fold(target)]
	if !ok || c.buffers[id] == nil {
		return
	}
	c.queue(wireResponse("typing", id, relay.Typing{Nick: nick, State: state}, "typing"))
}

// Typing tells the buffer's other members that we are typing. Injected carries
// it as a fire-and-forget event, with no acknowledgement to wait for.
func (c *Client) Typing(id relay.ID, state string) error {
	switch state {
	case "active", "paused", "done":
	default:
		return errors.New("invalid typing state")
	}
	c.mu.Lock()
	b := c.buffers[id]
	if b == nil {
		c.mu.Unlock()
		return errors.New("Injected buffer no longer exists")
	}
	server, target, kind, nick := b.server, b.target, b.wire.Local["type"], c.nicks[b.server]
	c.mu.Unlock()
	if kind == "server" || strings.HasPrefix(target, "@") {
		return nil
	}
	// Typing to a protected contact would tell the server when they're being
	// written to. Until the policy has loaded nothing is known, so stay quiet.
	if kind == "private" && otr.Peer(target) {
		st, err := c.otrFor(server, nick)
		if err != nil {
			return nil
		}
		if required, known := st.cached(target); required || !known {
			return nil
		}
	}
	return c.apiTyping(server, target, state)
}

// quietNumerics are replies we skip in the status buffer: names lists, WHO,
// channel modes and topics. Other events already carry them.
var quietNumerics = map[string]bool{"315": true, "324": true, "328": true, "329": true, "332": true, "333": true, "352": true, "353": true, "366": true}

// statusFromRaw puts the server's own lines in the status buffer: welcome,
// MOTD, numerics, ERROR. Chat and joins come in as separate events, so they
// aren't handled here.
func (c *Client) statusFromRaw(server string, v map[string]json.RawMessage) {
	command := strings.ToUpper(str(v, "command"))
	numeric := len(command) == 3 && strings.Trim(command, "0123456789") == ""
	if !numeric && command != "ERROR" {
		return
	}
	if numeric && quietNumerics[command] {
		return
	}
	var params []string
	json.Unmarshal(v["params"], &params)
	if command == "372" {
		// The original IRC line preserves padding even when parsed params do not.
		if m, err := irc.Parse(str(v, "line")); err == nil && m.Command == command && len(m.Params) >= 2 {
			params = m.Params
		}
		if len(params) != 0 {
			if b := c.open(server, "@status"); b != nil {
				c.eventLine(b, "irc_372", strings.TrimPrefix(params[len(params)-1], "- "), v)
			}
		}
		return
	}
	if numeric && len(params) > 1 {
		params = params[1:] // the first parameter is our own nickname
	}
	text := strings.TrimSpace(strings.Join(params, " "))
	if command == "375" {
		text = strings.TrimPrefix(text, "- ")
	}
	if text == "" {
		return
	}
	switch command {
	case "001", "002", "003", "004", "005", "375", "376", "ERROR":
	default:
		text = command + " " + text
	}
	if b := c.open(server, "@status"); b != nil {
		c.eventLine(b, "irc_"+strings.ToLower(command), text, v)
	}
}
