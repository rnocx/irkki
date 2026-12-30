// Package otr owns OTR policy independently of Lua script lifetimes.
package otr

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gofrs/flock"
)

var ErrUnavailable = errors.New("OTR is unavailable in this build; use CGO_ENABLED=1 with -tags libotr")

type packet struct {
	kind       int
	peer, text string
}
type driver interface {
	run(op, peer, text string, budget int) ([]packet, error)
	close()
}

// Account uses one identity per connection profile and IRC account. Keys never
// enter Lua. Sessions are deliberately not restored after reconnecting.
type Account struct {
	nick    string
	pending sync.Map // starts requested by Lua, protected before asynchronous work begins
	mu      sync.Mutex
	dir     string
	engine  driver
	lock    *flock.Flock
	closed  bool
	// shown is the peer fingerprint last reported to the user, per contact. trust
	// verifies exactly this one, so a key that changed since it was displayed
	// still fails the engine's match check.
	shown map[string]string
	// stopped holds the contacts whose session the user ended with /otr stop.
	// Chat to them goes out as plaintext and is shown with the open padlock,
	// while notices and raw lines stay blocked. It is kept in memory only, so
	// after a restart a required contact is blocked again until stopped anew.
	stopped map[string]bool
	// allowed counts the stop and off operations, each of which lets plaintext
	// out. It is read without mu, which a handshake can hold for a long time.
	allowed atomic.Uint64
	// why says what last ended the engine, so a later "not established" can
	// name the cause instead of leaving it a mystery.
	why string
	// sig is the Signal engine, started the first time a contact uses it.
	sig driver
	// proto remembers which engine each contact uses. Absent means OTR.
	proto map[string]string
	// sessions is the last known state of each contact's session, readable
	// without mu so a frontend can draw it while the engine is busy.
	sessions sync.Map
	// live holds, under mu, the nickname of each contact in sessions that the
	// engine had an encrypted session with, so Poll can look again.
	live map[string]string
	// started is when we last sent each contact a request to start.
	started map[string]time.Time
}

// crossWindow is how long after our own request a request from the same contact
// still counts as having crossed it on the wire.
const crossWindow = 30 * time.Second

// Session reports the state of the session with peer as of the last operation or
// protocol frame: encrypted (verified or not), LockPlain for a protected contact
// without a session, or LockNone once protection is off. known is false for a
// contact this connection has not negotiated with. It never blocks.
func (a *Account) Session(peer string) (lock Lock, known bool) {
	v, ok := a.sessions.Load(Fold(peer))
	if !ok {
		return LockNone, false
	}
	return v.(Lock), true
}

// noteSession records what Session reports. The caller holds mu. It asks the
// driver directly: showing a state must not count as having shown the user a
// fingerprint, which /otr trust relies on.
func (a *Account) noteSession(peer string) {
	lock := LockNone
	if drv := a.driverFor(peer); drv != nil {
		if s, ok := drv.(interface{ session(string) Lock }); ok {
			lock = s.session(strings.ToLower(peer))
		}
	}
	if lock == LockNone {
		p, err := a.policy()
		if err != nil {
			return
		}
		if p[Fold(peer)] {
			lock = LockPlain
		} else if _, known := a.sessions.Load(Fold(peer)); !known {
			return
		}
	}
	if lock == LockVerified || lock == LockUnverified {
		if a.live == nil {
			a.live = map[string]string{}
		}
		a.live[Fold(peer)] = peer
	} else {
		delete(a.live, Fold(peer))
	}
	a.setSession(peer, lock)
}

// PlaintextRevision changes whenever a conversation is allowed back to
// plaintext. It never waits for the engine.
func (a *Account) PlaintextRevision() uint64 { return a.allowed.Load() }

// Stopped reports whether the user ended the session with peer and chose to
// carry on in plaintext. Such a line is marked unencrypted, not hidden.
func (a *Account) Stopped(peer string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopped[Fold(peer)]
}

func New(dir string, nick ...string) *Account {
	a := &Account{dir: dir}
	if len(nick) > 0 {
		a.nick = strings.ToLower(nick[0])
	}
	return a
}

// Fold is conservative for plaintext protection: aliases that can compare equal
// on an RFC1459 server are all protected. Protocol identities use ASCII case
// folding only, so distinct nicks on an ASCII server never share trust.
func Fold(peer string) string {
	return strings.NewReplacer("[", "{", "]", "}", "\\", "|", "^", "~").Replace(strings.ToLower(peer))
}
func Peer(peer string) bool {
	if peer == "" || len(peer) > 64 || strings.EqualFold(peer, "Server") {
		return false
	}
	for i, b := range []byte(peer) {
		if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || strings.ContainsRune("[]\\`_^{|}", rune(b)) || i > 0 && (b >= '0' && b <= '9' || b == '-') {
			continue
		}
		return false
	}
	return true
}

func regular(path string) error {
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || !privateMode(st.Mode()) {
		return fmt.Errorf("OTR file must be a private regular file: %s", path)
	}
	return nil
}
func (a *Account) policy() (map[string]bool, error) {
	if err := regular(filepath.Join(a.dir, "required.json")); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(a.dir, "required.json"))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	var p map[string]bool
	if len(data) > 65536 {
		return nil, errors.New("OTR policy is oversized")
	}
	if err = json.Unmarshal(data, &p); err != nil || p == nil {
		return nil, errors.New("cannot read OTR policy; plaintext is blocked")
	}
	return p, nil
}

// privateMode reports whether no group or other permission bits are set.
// Windows does not carry Unix permission bits, so the check passes there and
// the user profile ACLs do the protecting.
func privateMode(m os.FileMode) bool {
	return runtime.GOOS == "windows" || m.Perm()&0077 == 0
}

func (a *Account) acquire() error {
	if a.closed {
		return errors.New("OTR connection is closed")
	}
	if err := os.MkdirAll(a.dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(a.dir)
	if err != nil {
		return err
	}
	if !st.IsDir() || !privateMode(st.Mode()) {
		return errors.New("OTR account directory must be private and not a symlink")
	}
	if a.lock != nil {
		return nil
	}
	lock := flock.New(filepath.Join(a.dir, "account.lock"))
	ok, err := lock.TryLock()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("OTR identity is in use by another connection; close it first")
	}
	a.lock = lock
	return nil
}
func (a *Account) save(p map[string]bool) error {
	if len(p) > 512 {
		return errors.New("OTR contact limit reached (512)")
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return a.writeFile("required.json", b)
}

// writeFile replaces a file in the account directory atomically, so a crash
// leaves either the old contents or the new, never half of each.
func (a *Account) writeFile(target string, b []byte) error { return writeAtomic(a.dir, target, b) }

func writeAtomic(dir, target string, b []byte) error {
	f, err := os.CreateTemp(dir, ".write-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(name, filepath.Join(dir, target)); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if runtime.GOOS == "windows" {
		// Windows cannot fsync a directory handle.
		return nil
	}
	return d.Sync()
}
func (a *Account) init() error {
	if a.engine != nil {
		return nil
	}
	if err := a.acquire(); err != nil {
		return err
	}
	for _, name := range []string{"keys", "fingerprints", "instags", "keys.tmp", "fingerprints.tmp", "instags.tmp"} {
		if err := regular(filepath.Join(a.dir, name)); err != nil {
			return err
		}
	}
	d, err := newDriver(a.dir, a.nick)
	if err != nil {
		return err
	}
	a.engine = d
	a.why = ""
	return nil
}
func (a *Account) reset() {
	if a.engine != nil {
		a.engine.close()
		a.engine = nil
	}
	if a.sig != nil {
		a.sig.close()
		a.sig = nil
	}
	a.live = nil
	a.sessions.Range(func(k, v any) bool {
		if v.(Lock) != LockNone {
			a.setSession(k.(string), LockPlain)
		}
		return true
	})
}

// protocols loads which engine each contact uses. It fails closed like the
// policy file: a damaged file must not silently put a contact back on a
// different engine.
func (a *Account) protocols() (map[string]string, error) {
	if a.proto != nil {
		return a.proto, nil
	}
	path := filepath.Join(a.dir, "protocols.json")
	if err := regular(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		a.proto = map[string]string{}
		return a.proto, nil
	}
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if len(data) > 65536 || json.Unmarshal(data, &m) != nil || m == nil {
		return nil, errors.New("cannot read the OTR protocol choices; plaintext is blocked")
	}
	a.proto = m
	return m, nil
}

// protoOf is the engine a contact uses.
func (a *Account) protoOf(peer string) (string, error) {
	m, err := a.protocols()
	if err != nil {
		return "", err
	}
	if m[Fold(peer)] == ProtoSignal {
		return ProtoSignal, nil
	}
	return ProtoOTR, nil
}

func (a *Account) setProto(peer, proto string) error {
	m, err := a.protocols()
	if err != nil {
		return err
	}
	next := make(map[string]string, len(m)+1)
	for k, v := range m {
		next[k] = v
	}
	if proto == ProtoSignal {
		next[Fold(peer)] = ProtoSignal
	} else {
		delete(next, Fold(peer))
	}
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = a.writeFile("protocols.json", b); err != nil {
		return err
	}
	a.proto = next
	return nil
}

// driverFor is the running engine for a contact, or nil if it hasn't started.
func (a *Account) driverFor(peer string) driver {
	if proto, err := a.protoOf(peer); err == nil && proto == ProtoSignal {
		return a.sig
	}
	return a.engine
}

// ensure starts the engine a contact uses.
func (a *Account) ensure(peer string) error {
	proto, err := a.protoOf(peer)
	if err != nil {
		return err
	}
	if proto != ProtoSignal {
		return a.init()
	}
	if a.sig != nil {
		return nil
	}
	if err := a.acquire(); err != nil {
		return err
	}
	for _, name := range []string{"signal-state", "signal-state.tmp", "signal-meta.json", "signal-meta.json.tmp"} {
		if err := regular(filepath.Join(a.dir, name)); err != nil {
			return err
		}
	}
	d, err := newSignalDriver(a.dir, a.nick)
	if err != nil {
		return err
	}
	a.sig = d
	return nil
}
func (a *Account) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.reset()
	if a.lock != nil {
		_ = a.lock.Unlock()
		a.lock = nil
	}
}

// Protected lists every contact that requires encryption, folded. A caller that
// can't wait on the account lock can load this once and keep the answer.
func (a *Account) Protected() (map[string]bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil, errors.New("OTR connection is closed")
	}
	p, err := a.policy()
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(p))
	for peer, on := range p {
		if on {
			out[peer] = true
		}
	}
	for peer := range a.pendingPeers() {
		out[peer] = true
	}
	return out, nil
}

func (a *Account) pendingPeers() map[string]bool {
	out := map[string]bool{}
	a.pending.Range(func(k, _ any) bool {
		if peer, ok := k.(string); ok {
			out[peer] = true
		}
		return true
	})
	return out
}

// Required also fails closed when policy cannot be read.
func (a *Account) Required(peer string) (bool, error) {
	if _, ok := a.pending.Load(Fold(peer)); ok {
		return true, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return true, errors.New("OTR connection is closed")
	}
	p, err := a.policy()
	if err != nil {
		return true, err
	}
	return p[Fold(peer)], nil
}

// dispatch writes only library-produced protocol frames, never user plaintext.
var shownFingerprint = regexp.MustCompile(`peer fingerprint: ((?:[0-9A-F]{8} ?){5,14})`)

// remember keeps the fingerprint a notice just showed for peer.
func (a *Account) remember(peer string, notices []string) {
	for _, n := range notices {
		if m := shownFingerprint.FindStringSubmatch(n); m != nil {
			if a.shown == nil {
				a.shown = map[string]string{}
			}
			a.shown[Fold(peer)] = strings.ToUpper(strings.ReplaceAll(m[1], " ", ""))
		}
	}
}

func (a *Account) dispatch(op, peer, text string, budget int, write func(string, string) error) (string, []string, error) {
	drv := a.driverFor(peer)
	if drv == nil {
		if a.why != "" {
			return "", nil, errors.New("OTR session is not established (" + a.why + "); use /otr start")
		}
		return "", nil, errors.New("OTR session is not established; use /otr start")
	}
	packets, err := drv.run(op, strings.ToLower(peer), text, budget)
	if err != nil {
		return "", nil, err
	}
	var plain string
	var notices []string
	for _, p := range packets {
		switch p.kind {
		case 1:
			if !Peer(p.peer) || !IsFrame(p.text) || len(p.text) > budget || strings.ContainsAny(p.text, "\r\n\x00") {
				a.why = fmt.Sprintf("the engine produced a %d-byte frame for a %d-byte limit", len(p.text), budget)
				a.reset()
				return "", nil, errors.New("invalid OTR wire frame")
			}
			// A frame that could not be sent loses that message or step, but the
			// session itself is intact. Tearing it down would turn one network
			// hiccup into "not established" for good.
			if err = write(p.peer, p.text); err != nil {
				return "", nil, fmt.Errorf("an OTR frame was not sent (the session is kept): %w", err)
			}
		case 2:
			if !utf8.ValidString(p.text) || strings.ContainsAny(p.text, "\r\n\x00") {
				return "", nil, errors.New("OTR message is not single-line UTF-8")
			}
			plain = p.text
		case 3:
			notices = append(notices, p.text)
		default:
			a.reset()
			return "", nil, errors.New("invalid OTR result")
		}
	}
	a.remember(peer, notices)
	return plain, notices, nil
}

// Control runs off the UI goroutine. stop ends the session but keeps the
// contact protected: chat still goes out, as plaintext marked unencrypted.
// off drops the protection and the marker. start persists the requirement BEFORE key generation or AKE.
func (a *Account) Control(op, peer, arg string, budget int, write func(string, string) error) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !Peer(peer) {
		return nil, errors.New("OTR supports private nickname buffers only")
	}
	switch op {
	case "start", "stop", "off", "status", "verify", "trust":
	default:
		return nil, errors.New("unknown OTR operation")
	}
	defer a.noteSession(peer)
	if op == "stop" || op == "off" {
		a.allowed.Add(1)
	}
	proto, err := a.protoOf(peer)
	if err != nil {
		return nil, err
	}
	var switchTo string
	if op == "start" {
		switch arg {
		case "":
		case ProtoOTR, ProtoSignal:
			switchTo, arg = arg, ""
			if switchTo == ProtoSignal && !SignalAvailable() {
				return nil, ErrSignalUnavailable
			}
		default:
			return nil, errors.New("start takes otr or signal")
		}
	}
	if switchTo != "" {
		proto = switchTo
	}
	if op == "trust" {
		if arg != "" {
			return nil, errors.New("trust takes no fingerprint; use verify <fingerprint> to type one")
		}
		if a.driverFor(peer) == nil && proto != ProtoSignal {
			return nil, errors.New("start OTR and complete negotiation before verifying")
		}
		if proto != ProtoSignal {
			if arg = a.shown[Fold(peer)]; arg == "" {
				return nil, errors.New("no peer fingerprint has been shown yet; run /otr status, compare it with " + peer + " another way, then /otr trust")
			}
			op = "verify"
		}
	} else if op == "verify" {
		v := strings.ReplaceAll(arg, " ", "")
		if proto == ProtoSignal {
			if len(v) != 60 || strings.Trim(v, "0123456789") != "" {
				return nil, errors.New("enter the complete 60-digit safety number checked with your contact")
			}
			arg = v
		} else {
			b, err := hex.DecodeString(v)
			if err != nil || (len(b) != 20) {
				return nil, errors.New("enter the complete 40-hex-digit fingerprint checked with your contact")
			}
			arg = strings.ToUpper(v)
		}
	}
	if err := a.acquire(); err != nil {
		return nil, err
	}
	p, err := a.policy()
	if err != nil {
		return nil, err
	}
	if op == "start" || op == "off" {
		delete(a.stopped, Fold(peer))
	}
	if switchTo != "" {
		if cur, _ := a.protoOf(peer); cur != switchTo {
			// End whatever the old engine had going before the contact moves.
			if a.driverFor(peer) != nil {
				_, _, _ = a.dispatch("stop", peer, "", budget, write)
			}
			if err = a.setProto(peer, switchTo); err != nil {
				return nil, err
			}
		}
	}
	if op == "start" {
		p[Fold(peer)] = true
		if err = a.save(p); err != nil {
			return nil, err
		}
		a.pending.Delete(Fold(peer))
	}
	if op == "off" {
		stopOp := "stop"
		if proto == ProtoSignal {
			// Turning Signal off also forgets the contact's key, so a new one
			// starts unverified.
			stopOp = "off"
			if err = a.ensure(peer); err != nil {
				return nil, err
			}
		}
		if a.driverFor(peer) != nil {
			if _, _, err = a.dispatch(stopOp, peer, "", budget, write); err != nil {
				return nil, err
			}
		}
		delete(p, Fold(peer))
		if err = a.save(p); err != nil {
			return nil, err
		}
		a.pending.Delete(Fold(peer))
		return []string{"OTR disabled for " + peer + "; plaintext sends are now allowed"}, nil
	}
	if op == "status" && a.driverFor(peer) == nil && proto != ProtoSignal {
		if p[Fold(peer)] {
			return []string{"OTR required for " + peer + "; no session, plaintext sends blocked; use /otr start"}, nil
		}
		return []string{"OTR disabled for " + peer}, nil
	}
	if op == "stop" && a.driverFor(peer) == nil && proto != ProtoSignal {
		a.markStopped(peer, p)
		return []string{"No active OTR session. Messages to " + peer + " will be sent as plaintext and marked unencrypted"}, nil
	}
	if op == "verify" && a.driverFor(peer) == nil && proto != ProtoSignal {
		return nil, errors.New("start OTR and complete negotiation before verifying")
	}
	if err = a.ensure(peer); err != nil {
		return nil, err
	}
	_, notices, err := a.dispatch(op, peer, arg, budget, write)
	if err == nil && op == "start" {
		if a.started == nil {
			a.started = map[string]time.Time{}
		}
		a.started[Fold(peer)] = time.Now()
	}
	if err == nil && op == "stop" {
		a.markStopped(peer, p)
		notices = append(notices, "OTR stopped. Messages to "+peer+" will be sent as plaintext and marked unencrypted. Use /otr start to encrypt again, or /otr off to stop marking them")
	}
	return notices, err
}

// Send returns handled=false only when plaintext is explicitly permitted.
func (a *Account) Send(peer, text string, budget int, write func(string, string) error, plain func() error) (handled bool, err error) {
	if _, ok := a.pending.Load(Fold(peer)); ok {
		return true, errors.New("OTR start is pending; plaintext sends are blocked")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return true, errors.New("OTR connection is closed")
	}
	p, err := a.policy()
	if err != nil {
		return true, err
	}
	if _, pending := a.pending.Load(Fold(peer)); pending {
		return true, errors.New("OTR start is pending; plaintext sends are blocked")
	}
	if !p[Fold(peer)] || a.stopped[Fold(peer)] {
		return false, plain()
	}
	if !Peer(peer) || len(text) > 8000 || strings.ContainsAny(text, "\r\n\x00") {
		return true, errors.New("invalid OTR peer or text")
	}
	if proto, perr := a.protoOf(peer); perr != nil {
		return true, perr
	} else if proto == ProtoSignal {
		// Signal sessions survive a restart, so bring the engine back up.
		if err = a.ensure(peer); err != nil {
			return true, err
		}
	}
	if strings.ContainsRune(text, '\x01') && !(strings.HasPrefix(text, "\x01ACTION ") && strings.HasSuffix(text, "\x01") && strings.Count(text, "\x01") == 2) {
		return true, errors.New("OTR supports encrypted chat and ACTION only")
	}
	defer a.noteSession(peer)
	_, _, err = a.dispatch("send", peer, text, budget, write)
	return true, err
}

func (a *Account) Receive(peer, text string, budget int, write func(string, string) error) (string, []string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return "", nil, errors.New("OTR connection is closed")
	}
	p, err := a.policy()
	if err != nil {
		return "", nil, err
	}
	if IsFrame(text) && !strings.HasPrefix(text, "?OTR Error") {
		delete(a.stopped, Fold(peer)) // they want encryption again
	}
	var accepted []string
	if !p[Fold(peer)] {
		// Someone is asking for an encrypted conversation. Say yes: waiting for
		// a command only left the other side hanging. Protection starts here, so
		// nothing goes to them in plaintext, and sending stays held until their
		// fingerprint is verified like any other session.
		if !Peer(peer) || !IsFrame(text) || strings.HasPrefix(text, "?OTR Error") {
			return "", nil, nil
		}
		if IsSignalFrame(text) && !SignalAvailable() {
			return "", nil, nil // we can't speak it, so don't claim to
		}
		if err = a.acquire(); err != nil {
			return "", nil, err
		}
		// The first frame picks the engine. After that the contact keeps it, so
		// a stray frame from the other engine can't move a protected contact.
		if IsSignalFrame(text) {
			if err = a.setProto(peer, ProtoSignal); err != nil {
				return "", nil, err
			}
		}
		p[Fold(peer)] = true
		if err = a.save(p); err != nil {
			return "", nil, err
		}
		a.pending.Delete(Fold(peer))
		accepted = []string{"OTR request from " + peer + " accepted; plaintext sends to them are now blocked"}
		if IsSignalFrame(text) {
			accepted = []string{"Signal request from " + peer + " accepted; plaintext sends to them are now blocked"}
		}
	}
	proto, perr := a.protoOf(peer)
	if perr != nil {
		return "", nil, perr
	}
	// A frame from the other engine would be read as plain text by this one.
	if IsFrame(text) && IsSignalFrame(text) != (proto == ProtoSignal) {
		return "", accepted, nil
	}
	if a.driverFor(peer) == nil {
		if err = a.acquire(); err != nil {
			return "", nil, err
		}
		if err = a.ensure(peer); err != nil {
			return "", nil, err
		}
	}
	// Our request only crossed theirs if it is recent. An old one that nobody
	// answered must not make the engine ignore them now.
	if at, ok := a.started[Fold(peer)]; ok && proto != ProtoSignal && time.Since(at) > crossWindow {
		delete(a.started, Fold(peer))
		if _, err = a.engine.run("forget", strings.ToLower(peer), "", budget); err != nil {
			return "", nil, err
		}
	}
	defer a.noteSession(peer)
	plain, notices, err := a.dispatch("receive", peer, text, budget, write)
	return plain, append(accepted, notices...), err
}

// Poll performs libotr's mandatory stale-key cleanup even when chat is idle.
func (a *Account) Poll(write func(string, string) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil
	}
	// The cleanup may end a session, which nothing else would report.
	defer func() {
		for _, peer := range a.live {
			a.noteSession(peer)
		}
	}()
	if a.sig != nil {
		if _, err := a.sig.run("poll", "", "", 80); err != nil {
			return err
		}
	}
	if a.engine == nil {
		return nil
	}
	_, _, err := a.dispatch("poll", "", "", 80, write)
	return err
}

// Rename protects the new nickname before the frontend can send to it. Trust is
// never transferred to a new name: a fresh authenticated session is required.
func (a *Account) Rename(old, next string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	p, err := a.policy()
	if err != nil {
		return err
	}
	_, pending := a.pending.Load(Fold(old))
	if (!p[Fold(old)] && !pending) || strings.EqualFold(old, next) {
		return nil
	}
	if !Peer(next) {
		return errors.New("protected OTR contact changed to an unsupported nickname")
	}
	if err = a.acquire(); err != nil {
		return err
	}
	p[Fold(next)] = true
	if proto, _ := a.protoOf(old); proto == ProtoSignal {
		if err = a.setProto(next, ProtoSignal); err != nil {
			return err
		}
	}
	if pending {
		a.pending.Store(Fold(next), true)
	}
	if err = a.save(p); err != nil {
		return err
	}
	a.why = old + " changed nickname to " + next + ", which needs a new session"
	a.reset()
	return nil
}

// Require blocks plaintext immediately while the asynchronous start is queued.
// markStopped notes that the user ended the session but kept the contact on the
// protected list. A contact that isn't protected has nothing to mark.
func (a *Account) markStopped(peer string, p map[string]bool) {
	if !p[Fold(peer)] {
		return
	}
	if a.stopped == nil {
		a.stopped = map[string]bool{}
	}
	a.stopped[Fold(peer)] = true
}

func (a *Account) Require(peer string) { a.pending.Store(Fold(peer), true) }

func (a *Account) SetNick(nick string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nick = strings.ToLower(nick)
	if a.engine != nil {
		_, _ = a.engine.run("nick", "", a.nick, 120)
	}
	if a.sig != nil {
		_, _ = a.sig.run("nick", "", a.nick, 120)
	}
}

// FrameKind names a protocol frame for logs: a query, a fragment (with its
// position), or a data or handshake message. The frame's content stays out.
func FrameKind(text string) string {
	switch {
	case IsSignalFrame(text):
		parts := strings.SplitN(text, "|", 5)
		if len(parts) == 5 {
			return "signal-fragment " + parts[2] + "/" + parts[3]
		}
		return "signal"
	case strings.HasPrefix(text, "?OTR Error"):
		return "error"
	case strings.HasPrefix(text, "?OTRv") || strings.HasPrefix(text, "?OTR?"):
		return "query"
	case strings.HasPrefix(text, "?OTR|"):
		parts := strings.Split(text, ",")
		if len(parts) >= 3 {
			return "fragment " + parts[1] + "/" + strings.TrimSuffix(strings.SplitN(parts[2], ",", 2)[0], ",")
		}
		return "fragment"
	case strings.HasPrefix(text, "?OTR,"):
		parts := strings.Split(text, ",")
		if len(parts) >= 3 {
			return "v3-fragment " + parts[1] + "/" + parts[2]
		}
		return "v3-fragment"
	case strings.HasPrefix(text, "?OTR:"):
		return "message"
	}
	return "other"
}

// PrefixRoom is how many bytes a server may put in front of a PRIVMSG from us,
// given the nick!user@host we last saw for ourselves. The host is assumed to
// be at least 63 characters. The same account can show different hosts to
// different parties (a cloak, a bouncer's address), and a frame cut short by
// the server's 512-byte line limit breaks the handshake it belongs to.
func PrefixRoom(own string) int {
	nick, rest, _ := strings.Cut(own, "!")
	user, host, _ := strings.Cut(rest, "@")
	return 1 + len(nick) + 1 + len(user) + 1 + max(len(host), 63) + 1
}
