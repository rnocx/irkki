//go:build libsignal && cgo

package otr

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/signalproto"
)

// SignalAvailable reports whether this build can speak the Signal protocol.
func SignalAvailable() bool { return true }

// Reassembled messages start with one of these letters, then base64.
const (
	sigRequest = 'Q' // please send me your prekey bundle
	sigBundle  = 'B' // here is my prekey bundle
	sigFirst   = 'F' // ciphertext that still carries session setup
	sigNormal  = 'M' // ordinary ciphertext
)

// First byte of every decrypted payload.
const (
	payHello = 1
	payChat  = 2
	payAck   = 3
	payBye   = 4
)

const (
	sigMaxFrames   = 255
	sigMaxEncoded  = 48000
	sigMaxPerPeer  = 4
	sigAssemblyTTL = 2 * time.Minute
	sigBundleEvery = 20 * time.Second
	sigOverhead    = len(sigPrefix) + 6 + 1 + 3 + 1 + 3 + 1
)

type sigPeer struct {
	requested time.Time // when we asked for their bundle
	offered   time.Time // when we last sent ours
	shown     string    // safety number last displayed, which /otr trust confirms
}

type sigAssembly struct {
	n     int
	parts map[int]string
	size  int
	at    time.Time
}

type signalDriver struct {
	dir      string
	st       *signalproto.State
	verified map[string]string // peer -> hash of the identity that was verified
	peers    map[string]*sigPeer
	asm      map[string]*sigAssembly
	nick     string
}

func newSignalDriver(dir, nick string) (driver, error) {
	d := &signalDriver{dir: dir, nick: strings.ToLower(nick), peers: map[string]*sigPeer{}, asm: map[string]*sigAssembly{}, verified: map[string]string{}}
	blob, err := os.ReadFile(filepath.Join(dir, "signal-state"))
	switch {
	case err == nil:
		if d.st, err = signalproto.Load(blob); err != nil {
			return nil, fmt.Errorf("cannot read the Signal state: %w", err)
		}
	case errors.Is(err, os.ErrNotExist):
		if d.st, err = signalproto.New(); err != nil {
			return nil, err
		}
		if err = d.save(); err != nil {
			d.st.Close()
			return nil, err
		}
	default:
		return nil, err
	}
	meta, err := os.ReadFile(filepath.Join(dir, "signal-meta.json"))
	switch {
	case err == nil:
		if len(meta) > 65536 || json.Unmarshal(meta, &d.verified) != nil || d.verified == nil {
			d.st.Close()
			return nil, errors.New("cannot read the Signal verification file")
		}
	case !errors.Is(err, os.ErrNotExist):
		d.st.Close()
		return nil, err
	}
	return d, nil
}

func (d *signalDriver) close() {
	if d.st != nil {
		d.st.Close()
		d.st = nil
	}
}

// save writes the ratchet state. It runs after every step that changes it, so
// a crash can't roll a ratchet back and reuse a key.
func (d *signalDriver) save() error {
	blob, err := d.st.Save()
	if err != nil {
		return err
	}
	return writeAtomic(d.dir, "signal-state", blob)
}

func (d *signalDriver) saveMeta() error {
	b, err := json.Marshal(d.verified)
	if err != nil {
		return err
	}
	return writeAtomic(d.dir, "signal-meta.json", b)
}

func (d *signalDriver) peer(name string) *sigPeer {
	p := d.peers[name]
	if p == nil {
		p = &sigPeer{}
		d.peers[name] = p
	}
	return p
}

func notice(format string, args ...any) packet {
	return packet{kind: 3, text: fmt.Sprintf(format, args...)}
}

// frames splits one message into wire frames that fit the budget.
func frames(peer string, letter byte, payload []byte, budget int) ([]packet, error) {
	body := string(letter) + base64.StdEncoding.EncodeToString(payload)
	chunk := budget - sigOverhead
	if chunk < 16 {
		return nil, errors.New("the line limit is too small for Signal frames")
	}
	n := (len(body) + chunk - 1) / chunk
	if n > sigMaxFrames {
		return nil, errors.New("message is too long for Signal")
	}
	var id [3]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	out := make([]packet, 0, n)
	for i := 0; i < n; i++ {
		part := body[i*chunk : min(len(body), (i+1)*chunk)]
		out = append(out, packet{kind: 1, peer: peer, text: fmt.Sprintf("%s%s|%d|%d|%s", sigPrefix, hex.EncodeToString(id[:]), i+1, n, part)})
	}
	return out, nil
}

func (d *signalDriver) identityHash(peer string) (string, error) {
	id, err := d.st.PeerIdentity(peer)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(id)
	return hex.EncodeToString(sum[:]), nil
}

func (d *signalDriver) isVerified(peer string) bool {
	h, err := d.identityHash(peer)
	return err == nil && d.verified[peer] == h
}

// groups writes a 60-digit safety number as twelve groups of five.
func groups(n string) string {
	var b strings.Builder
	for i := 0; i < len(n); i += 5 {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(n[i:min(len(n), i+5)])
	}
	return b.String()
}

// session is the state of the session with peer, without marking its safety
// number as shown.
func (d *signalDriver) session(peer string) Lock {
	switch {
	case d.st == nil || !d.st.HasSession(peer):
		return LockNone
	case d.isVerified(peer):
		return LockVerified
	}
	return LockUnverified
}

func (d *signalDriver) status(peer string) ([]packet, error) {
	if !d.st.HasSession(peer) {
		return []packet{notice("Signal: no session with %s yet; plaintext sends are blocked. Use /otr start signal", peer)}, nil
	}
	num, err := d.st.SafetyNumber(peer)
	if err != nil {
		return nil, err
	}
	d.peer(peer).shown = num
	if d.isVerified(peer) {
		return []packet{notice("Signal session with %s: verified; safety number %s", peer, groups(num))}, nil
	}
	return []packet{notice("Signal session with %s is UNVERIFIED. Compare this safety number with %s over another trusted channel, then run /otr trust or /otr verify <number>: %s", peer, peer, groups(num))}, nil
}

func (d *signalDriver) run(op, peer, text string, budget int) ([]packet, error) {
	if d.st == nil {
		return nil, errors.New("Signal engine is closed")
	}
	switch op {
	case "start":
		return d.start(peer, budget)
	case "stop", "off":
		return d.stop(op == "off", peer, budget)
	case "status":
		return d.status(peer)
	case "verify", "trust":
		return d.verify(op, peer, text)
	case "send":
		return d.send(peer, text, budget)
	case "receive":
		return d.receive(peer, text, budget)
	case "poll":
		d.expire()
		return nil, nil
	case "nick":
		d.nick = strings.ToLower(text)
		return nil, nil
	}
	return nil, errors.New("unknown Signal operation")
}

func (d *signalDriver) start(peer string, budget int) ([]packet, error) {
	if d.st.HasSession(peer) {
		return d.status(peer)
	}
	out, err := frames(peer, sigRequest, nil, budget)
	if err != nil {
		return nil, err
	}
	d.peer(peer).requested = time.Now()
	return append(out, notice("Signal request sent to %s; waiting for them to answer", peer)), nil
}

func (d *signalDriver) stop(forget bool, peer string, budget int) ([]packet, error) {
	var out []packet
	if d.st.HasSession(peer) {
		if kind, ct, err := d.st.Encrypt(peer, []byte{payBye}); err == nil {
			if fr, err := frames(peer, letterFor(kind), ct, budget); err == nil {
				out = fr
			}
		}
		d.st.DropSession(peer)
		out = append(out, notice("Signal session with %s ended", peer))
	}
	delete(d.peers, peer)
	if forget {
		d.st.ForgetIdentity(peer)
		if _, ok := d.verified[peer]; ok {
			delete(d.verified, peer)
			if err := d.saveMeta(); err != nil {
				return nil, err
			}
		}
	}
	if err := d.save(); err != nil {
		return nil, err
	}
	return out, nil
}

func letterFor(kind int) byte {
	if kind == signalproto.KindFirst {
		return sigFirst
	}
	return sigNormal
}

func (d *signalDriver) verify(op, peer, text string) ([]packet, error) {
	if !d.st.HasSession(peer) {
		return nil, errors.New("complete the Signal handshake before verifying")
	}
	num, err := d.st.SafetyNumber(peer)
	if err != nil {
		return nil, err
	}
	if op == "trust" {
		if d.peer(peer).shown == "" {
			return nil, errors.New("no safety number has been shown yet; run /otr status, compare it with " + peer + " another way, then /otr trust")
		}
		if d.peer(peer).shown != num {
			return nil, errors.New("the safety number changed since it was shown; run /otr status and compare again")
		}
	} else if text != num {
		return nil, errors.New("that is not the safety number for this session; nothing was verified")
	}
	h, err := d.identityHash(peer)
	if err != nil {
		return nil, err
	}
	d.verified[peer] = h
	if err = d.saveMeta(); err != nil {
		return nil, err
	}
	return d.status(peer)
}

func (d *signalDriver) send(peer, text string, budget int) ([]packet, error) {
	if !d.st.HasSession(peer) {
		return nil, errors.New("no Signal session with " + peer + "; use /otr start signal")
	}
	if !d.isVerified(peer) {
		return nil, errors.New("the safety number is not verified; compare it with " + peer + " and run /otr trust, so nothing is sent yet")
	}
	kind, ct, err := d.st.Encrypt(peer, append([]byte{payChat}, text...))
	if err != nil {
		return nil, err
	}
	if err = d.save(); err != nil {
		return nil, err
	}
	return frames(peer, letterFor(kind), ct, budget)
}

func (d *signalDriver) expire() {
	now := time.Now()
	for k, a := range d.asm {
		if now.Sub(a.at) > sigAssemblyTTL {
			delete(d.asm, k)
		}
	}
}

func isB64(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=') {
			return false
		}
	}
	return true
}

// assemble takes one frame and returns the whole message once every part is in.
func (d *signalDriver) assemble(peer, text string) (string, bool) {
	parts := strings.SplitN(text, "|", 5)
	if len(parts) != 5 || parts[0]+"|" != sigPrefix || len(parts[1]) != 6 {
		return "", false
	}
	if _, err := hex.DecodeString(parts[1]); err != nil {
		return "", false
	}
	k, err1 := strconv.Atoi(parts[2])
	n, err2 := strconv.Atoi(parts[3])
	chunk := parts[4]
	if err1 != nil || err2 != nil || k < 1 || k > n || n > sigMaxFrames || chunk == "" || len(chunk) > 600 || !isB64(chunk) {
		return "", false
	}
	d.expire()
	key := peer + "|" + parts[1]
	a := d.asm[key]
	if a != nil && a.n != n {
		delete(d.asm, key)
		return "", false
	}
	if a == nil {
		count := 0
		for other := range d.asm {
			if strings.HasPrefix(other, peer+"|") {
				count++
			}
		}
		if count >= sigMaxPerPeer {
			return "", false
		}
		a = &sigAssembly{n: n, parts: map[int]string{}, at: time.Now()}
		d.asm[key] = a
	}
	if _, dup := a.parts[k]; dup {
		return "", false
	}
	if a.size+len(chunk) > sigMaxEncoded {
		delete(d.asm, key)
		return "", false
	}
	a.parts[k] = chunk
	a.size += len(chunk)
	if len(a.parts) < n {
		return "", false
	}
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(a.parts[i])
	}
	delete(d.asm, key)
	return b.String(), true
}

func (d *signalDriver) receive(peer, text string, budget int) ([]packet, error) {
	if !IsSignalFrame(text) {
		if !d.st.HasSession(peer) {
			return []packet{{kind: 2, peer: peer, text: text}}, nil
		}
		return []packet{{kind: 2, peer: peer, text: text}, notice("%s sent that without encryption", peer)}, nil
	}
	msg, ok := d.assemble(peer, text)
	if !ok || msg == "" {
		return nil, nil
	}
	raw, err := base64.StdEncoding.DecodeString(msg[1:])
	if err != nil {
		return []packet{notice("Signal: ignored a damaged message from %s", peer)}, nil
	}
	switch msg[0] {
	case sigRequest:
		return d.onRequest(peer, budget)
	case sigBundle:
		return d.onBundle(peer, raw, budget)
	case sigFirst:
		return d.onCipher(peer, signalproto.KindFirst, raw, budget)
	case sigNormal:
		return d.onCipher(peer, signalproto.KindMessage, raw, budget)
	}
	return nil, nil
}

func (d *signalDriver) onRequest(peer string, budget int) ([]packet, error) {
	p := d.peer(peer)
	if !p.requested.IsZero() && time.Since(p.requested) < sigAssemblyTTL && d.nick != "" && d.nick < peer {
		// Both sides asked at once. The lower nick keeps the requester role.
		return nil, nil
	}
	if time.Since(p.offered) < sigBundleEvery {
		return nil, nil
	}
	bundle, err := d.st.Bundle()
	if err != nil {
		return nil, err
	}
	if err = d.save(); err != nil {
		return nil, err
	}
	out, err := frames(peer, sigBundle, bundle, budget)
	if err != nil {
		return nil, err
	}
	p.requested = time.Time{}
	p.offered = time.Now()
	return append(out, notice("Signal request from %s; sending our keys", peer)), nil
}

func (d *signalDriver) onBundle(peer string, bundle []byte, budget int) ([]packet, error) {
	p := d.peer(peer)
	if p.requested.IsZero() || time.Since(p.requested) > sigAssemblyTTL {
		return nil, nil // we never asked for this
	}
	p.requested = time.Time{}
	if err := d.st.Accept(peer, bundle); err != nil {
		return []packet{d.changed(peer, err)}, nil
	}
	kind, ct, err := d.st.Encrypt(peer, []byte{payHello})
	if err != nil {
		return nil, err
	}
	if err = d.save(); err != nil {
		return nil, err
	}
	out, err := frames(peer, letterFor(kind), ct, budget)
	if err != nil {
		return nil, err
	}
	st, err := d.status(peer)
	if err != nil {
		return nil, err
	}
	return append(out, st...), nil
}

func (d *signalDriver) changed(peer string, err error) packet {
	if strings.Contains(err.Error(), "identity") || strings.Contains(err.Error(), "untrusted") {
		return notice("Signal: %s is using a different identity key than before, so nothing was accepted. If that is expected, run /otr off then /otr start signal and verify the new safety number", peer)
	}
	return notice("Signal: could not set up a session with %s: %v", peer, err)
}

func (d *signalDriver) onCipher(peer string, kind int, ct []byte, budget int) ([]packet, error) {
	plain, err := d.st.Decrypt(peer, kind, ct)
	if err != nil || len(plain) == 0 {
		if err == nil {
			err = errors.New("empty payload")
		}
		return []packet{d.changed(peer, err)}, nil
	}
	if err = d.save(); err != nil {
		return nil, err
	}
	var out []packet
	switch plain[0] {
	case payHello:
		return d.ackAndStatus(peer, budget)
	case payAck:
		return nil, nil
	case payBye:
		d.st.DropSession(peer)
		if err = d.save(); err != nil {
			return nil, err
		}
		return []packet{notice("%s ended the Signal session; plaintext sends stay blocked until you /otr start signal again", peer)}, nil
	case payChat:
		body := string(plain[1:])
		if !utf8.ValidString(body) || strings.ContainsAny(body, "\r\n\x00") {
			return []packet{notice("Signal: dropped a message from %s that is not single-line text", peer)}, nil
		}
		out = append(out, packet{kind: 2, peer: peer, text: body})
	}
	return out, nil
}

func (d *signalDriver) ackAndStatus(peer string, budget int) ([]packet, error) {
	kind, ct, err := d.st.Encrypt(peer, []byte{payAck})
	if err != nil {
		return nil, err
	}
	if err = d.save(); err != nil {
		return nil, err
	}
	out, err := frames(peer, letterFor(kind), ct, budget)
	if err != nil {
		return nil, err
	}
	st, err := d.status(peer)
	if err != nil {
		return nil, err
	}
	return append(out, st...), nil
}
