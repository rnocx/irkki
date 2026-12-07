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
	"github.com/rnocx/irkki/internal/relay"
)

func fold(s string) string {
	return strings.NewReplacer("[", "{", "]", "}", "\\", "|", "^", "~").Replace(strings.ToLower(s))
}
func (c *Client) open(server, target string) *buffer {
	if target == "" || len(target) > 512 || strings.ContainsAny(target, "\r\n\x00") {
		return nil
	}
	key := server + "\x00" + fold(target)
	if id, ok := c.keys[key]; ok {
		return c.buffers[id]
	}
	if len(c.buffers) >= 512 {
		return nil
	}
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
	c.queue(wireResponse("buffer", b.wire.ID, b.wire, "buffer_opened"))
	return b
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
	if s := str(v, "timestamp"); s != "" {
		if t, e := time.Parse(time.RFC3339Nano, s); e == nil {
			return t.UTC()
		}
	}
	return time.Now().UTC()
}
func (c *Client) line(b *buffer, v map[string]json.RawMessage, history bool) (relay.Line, bool) {
	at := timestamp(v)
	who := str(v, "nick")
	text := str(v, "message")
	if history {
		text = str(v, "text")
	}
	if len(text) > 65536 {
		text = text[:65536]
	}
	kind := str(v, "type")
	var action bool
	json.Unmarshal(v["isAction"], &action)
	action = action || kind == "action"
	own := fold(who) == fold(c.nicks[b.server])
	var self bool
	_ = json.Unmarshal(v["self"], &self)
	own = own || self
	var localEcho bool
	json.Unmarshal(v["irkkiLocalEcho"], &localEcho)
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
	if id, ok := b.seen[key]; ok {
		for _, old := range b.wire.Lines {
			if old.ID == id {
				return old, false
			}
		}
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
	if history && at.UnixMilli() > c.lastseen[b.server+":"+strings.ToLower(b.target)] && !own {
		line.Tags = append(line.Tags, "unread")
	}
	b.seen[key] = id
	b.seenOrder = append(b.seenOrder, key)
	if len(b.seenOrder) > 2000 {
		delete(b.seen, b.seenOrder[0])
		b.seenOrder = b.seenOrder[1:]
	}
	if own && !history {
		c.echoes = append(c.echoes, echoRecord{buffer: b.wire.ID, sender: fold(who), text: text, action: action, local: localEcho, at: at, line: line})
		if len(c.echoes) > 256 {
			c.echoes = c.echoes[len(c.echoes)-256:]
		}
	}
	b.latest = max(b.latest, at.UnixMilli())
	b.wire.Lines = append(b.wire.Lines, line)
	if len(b.wire.Lines) > 1000 {
		b.wire.Lines = b.wire.Lines[len(b.wire.Lines)-1000:]
	}
	return line, true
}

// eventTag maps an Injected message type to the WeeChat-style tag that marks
// join/part/quit/mode lines, so frontends colour and hide them.
func eventTag(kind string) string {
	switch strings.ToLower(kind) {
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
	digest := sha256.Sum256([]byte(b.server + "|" + fold(b.target) + "|" + key))
	id := relay.ID(binary.BigEndian.Uint64(digest[:8]) & ((1 << 48) - 1))
	if id == 0 {
		id = 1
	}
	if _, dup := b.seen[key]; dup {
		return
	}
	line := relay.Line{ID: id, Date: at.Format(time.RFC3339Nano), Prefix: "--", Message: text, Displayed: true, Tags: []string{tag}}
	b.seen[key] = id
	b.seenOrder = append(b.seenOrder, key)
	if len(b.seenOrder) > 2000 {
		delete(b.seen, b.seenOrder[0])
		b.seenOrder = b.seenOrder[1:]
	}
	b.latest = max(b.latest, at.UnixMilli())
	b.wire.Lines = append(b.wire.Lines, line)
	if len(b.wire.Lines) > 1000 {
		b.wire.Lines = b.wire.Lines[len(b.wire.Lines)-1000:]
	}
	c.queue(wireResponse("line", b.wire.ID, line, "buffer_line_added"))
}
func (c *Client) hotlist() {
	items := []map[string]any{}
	for _, b := range c.buffers {
		unread, highlights := 0, 0
		at := c.lastseen[b.server+":"+strings.ToLower(b.target)]
		for _, line := range b.wire.Lines {
			t, _ := time.Parse(time.RFC3339Nano, line.Date)
			own := false
			for _, tag := range line.Tags {
				if tag == "self_msg" || strings.HasPrefix(tag, "irc_") {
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
func (c *Client) mergeRead(data json.RawMessage) {
	var v map[string]json.RawMessage
	if json.Unmarshal(data, &v) != nil {
		return
	}
	var values map[string]int64
	if json.Unmarshal(v["lastseen"], &values) != nil {
		json.Unmarshal(v["value"], &values)
	}
	for key, value := range values {
		c.lastseen[key] = max(c.lastseen[key], value)
	}
	c.hotlist()
}
func (c *Client) users(b *buffer, raw json.RawMessage) {
	var users []struct {
		Nick, Prefix string
		Modes        []string
		Away         bool
	}
	if json.Unmarshal(raw, &users) != nil {
		return
	}
	nicks := []relay.Nick{}
	b.memberModes = map[string]string{}
	for _, u := range users {
		if len(nicks) >= 10000 {
			break
		}
		if u.Modes != nil {
			b.memberModes[fold(u.Nick)] = strings.Join(u.Modes, "")
		}
		nicks = append(nicks, relay.Nick{Name: u.Nick, Prefix: u.Prefix, Visible: true})
	}
	b.wire.Root = relay.Group{ID: b.wire.ID, Nicks: nicks}
	c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "nicklist_changed"))
}
func (c *Client) remove(b *buffer) {
	delete(c.keys, b.server+"\x00"+fold(b.target))
	delete(c.buffers, b.wire.ID)
	c.queue(wireResponse("buffer", b.wire.ID, b.wire, "buffer_closed"))
}
func (c *Client) handle(name string, raw json.RawMessage) {
	var v map[string]json.RawMessage
	if json.Unmarshal(raw, &v) != nil {
		return
	}
	if name == "sync:update" {
		if str(v, "key") == "lastseen" {
			c.mergeRead(raw)
		}
		return
	}
	server := str(v, "serverId")
	if _, ok := c.servers[server]; !ok {
		if c.apiOnly && c.api != nil {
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
		if nick := str(v, "nickname"); nick != "" {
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
		}
	case "irc:event:read-state":
		target := str(v, "target")
		if target != "" {
			key := server + ":" + strings.ToLower(target)
			c.lastseen[key] = max(c.lastseen[key], number(v, "lastReadTimestamp"))
			c.hotlist()
		}
	case "irc:event:channels-sync":
		var channels []string
		json.Unmarshal(v["channels"], &channels)
		var users, topics map[string]json.RawMessage
		json.Unmarshal(v["users"], &users)
		json.Unmarshal(v["topics"], &topics)
		current := map[string]bool{}
		for _, target := range channels {
			if target == "" {
				continue
			}
			b := c.open(server, target)
			if b == nil {
				continue
			}
			current[fold(target)] = true
			c.users(b, users[strings.ToLower(target)])
			var topic map[string]json.RawMessage
			json.Unmarshal(topics[strings.ToLower(target)], &topic)
			b.wire.Title = str(topic, "topic")
			c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
			id := b.wire.ID
			go func() {
				var r relay.Response
				var e error
				if c.apiOnly {
					r, e = c.apiHistory(id, 100)
				} else {
					r, e = c.Fetch(id, 100)
				}
				if e == nil {
					c.queue(r)
				}
			}()
		}
		for _, b := range c.buffers {
			if b.server == server && b.wire.Local["type"] == "channel" && !current[fold(b.target)] {
				c.remove(b)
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
		b := c.open(server, target)
		if b != nil {
			if line, added := c.line(b, v, false); added {
				c.queue(wireResponse("line", b.wire.ID, line, "buffer_line_added"))
				if !c.apiOnly {
					c.hotlist()
				}
			}
		}
	case "irc:event:typing":
		c.typingEvent(server, str(v, "target"), str(v, "nick"), str(v, "state"))
	case "irc:event:raw":
		// A real IRCv3 +typing tag relayed as a raw TAGMSG.
		if strings.EqualFold(str(v, "command"), "TAGMSG") {
			if m, err := irc.Parse(str(v, "line")); err == nil {
				if target, nick, state, ok := irc.TypingOf(m); ok {
					c.typingEvent(server, target, nick, state)
				}
			}
		}
		if c.apiOnly {
			c.statusFromRaw(server, v)
		}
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
			b.wire.Title = str(v, "topic")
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
		c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "nicklist_changed"))
		if fold(nick) == fold(c.nicks[server]) {
			id := b.wire.ID
			channel := b.target
			go func() {
				var r relay.Response
				var e error
				if c.apiOnly {
					r, e = c.apiHistory(id, 100)
				} else {
					r, e = c.Fetch(id, 100)
				}
				if e == nil {
					c.queue(r)
				}
			}()
			go func() {
				if c.apiOnly {
					c.apiMembers(server, channel)
					return
				}
				c.call("irc:send-raw", map[string]any{"serverId": server, "raw": "NAMES " + channel}, false)
			}()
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
			c.remove(b)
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
		if name == "irc:event:nick" && fold(old) == fold(c.nicks[server]) {
			c.nicks[server] = newNick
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
		modes := str(v, "modes")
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
		if b := c.open(server, target); b != nil {
			who := str(v, "nick")
			if who == "" {
				who = "server"
			}
			c.eventLine(b, "irc_mode", who+" sets mode "+modes, v)
			c.applyMemberModes(b, modeChanges, params)
		}
	case "irc:event:invite":
		if b := c.open(server, "@status"); b != nil {
			c.eventLine(b, "irc_invite", str(v, "nick")+" invited you to "+target, v)
		}
	case "irc:event:whois", "irc:event:ctcp", "irc:event:wallops", "irc:event:snotice", "irc:event:motd", "irc:event:list", "irc:event:ban-list", "irc:event:invite-list", "irc:event:except-list":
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
				c.eventLine(b, "irc_notice", str(v, "nick")+" "+text, v)
			}
		}

	case "irc:event:error":
		b := c.open(server, "@status")
		if b != nil {
			message := str(v, "error")
			if reason := str(v, "reason"); reason != "" && reason != message {
				message += ": " + reason
			}
			if target != "" {
				message = target + ": " + message
			}
			c.eventLine(b, "irc_error", message, v)
		}
	}
}
func (c *Client) Fetch(id relay.ID, count int) (relay.Response, error) {
	if c.apiOnly {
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
	c.mu.Lock()
	b := c.buffers[id]
	if b == nil {
		c.mu.Unlock()
		return relay.Response{}, errors.New("Injected buffer no longer exists")
	}
	server, target := b.server, b.target
	c.mu.Unlock()
	data, err := c.call("history:get", map[string]any{"serverId": server, "target": target, "limit": min(1000, max(1, count))}, false)
	if err != nil {
		return relay.Response{}, err
	}
	var result struct{ Messages []map[string]json.RawMessage }
	if json.Unmarshal(data, &result) != nil {
		return relay.Response{}, errors.New("invalid Injected history response")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buffers[id] != b {
		return relay.Response{}, errors.New("buffer closed during history request")
	}
	for i, v := range result.Messages {
		if i >= 1000 {
			break
		}
		c.line(b, v, true)
	}
	if !c.apiOnly {
		c.hotlist()
	}
	return wireResponse("buffer", id, c.snapshot(b), ""), nil
}
func (c *Client) Read(id relay.ID) error { return c.ReadAt(id, time.Time{}) }

// ReadAt records only messages actually displayed when the read was requested.
// A delayed write must not read newer messages received after changing buffers.
func (c *Client) ReadAt(id relay.ID, at time.Time) error {
	if c.apiOnly {
		return c.apiReadAt(id, at)
	}
	// sync:set writes the entire lastseen map. Serialize writes so an older
	// request cannot finish last and overwrite a newer channel's read position.
	c.readMu.Lock()
	defer c.readMu.Unlock()
	c.mu.Lock()
	b := c.buffers[id]
	if b == nil || b.target == "@status" {
		c.mu.Unlock()
		return nil
	}
	boundary := b.latest
	if !at.IsZero() {
		boundary = min(boundary, at.UnixMilli())
	}
	key := b.server + ":" + strings.ToLower(b.target)
	core.Debugf("injected ReadAt %s at=%d latest=%d boundary=%d previous=%d", key, at.UnixMilli(), b.latest, boundary, c.lastseen[key])
	c.lastseen[key] = max(c.lastseen[key], boundary)
	if !c.syncReady {
		if c.pendingReads == nil {
			c.pendingReads = map[relay.ID]int64{}
		}
		c.pendingReads[id] = max(c.pendingReads[id], boundary)
		c.mu.Unlock()
		return nil
	}
	values := map[string]int64{}
	for key, value := range c.lastseen {
		values[key] = value
	}
	c.mu.Unlock()
	_, err := c.call("sync:set", map[string]any{"key": "lastseen", "value": values}, false)
	if err == nil {
		c.mu.Lock()
		c.hotlist()
		c.mu.Unlock()
	}
	return err
}
func (c *Client) Input(id relay.ID, text string) error {
	if c.apiOnly {
		return c.apiInput(id, text)
	}
	if text == "" || len(text) > 65536 || strings.ContainsAny(text, "\r\n\x00") {
		return errors.New("send one Injected line at a time (maximum 64 KiB)")
	}
	c.mu.Lock()
	b := c.buffers[id]
	if b == nil {
		c.mu.Unlock()
		return errors.New("Injected buffer no longer exists")
	}
	server, target, own, kind := b.server, b.target, c.nicks[b.server], b.wire.Local["type"]
	c.mu.Unlock()
	name := "irc:send-message"
	payload := map[string]any{"serverId": server, "target": target, "message": text}
	chat := true
	action := false
	if strings.HasPrefix(text, "//") {
		text = text[1:]
		payload["message"] = text
	} else if strings.HasPrefix(text, "/") {
		command, args, _ := strings.Cut(text[1:], " ")
		first, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
		chat = false
		switch strings.ToLower(command) {
		case "me":
			name = "irc:send-action"
			text = args
			payload["message"] = args
			chat = true
			action = true
		case "msg", "query":
			if first == "" {
				return errors.New("enter a nickname")
			}
			c.mu.Lock()
			opened := c.open(server, first)
			c.mu.Unlock()
			if opened == nil {
				return errors.New("Injected buffer limit reached")
			}
			if command == "query" || rest == "" {
				r, e := c.Fetch(opened.wire.ID, 100)
				if e == nil {
					c.queue(r)
				}
				return e
			}
			target = first
			text = rest
			payload["target"] = target
			payload["message"] = text
			chat = true
			b = opened
		case "join":
			if first == "" {
				return errors.New("use /join #channel")
			}
			name = "irc:join-channel"
			payload = map[string]any{"serverId": server, "channel": first, "key": rest}
		case "part", "close":
			if target == "@status" {
				return errors.New("close the Irkki connection to detach from Injected")
			}
			if kind == "private" {
				c.mu.Lock()
				c.remove(b)
				c.mu.Unlock()
				return nil
			}
			name = "irc:part-channel"
			payload = map[string]any{"serverId": server, "channel": target, "reason": args}
		case "buffer":
			if args != "close" {
				return errors.New("unsupported Injected buffer command")
			}
			return c.Input(id, "/close")
		case "nick":
			name = "irc:change-nick"
			payload = map[string]any{"serverId": server, "newNick": first}
		case "topic":
			name = "irc:set-topic"
			payload = map[string]any{"serverId": server, "channel": target, "topic": args}
		case "whois":
			name = "irc:whois"
			payload = map[string]any{"serverId": server, "nick": first}
		case "away":
			name = "irc:set-away"
			payload = map[string]any{"serverId": server, "message": args}
		case "connect", "upstream-connect":
			name = "irc:connect"
			c.mu.Lock()
			config := c.servers[server]
			c.mu.Unlock()
			var result any
			json.Unmarshal(config, &result)
			_, err := c.call(name, result, false)
			return err
		default:
			return errors.New("unsupported Injected command; use /join /part /query /msg /me /nick /topic /whois /away /connect")
		}
	}
	if chat && target == "@status" {
		return errors.New("select a channel or private buffer")
	}
	_, err := c.call(name, payload, false)
	if err != nil {
		return err
	}
	if chat {
		c.mu.Lock()
		if c.buffers[b.wire.ID] == b {
			data, _ := json.Marshal(map[string]any{"nick": own, "message": text, "timestamp": time.Now().UnixMilli(), "isAction": action, "irkkiLocalEcho": true})
			var value map[string]json.RawMessage
			json.Unmarshal(data, &value)
			if line, added := c.line(b, value, false); added {
				c.queue(wireResponse("line", b.wire.ID, line, "buffer_line_added"))
			}
		}
		c.mu.Unlock()
	}
	return nil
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
	server, target, kind := b.server, b.target, b.wire.Local["type"]
	c.mu.Unlock()
	if kind == "server" || strings.HasPrefix(target, "@") {
		return nil
	}
	if c.apiOnly {
		return c.apiTyping(server, target, state)
	}
	return c.send(event("irc:send-typing", map[string]any{"serverId": server, "target": target, "state": state}, 0, false))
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
	if numeric && len(params) > 1 {
		params = params[1:] // the first parameter is our own nickname
	}
	text := strings.TrimSpace(strings.Join(params, " "))
	if command == "372" || command == "375" {
		text = strings.TrimPrefix(text, "- ")
	}
	if text == "" {
		return
	}
	switch command {
	case "001", "002", "003", "004", "005", "372", "375", "376", "ERROR":
	default:
		text = command + " " + text
	}
	if b := c.open(server, "@status"); b != nil {
		c.eventLine(b, "irc_"+strings.ToLower(command), text, v)
	}
}
