package irc

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// HistoryBatch is emitted atomically, never through live message processing.
type HistoryBatch struct {
	Target, Kind string
	Messages     []Message
	Exhausted    bool
}
type batchNode struct {
	parent, root string
	history      *HistoryBatch
}
type batchTracker struct {
	nodes           map[string]*batchNode
	bytes, messages int
}

func (b *batchTracker) apply(m Message) (bool, *HistoryBatch, error) {
	if b.nodes == nil {
		b.nodes = map[string]*batchNode{}
	}
	if m.Command == "BATCH" {
		if len(m.Params) < 1 || len(m.Params[0]) < 2 {
			return true, nil, nil
		}
		id := m.Params[0][1:]
		switch m.Params[0][0] {
		case '+':
			if len(m.Params) < 2 {
				return true, nil, nil
			}
			if len(b.nodes) >= 64 || b.nodes[id] != nil {
				return true, nil, errors.New("invalid or excessive IRC batches")
			}
			node := &batchNode{parent: m.Tags["batch"]}
			if parent := b.nodes[node.parent]; parent != nil {
				node.root = parent.root
			}
			if node.root == "" && (m.Params[1] == "chathistory" || m.Params[1] == "znc.in/playback") {
				node.root = id
				node.history = &HistoryBatch{Kind: m.Params[1]}
				if len(m.Params) > 2 {
					node.history.Target = m.Params[2]
				}
				_, node.history.Exhausted = m.Tags["draft/chathistory-end"]
			}
			b.nodes[id] = node
		case '-':
			node := b.nodes[id]
			if node == nil {
				return true, nil, nil
			}
			delete(b.nodes, id)
			if node.history != nil {
				for key, child := range b.nodes {
					if child.root == id {
						delete(b.nodes, key)
					}
				}
				for _, msg := range node.history.Messages {
					b.messages--
					b.bytes -= messageBytes(msg)
				}
				return true, node.history, nil
			}
		}
		return true, nil, nil
	}
	if node := b.nodes[m.Tags["batch"]]; node != nil && node.root != "" {
		root := b.nodes[node.root]
		if root == nil || root.history == nil {
			return true, nil, nil
		}
		b.messages++
		b.bytes += messageBytes(m)
		if b.messages > 5000 || b.bytes > 8<<20 {
			return true, nil, errors.New("history batch exceeds client limits")
		}
		root.history.Messages = append(root.history.Messages, m)
		return true, nil, nil
	}
	return false, nil, nil
}
func messageBytes(m Message) int {
	n := len(m.Prefix) + len(m.Command)
	for _, p := range m.Params {
		n += len(p)
	}
	for k, v := range m.Tags {
		n += len(k) + len(v)
	}
	return n
}
func (c *Client) supportMessage(m Message) {
	c.capMu.Lock()
	defer c.capMu.Unlock()
	for _, p := range m.Params {
		if p == "WHOX" || strings.HasPrefix(p, "WHOX=") {
			c.whox = true
		}
		if p == "MONITOR" || strings.HasPrefix(p, "MONITOR=") {
			c.monitorSupported = true
			c.monitorLimit = -1
			if value, ok := strings.CutPrefix(p, "MONITOR="); ok {
				if n, e := strconv.Atoi(value); e == nil && n >= 0 {
					c.monitorLimit = n
				}
			}
		}
		if p == "-MONITOR" {
			c.monitorSupported = false
			c.monitorSent = map[string]bool{}
		}

		if value, ok := strings.CutPrefix(p, "CHATHISTORY="); ok {
			if n, err := strconv.Atoi(value); err == nil && n >= 0 {
				c.historyLimit = n
			}
		}
		if value, ok := strings.CutPrefix(p, "MSGREFTYPES="); ok {
			c.referenceTypes = strings.Split(value, ",")
		}
	}
}
func (c *Client) HasHistory() bool {
	return c.HasCapability("batch") && c.HasCapability("server-time") && (c.HasCapability("draft/chathistory") || c.HasCapability("chathistory"))
}
func (c *Client) HistoryReference(id string, at time.Time) (string, error) {
	c.capMu.RLock()
	defer c.capMu.RUnlock()
	types := c.referenceTypes
	if len(types) == 0 {
		types = []string{"msgid", "timestamp"}
	}
	for _, kind := range types {
		if kind == "msgid" && id != "" && !strings.ContainsAny(id, " \r\n\x00") {
			return "msgid=" + id, nil
		}
		if kind == "timestamp" && !at.IsZero() {
			return "timestamp=" + wireTime(at), nil
		}
	}
	return "", errors.New("server offers no usable history reference")
}
func wireTime(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05.000Z") }
func (c *Client) History(target, mode, reference string, limit int) error {
	if !c.HasHistory() {
		return errors.New("server does not support chat history")
	}
	if !token(target) || strings.ContainsAny(reference, " \r\n\x00") || (mode != "LATEST" && mode != "BEFORE") {
		return errors.New("invalid history request")
	}
	if reference == "" || (reference == "*" && mode != "LATEST") || (reference != "*" && !strings.HasPrefix(reference, "msgid=") && !strings.HasPrefix(reference, "timestamp=")) {
		return errors.New("invalid history reference")
	}
	c.capMu.RLock()
	maximum := c.historyLimit
	c.capMu.RUnlock()
	limit = max(1, min(limit, 500))
	if maximum > 0 {
		limit = min(limit, maximum)
	}
	return c.write(fmt.Sprintf("CHATHISTORY %s %s %s %d", mode, target, reference, limit))
}
func (c *Client) HistoryTargets() error {
	if !c.HasHistory() {
		return nil
	}
	c.capMu.RLock()
	limit := 20
	if c.historyLimit > 0 {
		limit = min(limit, c.historyLimit)
	}
	c.capMu.RUnlock()
	return c.write(fmt.Sprintf("CHATHISTORY TARGETS timestamp=1970-01-01T00:00:00.000Z timestamp=%s %d", wireTime(time.Now().Add(time.Minute)), limit))
}
func (c *Client) ReadMarker(target string, at time.Time) error {
	command := c.ReadCommand()
	if command == "" {
		return nil
	}
	if !token(target) {
		return errors.New("invalid read marker target")
	}
	if at.IsZero() {
		return c.write(command + " " + target)
	}
	return c.write(command + " " + target + " timestamp=" + wireTime(at))
}
func (c *Client) ReadCommand() string {
	if c.HasCapability("draft/read-marker") {
		return "MARKREAD"
	}
	if c.HasCapability("soju.im/read") {
		return "READ"
	}
	return ""
}
func (c *Client) BouncerNetworks() error {
	if !c.HasCapability("soju.im/bouncer-networks") && !c.HasCapability("draft/bouncer-networks") {
		return errors.New("network discovery unavailable")
	}
	return c.write("BOUNCER LISTNETWORKS")
}

// BouncerNetworksSync lists the networks and pings after the request, so the
// PONG that carries tokenID marks the end of the list.
func (c *Client) BouncerNetworksSync(tokenID string) error {
	if !token(tokenID) {
		return errors.New("invalid discovery token")
	}
	if err := c.BouncerNetworks(); err != nil {
		return err
	}
	return c.write("PING :" + tokenID)
}
func (c *Client) ZNCNetworks(tokenID string) error {
	if !token(tokenID) {
		return errors.New("invalid discovery token")
	}
	if err := c.Privmsg("*status", "ListNetworks"); err != nil {
		return err
	}
	return c.write("PING :" + tokenID)
}

// Playback asks ZNC to replay what it buffered after since, or everything it
// kept when since is zero. The PONG that carries tokenID marks the end of the
// replay: ZNC answers the PING only after the module has written its lines.
func (c *Client) Playback(since time.Time, tokenID string) error {
	if !c.HasCapability("znc.in/playback") {
		return nil
	}
	if !token(tokenID) {
		return errors.New("invalid playback token")
	}
	from := "0"
	if !since.IsZero() {
		// Seconds since the epoch, with a fraction for the milliseconds.
		ms := since.UnixMilli()
		from = fmt.Sprintf("%d.%03d", ms/1000, ms%1000)
	}
	// A module is not a person: the line must not go through OTR.
	if err := c.write("PRIVMSG *playback :PLAY * " + from); err != nil {
		return err
	}
	return c.write("PING :" + tokenID)
}

// BouncerAttributes use the same escaping as IRCv3 message tags.
func BouncerAttributes(raw string) map[string]string { return parseTags(raw) }
