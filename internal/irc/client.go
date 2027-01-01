// Package irc implements an IRC client independent of any GUI, with explicit
// TLS/plain selection and an optional supplied transport.
package irc

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/otr"
)

type Message struct {
	Prefix, Command string
	Params          []string
	Tags            map[string]string
}

func Parse(line string) (Message, error) {
	var m Message
	if strings.HasPrefix(line, "@") {
		raw, rest, found := strings.Cut(line[1:], " ")
		if !found {
			return m, errors.New("tags without command")
		}
		m.Tags = parseTags(raw)
		line = rest
	}
	if strings.HasPrefix(line, ":") {
		m.Prefix, line, _ = strings.Cut(line[1:], " ")
	}
	// Spaces inside the trailing parameter are part of the message, including
	// background-coloured cells at the right edge of a banner.
	line = strings.TrimLeft(strings.TrimRight(line, "\r\n"), " ")
	if line == "" {
		return m, errors.New("missing command")
	}
	m.Command, line, _ = strings.Cut(line, " ")
	m.Command = strings.ToUpper(m.Command)
	for line != "" {
		line = strings.TrimLeft(line, " ")
		if line == "" {
			break
		}
		if line[0] == ':' {
			m.Params = append(m.Params, line[1:])
			break
		}
		var p string
		p, line, _ = strings.Cut(line, " ")
		m.Params = append(m.Params, p)
	}
	return m, nil
}
func (m Message) Nick() string { n, _, _ := strings.Cut(m.Prefix, "!"); return n }

type Config struct {
	Debugf                                                func(string, ...any)
	Plain                                                 bool
	DialContext                                           func(context.Context, string, string) (net.Conn, error)
	TLSConfig                                             *tls.Config
	Address, Nick, User, RealName, SASLUser, SASLPassword string
	ServerPassword, Bouncer, BindNetwork                  string
	// OTRAccount is the stable profile ID. Empty disables OTR integration.
	OTRAccount string
}
type Event struct {
	Message  Message
	Netsplit bool
	History  *HistoryBatch
	Err      error
	Status   string
	// StatusPeer is the person a status line is about, when it belongs in their
	// conversation rather than the Server buffer. OTR notices use it.
	StatusPeer string
}

// Latency returns the latest keepalive round trip, or zero before the first reply.
func (c *Client) Latency() time.Duration { return time.Duration(c.latency.Load()) }

type Client struct {
	pings                                pingWindow
	lastReply                            atomic.Int64
	latency                              atomic.Int64
	otrWireMu                            sync.Mutex
	otrWireAt                            time.Time
	otrWireEvery                         time.Duration
	otr                                  *otr.Account
	otrJoin                              otr.Joiner
	closeOnce                            sync.Once
	gone                                 chan struct{} // closed when Run returns
	closeErr                             error
	monitorSupported, monitorReady, whox bool
	monitorLimit                         int
	monitored                            map[string]string
	monitorSent                          map[string]bool
	conn                                 net.Conn
	mu                                   sync.Mutex
	auth                                 *authState
	capMu                                sync.RWMutex
	ownPrefix                            string // our nick!user@host as the server shows it, once seen
	caps                                 *capState
	nick                                 string
	config                               Config
	batches                              batchTracker
	historyLimit                         int
	heartbeatInterval, heartbeatTimeout  time.Duration
	referenceTypes                       []string
}

func token(s string) bool { return s != "" && !strings.ContainsAny(s, " \r\n\x00:") }
func Connect(ctx context.Context, cfg Config) (*Client, error) {
	if !token(cfg.Nick) || !token(cfg.User) || strings.ContainsAny(cfg.RealName, "\r\n\x00") {
		return nil, errors.New("invalid identity")
	}
	if strings.ContainsAny(cfg.ServerPassword, "\r\n\x00") || (cfg.BindNetwork != "" && !token(cfg.BindNetwork)) {
		return nil, errors.New("invalid bouncer credentials or network")
	}
	if err := validateAuth(cfg); err != nil {
		return nil, err
	}
	host, _, err := net.SplitHostPort(cfg.Address)
	if err != nil {
		return nil, fmt.Errorf("address must be host:port: %w", err)
	}
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if cfg.TLSConfig != nil {
		tlsConfig = cfg.TLSConfig.Clone()
		certpin.Harden(tlsConfig)
		if tlsConfig.ServerName == "" {
			tlsConfig.ServerName = host
		}
		tlsConfig.MinVersion = max(tls.VersionTLS12, tlsConfig.MinVersion)
	}
	dial := cfg.DialContext
	if dial == nil {
		dial = (&net.Dialer{Timeout: 15 * time.Second}).DialContext
	}
	raw, err := dial(ctx, "tcp", cfg.Address)
	if err != nil {
		return nil, err
	}
	var conn net.Conn = raw
	if !cfg.Plain {
		secure := tls.Client(raw, tlsConfig)
		handshake, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		err = secure.HandshakeContext(handshake)
		if err != nil {
			raw.Close()
			return nil, err
		}
		conn = secure
	}
	c := &Client{conn: conn, gone: make(chan struct{})}
	if cfg.OTRAccount != "" {
		c.otrWireEvery = 200 * time.Millisecond
		c.otr, err = newOTRAccount(cfg)
		if err != nil {
			conn.Close()
			return nil, err
		}
	}
	if err = c.register(cfg); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}
func (c *Client) register(cfg Config) error {
	c.nick = cfg.Nick
	c.config = cfg
	c.config.SASLPassword = ""
	c.config.ServerPassword = ""
	c.caps = newCapState()
	if cfg.SASLUser != "" {
		c.auth = &authState{user: cfg.SASLUser, password: cfg.SASLPassword}
	}
	if cfg.ServerPassword != "" {
		if err := c.write("PASS :" + cfg.ServerPassword); err != nil {
			return err
		}
	}
	if err := c.write("CAP LS 302"); err != nil {
		return err
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(45 * time.Second))
	if err := c.write("NICK " + cfg.Nick); err != nil {
		return err
	}
	return c.write("USER " + cfg.User + " 0 * :" + cfg.RealName)
}
func (c *Client) write(line string) error {
	if strings.ContainsAny(line, "\r\n\x00") || len(line) > 510 {
		return errors.New("invalid or oversized IRC line (maximum 510 bytes)")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	_, err := fmt.Fprintf(c.conn, "%s\r\n", line)
	return err
}
func (c *Client) Join(channel string) error { return c.JoinKey(channel, "") }

// JoinKey joins channel with a key (+k). Several channels and keys may be given
// as comma-separated lists, in the same order, as JOIN itself takes them.
func (c *Client) JoinKey(channel, key string) error {
	if !token(channel) || !strings.ContainsAny(channel[:1], "#&") {
		return errors.New("invalid channel")
	}
	if key == "" {
		return c.write("JOIN " + channel)
	}
	if strings.ContainsAny(key, " \r\n\x00") {
		return errors.New("invalid channel key")
	}
	return c.write("JOIN " + channel + " " + key)
}
func (c *Client) Privmsg(target, text string) error {
	_, err := c.SendChat(target, text, false)
	return err
}

// SendChat snapshots echo support at the actual serialized write. Holding the
// capability read lock prevents a concurrent CAP DEL from changing the send's
// echo policy between selection and writing.
func (c *Client) SendChat(target, text string, action bool) (bool, error) {
	parts, err := c.ChatParts(target, text, action)
	if err != nil {
		return false, err
	}
	if handled, echo, err := c.sendOTR(target, text, action, parts); handled {
		return echo, err
	}
	return c.sendPlainChat(target, parts, action)
}

func (c *Client) sendPlainChat(target string, parts []string, action bool) (bool, error) {
	c.capMu.RLock()
	defer c.capMu.RUnlock()
	echo := c.caps != nil && c.caps.enabled["echo-message"]
	for _, part := range parts {
		if action {
			part = "\x01ACTION " + part + "\x01"
		}
		if err := c.write("PRIVMSG " + target + " :" + part); err != nil {
			return echo, err
		}
	}
	return echo, nil
}
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		c.closeErr = c.conn.Close()
		if c.otr != nil {
			c.otr.Close()
		}
	})
	return c.closeErr
}

// Quit says goodbye and returns a channel that is closed once the server has
// hung up, so the nickname is free again. Don't wait on it for long.
func (c *Client) Quit(reason string) <-chan struct{} {
	if err := c.write("QUIT :" + reason); err != nil || c.gone == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return c.gone
}

// Run owns reads. The caller must consume events; cancellation closes the socket
// and also releases a producer blocked on event delivery. Events closes on return.
func (c *Client) Run(ctx context.Context, events chan<- Event) {
	if c.gone != nil {
		defer close(c.gone)
	}
	defer close(events)
	defer c.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			c.Close()
		case <-done:
		}
	}()
	emit := func(e Event) bool {
		select {
		case events <- e:
			return true
		case <-ctx.Done():
			return false
		}
	}
	interval, timeout := c.heartbeatInterval, c.heartbeatTimeout
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	registered := make(chan struct{})
	ready := false
	var sent atomic.Pointer[time.Time]
	pingToken := fmt.Sprintf("irkki-%d", time.Now().UnixNano())
	go func() {
		select {
		case <-registered:
		case <-done:
			return
		case <-ctx.Done():
			return
		}
		ticker := time.NewTicker(min(interval, time.Second))
		lastPing := time.Now()
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if c.otr != nil {
					_ = c.otr.Poll(c.writeOTR)
				}
				if now.Sub(lastPing) < interval {
					continue
				}
				lastPing = now
				stamp := time.Now()
				if sent.Swap(&stamp) != nil {
					c.pings.add(PingSample{At: stamp, Missed: true})
				}
				if err := c.write("PING :" + pingToken); err != nil {
					c.Close()
					return
				}
			}
		}
	}()
	scanner := bufio.NewScanner(c.conn)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	for scanner.Scan() {
		m, err := Parse(scanner.Text())
		if err != nil {
			if c.config.Debugf != nil {
				c.config.Debugf("ignored malformed IRC message: %v", err)
			}
			continue
		}
		c.lastReply.Store(time.Now().UnixNano())
		delete(m.Tags, otr.LockTag) // only our own OTR layer may say a line was encrypted
		if ready {
			_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
		}
		if m.Command == "ERROR" {
			emit(Event{Err: fmt.Errorf("server closed the connection: %s", strings.Join(m.Params, " "))})
			return
		}
		if m.Command == "PONG" && len(m.Params) > 0 && m.Params[len(m.Params)-1] == pingToken {
			if start := sent.Swap(nil); start != nil {
				now := time.Now()
				// A coarse clock, as on Windows, can measure a fast round
				// trip as zero, which Latency reports as no reply yet.
				rtt := max(now.Sub(*start), time.Nanosecond)
				c.latency.Store(int64(rtt))
				c.pings.add(PingSample{At: now, RTT: rtt})
			}
			continue
		}
		if m.Command == "PING" && len(m.Params) > 0 {
			if err = c.write("PONG :" + m.Params[len(m.Params)-1]); err != nil {
				emit(Event{Err: err})
				return
			}
			continue
		}
		if handled, err := c.capMessage(m); err != nil {
			emit(Event{Err: err})
			return
		} else if handled {
			continue
		}
		if handled, err := c.authMessage(m); err != nil {
			emit(Event{Err: err})
			return
		} else if handled {
			continue
		}

		if m.Command == "FAIL" && len(m.Params) > 2 && m.Params[0] == "BOUNCER" && m.Params[2] == "BIND" {
			emit(Event{Err: &AuthError{Reason: "bouncer rejected network binding"}})
			return
		}
		if m.Command == "464" && c.config.Bouncer == "znc" {
			emit(Event{Err: &AuthError{Reason: "ZNC rejected the account username or password"}})
			return
		}
		if m.Command == "005" {
			c.supportMessage(m)
			if err := c.flushMonitor(); err != nil {
				emit(Event{Status: err.Error()})
			}
		}
		if handled, history, err := c.batches.apply(m); err != nil {
			emit(Event{Err: err})
			return
		} else if handled {
			if m.Command == "BATCH" && len(m.Params) >= 2 && strings.HasPrefix(m.Params[0], "+") && m.Params[1] == "netsplit" && m.Tags["batch"] == "" && !emit(Event{Netsplit: true}) {
				return
			}
			if history != nil && !emit(Event{History: history}) {
				return
			}
			continue
		}
		if m.Command == "001" && len(m.Params) > 0 {
			c.capMu.Lock()
			c.nick = m.Params[0]
			c.monitorReady = true
			c.capMu.Unlock()
			if err := c.flushMonitor(); err != nil {
				emit(Event{Status: err.Error()})
			}
		}
		if m.Command == "NICK" && len(m.Params) > 0 {
			c.capMu.Lock()
			if strings.EqualFold(m.Nick(), c.nick) {
				c.nick = m.Params[0]
			}
			c.capMu.Unlock()
		}
		c.learnPrefix(m)
		if m.Command == "JOIN" && strings.EqualFold(m.Nick(), c.nick) && len(m.Params) > 0 && token(m.Params[0]) && (c.HasCapability("away-notify") || c.hasWHOX()) {
			c.capMu.RLock()
			whox := c.whox
			c.capMu.RUnlock()
			query := "WHO " + m.Params[0]
			if whox {
				query += " %tcuhnfa,152"
			}
			if err := c.write(query); err != nil {
				emit(Event{Err: err})
				return
			}
		}
		if m.Command == "001" {
			_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
			if !ready {
				ready = true
				close(registered)
			}
		}
		if m.Command == "NICK" && len(m.Params) > 0 && c.otr != nil {
			if err = c.otr.Rename(m.Nick(), m.Params[0]); err != nil {
				emit(Event{Err: err})
				return
			}
		}
		if len(m.Params) > 0 && (m.Command == "001" || m.Command == "NICK") && c.otr != nil {
			c.capMu.RLock()
			currentNick := c.nick
			c.capMu.RUnlock()
			c.otr.SetNick(currentNick)
		}
		var notices []string
		var drop bool
		m, notices, drop = c.receiveOTR(m)
		for _, notice := range otrNotices(m.Nick(), notices) {
			if !emit(notice) {
				return
			}
		}
		if drop {
			continue
		}
		if !emit(Event{Message: m}) {
			return
		}
	}
	if ctx.Err() == nil {
		err := scanner.Err()
		if timeout, ok := err.(net.Error); ok && timeout.Timeout() && sent.Swap(nil) != nil {
			c.pings.add(PingSample{At: time.Now(), Missed: true})
		}
		if err == nil {
			err = errors.New("server closed the connection")
		}
		emit(Event{Err: err})
	}
}
