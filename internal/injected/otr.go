package injected

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

// otrFrameLimit is the longest text one Injected message may carry whole. The
// API takes 400 bytes, but the backend cuts what it relays to IRC at 350 and
// sends the rest as a second message, which splits a frame in two.
const otrFrameLimit = 350

// otrTag marks the status lines OTR adds to a conversation. They are neither
// chat nor join/part noise, so they stay visible and don't count as unread.
const otrTag = "irkki_otr"

// otrState is the encryption for one network of an Injected account. Every
// network has its own nickname space, so each gets its own keys and contacts.
type otrState struct {
	acct *otr.Account
	nick string

	mu       sync.Mutex
	required map[string]bool // folded peers that need encryption
	loaded   bool            // required is a full copy of the policy
	jobs     []func()
	wake     chan struct{}
}

// otrDir is where one network's keys and contacts live. It depends on the API
// address, the account and the network, so two Injected accounts never share.
func (c *Client) otrDir(server string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	base := ""
	if c.api != nil {
		base = strings.ToLower(c.api.base)
	}
	key := sha256.Sum256([]byte("injected\x00" + base + "\x00" + strings.ToLower(c.accountName) + "\x00" + server))
	return filepath.Join(dir, "irkki", "otr", fmt.Sprintf("injected-%x", key)), nil
}

// otrFor returns the encryption for a network, creating it on first use.
func (c *Client) otrFor(server, nick string) (*otrState, error) {
	c.otrMu.Lock()
	defer c.otrMu.Unlock()
	if st := c.otrs[server]; st != nil {
		return st, nil
	}
	dir, err := c.otrDir(server)
	if err != nil {
		return nil, err
	}
	st := &otrState{
		acct:     otr.New(dir, nick),
		nick:     nick,
		required: map[string]bool{},
		wake:     make(chan struct{}, 1),
	}
	if c.otrs == nil {
		c.otrs = map[string]*otrState{}
	}
	c.otrs[server] = st
	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	st.enqueue(st.load)
	go st.run(ctx, c.writeOTR(server, st))
	return st, nil
}

// run executes queued jobs in order, so the fragments of one handshake are
// never reordered, and polls libotr so stale keys are cleaned up while idle.
func (st *otrState) run(ctx context.Context, write func(string, string) error) {
	defer st.acct.Close()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		for {
			st.mu.Lock()
			if len(st.jobs) == 0 {
				st.mu.Unlock()
				break
			}
			job := st.jobs[0]
			st.jobs = st.jobs[1:]
			st.mu.Unlock()
			job()
			if ctx.Err() != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-st.wake:
		case <-tick.C:
			_ = st.acct.Poll(write)
		}
	}
}

// enqueue never blocks: handle() holds the client lock when it calls this.
func (st *otrState) enqueue(job func()) bool {
	st.mu.Lock()
	if len(st.jobs) >= 4096 {
		st.mu.Unlock()
		return false
	}
	st.jobs = append(st.jobs, job)
	st.mu.Unlock()
	select {
	case st.wake <- struct{}{}:
	default:
	}
	return true
}

// load reads the whole policy. Until it has, nothing is known about anyone,
// so incoming messages go through the worker instead of being guessed at.
func (st *otrState) load() {
	p, err := st.acct.Protected()
	if err != nil {
		return // stay unknown: every message keeps taking the checked path
	}
	st.mu.Lock()
	st.required, st.loaded = p, true
	st.mu.Unlock()
}

func (st *otrState) cached(peer string) (required, known bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.required[otr.Fold(peer)], st.loaded
}

func (st *otrState) remember(peer string, required bool) {
	st.mu.Lock()
	if required {
		st.required[otr.Fold(peer)] = true
	} else {
		delete(st.required, otr.Fold(peer))
	}
	st.mu.Unlock()
}

// refresh rereads one contact's policy after a control or a rename. A policy
// that can't be read counts as protected.
func (st *otrState) refresh(peer string) {
	required, _ := st.acct.Required(peer)
	st.remember(peer, required)
}

// check reads the policy and caches it. A failure reads as "required" so a
// broken policy file never lets plaintext through.
func (st *otrState) check(peer string) (bool, error) {
	required, err := st.acct.Required(peer)
	if err == nil {
		st.remember(peer, required)
	}
	return required, err
}

// otrBudget is the room one OTR frame has. IRC allows 510 bytes per line,
// minus the prefix the server adds and the PRIVMSG framing, and Injected
// accepts at most 400 bytes of message text.
func otrBudget(nick, peer string) int { return frameBudget(nick, "", peer) }

// frameBudget is otrBudget once our real hostmask is known. Until then it
// assumes the longest one a server allows, which leaves about 140 bytes a frame
// and turns a handshake into dozens of paced API calls.
func frameBudget(nick, own, peer string) int {
	prefix := 1 + max(64, len(nick)) + 1 + 32 + 1 + 253 + 1
	if own != "" {
		prefix = min(prefix, otr.PrefixRoom(own))
	}
	return min(otrFrameLimit, 510-prefix-len("PRIVMSG "+peer+" :"))
}

// budget is the frame size for one conversation on one network.
func (c *Client) budget(server, nick, peer string) int {
	c.otrMu.Lock()
	own := c.ownPrefix[server]
	c.otrMu.Unlock()
	return frameBudget(nick, own, peer)
}

// learnPrefix keeps our own nick!user@host from any raw line the server sent
// with us as the sender, such as our own join or nick change.
func (c *Client) learnPrefix(server string, v map[string]json.RawMessage) {
	m, err := irc.Parse(str(v, "line"))
	if err != nil {
		return
	}
	own := c.nicks[server]
	prefix := m.Prefix
	if m.Command == "302" && len(m.Params) > 1 {
		// The answer to our USERHOST: "nick=+user@host", nick starred for an oper.
		words := strings.Fields(m.Params[len(m.Params)-1])
		if len(words) == 0 {
			return
		}
		who, rest, ok := strings.Cut(words[0], "=")
		if !ok || len(rest) < 2 {
			return
		}
		prefix = strings.TrimSuffix(who, "*") + "!" + rest[1:]
	}
	if !strings.Contains(prefix, "!") || !strings.Contains(prefix, "@") || strings.ContainsAny(prefix, " \r\n") {
		return
	}
	if own == "" || fold(prefix[:strings.Index(prefix, "!")]) != fold(own) {
		return
	}
	c.otrMu.Lock()
	defer c.otrMu.Unlock()
	if c.ownPrefix == nil {
		c.ownPrefix = map[string]string{}
	}
	c.ownPrefix[server] = prefix
}

// knowPrefix makes sure we know our own hostmask before a handshake sizes its
// frames, asking the server once if nothing has shown it yet. It waits a couple
// of seconds at most and then carries on with the safe size, because a slow
// answer is better than a stuck handshake. It runs on the account's worker.
func (c *Client) knowPrefix(server, nick string) {
	c.otrMu.Lock()
	known := c.ownPrefix[server] != ""
	ask := !known && !c.prefixAsked[server]
	if ask {
		if c.prefixAsked == nil {
			c.prefixAsked = map[string]bool{}
		}
		c.prefixAsked[server] = true
	}
	c.otrMu.Unlock()
	if known || !ask {
		return
	}
	if c.api != nil && nick != "" {
		err := c.apiSend("/api/v1/networks/"+url.PathEscape(server)+"/raw", map[string]any{"line": "USERHOST " + nick})
		core.Debugf("otr asked for our hostmask on %s: %v", server, err)
	}
	for until := time.Now().Add(2 * time.Second); time.Now().Before(until); time.Sleep(25 * time.Millisecond) {
		c.otrMu.Lock()
		got := c.ownPrefix[server] != ""
		c.otrMu.Unlock()
		if got {
			core.Debugf("otr learned our hostmask on %s", server)
			return
		}
	}
	core.Debugf("otr: no hostmask learned on %s, keeping short frames", server)
}

// writeOTR sends one protocol frame. It waits for a rate-limit slot rather
// than dropping: a handshake missing a fragment can't finish.
func (c *Client) writeOTR(server string, st *otrState) func(peer, text string) error {
	return func(peer, text string) error {
		st.mu.Lock()
		nick := st.nick
		st.mu.Unlock()
		if !otr.Peer(peer) || !otr.IsFrame(text) || len(text) > c.budget(server, nick, peer) {
			return errors.New("invalid OTR frame")
		}
		// request() retries a rate-limited call once. A handshake can't lose a
		// frame, so keep going until the server takes it or the client closes.
		for attempt := 0; ; attempt++ {
			core.Debugf("otr send peer=%s len=%d kind=%s attempt=%d", peer, len(text), otr.FrameKind(text), attempt)
			err := c.apiSend("/api/v1/networks/"+url.PathEscape(server)+"/messages", map[string]any{"target": peer, "text": text})
			if err != nil {
				core.Debugf("otr send failed peer=%s: %v", peer, err)
			}
			var limited *apiError
			if err == nil || !errors.As(err, &limited) || limited.status != http.StatusTooManyRequests || attempt >= 20 {
				return err
			}
		}
	}
}

// sendPrivate puts a message to one person through OTR. When they require
// encryption the text only ever leaves as OTR frames, or not at all. plain
// runs only when the policy allows plaintext.
func (c *Client) sendPrivate(server, nick, peer, text string, action bool, plain func() error) error {
	st, err := c.otrFor(server, nick)
	if err != nil {
		return err
	}
	payload := text
	if action {
		payload = "\x01ACTION " + text + "\x01"
	}
	handled, err := st.acct.Send(peer, payload, c.budget(server, nick, peer), c.writeOTR(server, st), plain)
	if handled && err == nil {
		c.mu.Lock()
		c.echoPrivate(server, peer, nick, text, action)
		c.mu.Unlock()
	}
	return err
}

// echoPrivate shows our own encrypted message. The server only ever saw the
// ciphertext, so its echo is dropped and this is the line the user reads.
// The caller holds c.mu.
func (c *Client) echoPrivate(server, peer, nick, text string, action bool) {
	b := c.open(server, peer)
	if b == nil {
		return
	}
	v := map[string]json.RawMessage{
		"nick": mustJSON(nick), "message": mustJSON(text), "channel": mustJSON(peer),
		"self": mustJSON(true), "isAction": mustJSON(action), lockField: mustJSON(string(otr.LockVerified)),
	}
	if line, added := c.line(b, v, false); added {
		c.queue(wireResponse("line", b.wire.ID, line, "buffer_line_added"))
	}
}

// refuseIfRequired stops a plaintext path (notices, raw lines) from reaching
// someone who requires encryption.
func (c *Client) refuseIfRequired(server, nick, peer string) error {
	if !otr.Peer(peer) {
		return nil
	}
	st, err := c.otrFor(server, nick)
	if err != nil {
		return err
	}
	required, err := st.check(peer)
	if err != nil {
		return err
	}
	if required {
		return errors.New("OTR is required for " + peer + "; this would be sent as plaintext")
	}
	return nil
}

// guardRaw refuses a raw PRIVMSG or NOTICE to a protected peer.
func (c *Client) guardRaw(server, nick, line string) error {
	rest := strings.TrimSpace(line)
	if strings.HasPrefix(rest, "@") {
		_, rest, _ = strings.Cut(rest, " ")
		rest = strings.TrimSpace(rest)
	}
	if strings.HasPrefix(rest, ":") {
		_, rest, _ = strings.Cut(rest, " ")
		rest = strings.TrimSpace(rest)
	}
	command, rest, _ := strings.Cut(rest, " ")
	switch strings.ToUpper(command) {
	case "PRIVMSG", "NOTICE", "CPRIVMSG", "CNOTICE":
	default:
		return nil
	}
	targets, _, _ := strings.Cut(strings.TrimSpace(rest), " ")
	for _, peer := range strings.Split(targets, ",") {
		if err := c.refuseIfRequired(server, nick, peer); err != nil {
			return err
		}
	}
	return nil
}

func isChannelName(target string) bool {
	return target != "" && strings.ContainsAny(target[:1], "#&!+")
}

// otrIntercept looks at an incoming message before it becomes a line. It
// returns true when it took the message: dropped, or queued for the worker.
// The caller holds c.mu, so nothing here may wait on libotr or the disk.
func (c *Client) otrIntercept(server, target string, v map[string]json.RawMessage) bool {
	if target == "" || target[0] == '@' || isChannelName(target) || !otr.Peer(target) {
		return false
	}
	sender := str(v, "nick")
	text := str(v, "message")
	own := fold(sender) == fold(c.nicks[server])
	var self bool
	_ = json.Unmarshal(v["self"], &self)
	own = own || self
	protocol := otr.IsFrame(text)
	if own {
		return protocol // ciphertext echoes never replace the plaintext we showed
	}
	if !otr.Peer(sender) {
		return false
	}
	// A frame the backend cut in two lines is put back together first.
	if joined, wait := c.otrJoin.Join(sender, text, time.Now()); wait {
		return true
	} else if joined != text {
		text = joined
		v["message"] = mustJSON(joined)
		protocol = true
	}
	if protocol {
		// The same frame can arrive more than once (live and raw, or a
		// reconnect replay). Feeding libotr a duplicate only makes it complain.
		key := fold(sender) + "\x00" + text
		now := time.Now()
		if at, dup := c.otrSeen[key]; dup && now.Sub(at) < 30*time.Second {
			return true
		}
		if c.otrSeen == nil {
			c.otrSeen = map[string]time.Time{}
		}
		if len(c.otrSeen) > 512 {
			for k, at := range c.otrSeen {
				if now.Sub(at) > 30*time.Second {
					delete(c.otrSeen, k)
				}
			}
		}
		c.otrSeen[key] = now
		// A replayed handshake must not disturb a live session.
		if time.Since(timestamp(v)) > time.Minute {
			v["message"] = mustJSON(otrHistoryNote)
			return false
		}
	}
	st, err := c.otrFor(server, c.nicks[server])
	if err != nil {
		if protocol {
			v["message"] = mustJSON("[OTR unavailable: " + err.Error() + "]")
		}
		return false
	}
	if !protocol {
		required, known := st.cached(sender)
		if known {
			if required {
				v[lockField] = mustJSON(string(otr.LockPlain))
			}
			return false
		}
	}
	nick := c.nicks[server]
	queued := st.enqueue(func() { c.otrIncoming(server, target, sender, nick, st, v, protocol) })
	if !queued {
		v["message"] = mustJSON("[OTR queue is full: message dropped]")
		return false
	}
	return true
}

// lockField carries the padlock state on an event we built ourselves. Anything
// the server sends under that name is discarded first.
const lockField = "irkki_lock"

const otrHistoryNote = "[OTR history: ciphertext cannot be replayed]"

// injectedEncryptedNote stands in for a chat encrypted with Injected's own
// scheme. Its keys stay on the user's devices, so an API client can't read it.
const injectedEncryptedNote = "[Injected encrypted chat: open it in an Injected app to read it]"

// otrIncoming runs on the account's worker. It may wait on key generation or
// the disk, then takes the client lock to show the result.
func (c *Client) otrIncoming(server, target, sender, nick string, st *otrState, v map[string]json.RawMessage, protocol bool) {
	text := str(v, "message")
	var plain string
	var notices []string
	var err error
	lock := otr.LockNone
	if protocol {
		core.Debugf("otr recv peer=%s len=%d kind=%s", sender, len(text), otr.FrameKind(text))
		c.knowPrefix(server, nick)
		plain, notices, err = st.acct.Receive(sender, text, c.budget(server, nick, sender), c.writeOTR(server, st))
		core.Debugf("otr handled peer=%s err=%v notices=%q decrypted=%t", sender, err, notices, plain != "")
		st.refresh(sender) // a request we accepted just made this contact required
		if err == nil && plain != "" {
			if lock = st.acct.Trust(sender); lock == otr.LockNone {
				lock = otr.LockUnverified // it decrypted, so never present it as plain
			}
		}
	} else {
		var required bool
		required, err = st.check(sender)
		plain = text
		if required {
			lock = otr.LockPlain
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.open(server, target)
	if b == nil {
		return
	}
	for _, notice := range notices {
		c.eventLine(b, otrTag, "[OTR] "+cleanOTR(notice), v)
		if strings.Contains(notice, "UNVERIFIED") && strings.Contains(notice, "peer fingerprint") {
			c.eventLine(b, otrTag, "[OTR] The session is encrypted but "+sender+" is not verified, so your messages are held. Check their fingerprint with them another way, then run /otr verify <their fingerprint>.", v)
		}
	}
	if err != nil {
		c.eventLine(b, otrTag, "OTR: "+cleanOTR(err.Error()), v)
		return
	}
	if plain == "" {
		return
	}
	if protocol {
		switch {
		case strings.HasPrefix(plain, "\x01ACTION ") && strings.HasSuffix(plain, "\x01"):
			plain = strings.TrimSuffix(strings.TrimPrefix(plain, "\x01ACTION "), "\x01")
			v["isAction"] = mustJSON(true)
		case strings.ContainsRune(plain, '\x01'):
			c.eventLine(b, otrTag, "OTR: unsupported encrypted CTCP was discarded", v)
			return
		}
	}
	v["message"] = mustJSON(plain)
	if lock != otr.LockNone {
		v[lockField] = mustJSON(string(lock))
	}
	c.deliverMessage(b, v)
}

func cleanOTR(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// otrNick tells the account about a nickname change. Trust never moves to the
// new name: a protected contact who renames needs a fresh session. The new
// name is protected at once, before the worker has run, so a message sent
// right after the rename can't go out as plaintext. The caller holds c.mu.
func (c *Client) otrNick(server, old, next string) {
	own := fold(old) == fold(c.nicks[server])
	st, err := c.otrFor(server, c.nicks[server])
	if err != nil {
		return
	}
	if own {
		st.mu.Lock()
		st.nick = next
		st.mu.Unlock()
		st.enqueue(func() { st.acct.SetNick(next) })
		return
	}
	if required, known := st.cached(old); known && required {
		st.acct.Require(next)
		st.remember(next, true)
	}
	st.enqueue(func() {
		if err := st.acct.Rename(old, next); err != nil {
			c.emitError(errors.New("OTR: " + err.Error()))
		}
		st.refresh(next)
	})
}

// privateRef is what a private conversation's encryption calls need to know,
// kept apart from the buffers so the window can ask while mu is held.
type privateRef struct{ server, peer, nick string }

// OTRRequire blocks plaintext to a person immediately, before the worker
// starts the handshake. It never takes the client lock, so a window may call it.
func (c *Client) OTRRequire(id relay.ID) {
	v, ok := c.privates.Load(id)
	if !ok {
		return
	}
	ref := v.(privateRef)
	if st, err := c.otrFor(ref.server, ref.nick); err == nil {
		st.acct.Require(ref.peer)
		st.remember(ref.peer, true)
	}
}

// OTRSession is the state of the session in a private conversation, for its
// header and the buffer list. Like the direct IRC client's it never waits for
// the engine or the client lock; known is false before any negotiation.
func (c *Client) OTRSession(id relay.ID) (otr.Lock, bool) {
	v, ok := c.privates.Load(id)
	if !ok {
		return otr.LockNone, false
	}
	ref := v.(privateRef)
	c.otrMu.Lock()
	st := c.otrs[ref.server]
	c.otrMu.Unlock()
	if st == nil {
		return otr.LockNone, false
	}
	return st.acct.Session(ref.peer)
}

// OTRControl runs /otr start, stop, off, status or verify for one private
// buffer. It waits on key generation and rate limits, so call it off the UI.
func (c *Client) OTRControl(id relay.ID, operation, fingerprint string) ([]string, error) {
	server, peer, nick, ok := c.otrPeer(id)
	if !ok {
		return nil, errors.New("OTR works in private conversations only")
	}
	if !c.APIScopeAllowed("send") {
		return nil, errors.New("this Injected token cannot send, so OTR cannot run")
	}
	st, err := c.otrFor(server, nick)
	if err != nil {
		return nil, err
	}
	c.knowPrefix(server, nick)
	notices, err := st.acct.Control(operation, peer, fingerprint, c.budget(server, nick, peer), c.writeOTR(server, st))
	st.refresh(peer)
	return notices, err
}

func (c *Client) otrPeer(id relay.ID) (server, peer, nick string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.buffers[id]
	if b == nil || b.wire.Local["type"] != "private" || !otr.Peer(b.target) {
		return "", "", "", false
	}
	return b.server, b.target, c.nicks[b.server], true
}

// otrRaw handles a raw PRIVMSG line from the server. Only OTR frames addressed
// to us are taken; everything else already has its own event. It returns true
// when the line was an OTR frame. The caller holds c.mu.
func (c *Client) otrRaw(server string, v map[string]json.RawMessage) bool {
	m, err := irc.Parse(str(v, "line"))
	if err != nil || len(m.Params) < 2 || !otr.IsFrame(m.Params[1]) {
		return false
	}
	nick := m.Nick()
	own := c.nicks[server]
	if nick == "" || own == "" || fold(m.Params[0]) != fold(own) {
		core.Debugf("otr raw ignored: from=%q to=%q own=%q", nick, m.Params[0], own)
		return true // not for a private conversation with us
	}
	event := map[string]json.RawMessage{
		"serverId": mustJSON(server), "nick": mustJSON(nick), "channel": mustJSON(nick), "message": mustJSON(m.Params[1]),
	}
	if raw, ok := v["timestamp"]; ok {
		event["timestamp"] = raw
	} else if stamp := m.Tags["time"]; stamp != "" {
		event["timestamp"] = mustJSON(stamp)
	}
	if !c.otrIntercept(server, nick, event) {
		if b := c.open(server, nick); b != nil {
			c.deliverMessage(b, event) // a placeholder note, not the ciphertext
		}
	}
	return true
}

// OpenPlainQuery opens a private buffer without requesting a transcript.
// A browser must never inherit an existing OTR conversation or its policy.
// Call off the UI loop because checking the policy can touch disk.
func (c *Client) OpenPlainQuery(source relay.ID, peer string) error {
	if !c.APIScopeAllowed("send") || !otr.Peer(peer) {
		return errors.New("private chat unavailable")
	}
	c.mu.Lock()
	b := c.buffers[source]
	if b == nil || b.wire.Local["type"] != "channel" {
		c.mu.Unlock()
		return errors.New("channel unavailable")
	}
	server, nick := b.server, c.nicks[b.server]
	c.mu.Unlock()
	if err := c.refuseIfRequired(server, nick, peer); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buffers[source] != b || c.nicks[server] != nick || c.open(server, peer) == nil {
		return errors.New("private chat unavailable")
	}
	return nil
}
