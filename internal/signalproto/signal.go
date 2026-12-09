//go:build libsignal

// Package signalproto is a thin Go face over libsignal's Double Ratchet and
// PQXDH handshake. libsignal is AGPL-3.0, so this package only exists in builds
// made with the libsignal tag, and a binary built that way is AGPL-3.0 too.
package signalproto

/*
#cgo LDFLAGS: -lsignal_ffi -lm
#cgo darwin LDFLAGS: -lc++ -framework Security -framework CoreFoundation -framework SystemConfiguration
#cgo linux LDFLAGS: -lstdc++ -ldl -lpthread
#include <stdlib.h>
#include "shim.h"
*/
import "C"

import (
	"errors"
	"time"
	"unsafe"
)

// Message kinds as libsignal numbers them.
const (
	// KindMessage is an ordinary message inside an established session.
	KindMessage = 2
	// KindFirst is the first message of a session. It carries the sender's
	// identity and the handshake material the other side needs.
	KindFirst = 3
)

// State is one identity with all of its sessions. It is not safe for
// concurrent use, so the caller serialises access.
type State struct{ c *C.sg_ctx }

func lastError(fallback string) error {
	if msg := C.GoString(C.sg_error()); msg != "" {
		return errors.New(msg)
	}
	return errors.New(fallback)
}

func nowMS() C.uint64_t { return C.uint64_t(time.Now().UnixMilli()) }

func ptr(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}

func take(p *C.uint8_t, n C.size_t) []byte {
	if p == nil {
		return nil
	}
	b := C.GoBytes(unsafe.Pointer(p), C.int(n))
	C.sg_free_bytes(unsafe.Pointer(p))
	return b
}

// New makes a state with a freshly generated identity.
func New() (*State, error) {
	c := C.sg_new()
	if c == nil {
		return nil, lastError("could not create a Signal identity")
	}
	return &State{c}, nil
}

// Load restores a state saved by Save.
func Load(blob []byte) (*State, error) {
	c := C.sg_import(ptr(blob), C.size_t(len(blob)))
	if c == nil {
		return nil, lastError("could not read the saved Signal state")
	}
	return &State{c}, nil
}

// Save returns everything needed to restore the state, private keys included.
// Callers must encrypt it before it touches a disk.
func (s *State) Save() ([]byte, error) {
	var out *C.uint8_t
	var n C.size_t
	if C.sg_export(s.c, &out, &n) != 0 {
		return nil, lastError("could not save the Signal state")
	}
	return take(out, n), nil
}

// Close wipes the keys held in memory.
func (s *State) Close() {
	if s.c != nil {
		C.sg_free(s.c)
		s.c = nil
	}
}

// Bundle makes a fresh prekey bundle for a peer who wants to start a session.
func (s *State) Bundle() ([]byte, error) {
	var out *C.uint8_t
	var n C.size_t
	if C.sg_make_bundle(s.c, nowMS(), &out, &n) != 0 {
		return nil, lastError("could not build a prekey bundle")
	}
	return take(out, n), nil
}

// Accept starts a session with peer from the bundle they sent.
func (s *State) Accept(peer string, bundle []byte) error {
	cp := C.CString(peer)
	defer C.free(unsafe.Pointer(cp))
	if C.sg_process_bundle(s.c, cp, ptr(bundle), C.size_t(len(bundle)), nowMS()) != 0 {
		return lastError("the prekey bundle was refused")
	}
	return nil
}

// Encrypt returns the ciphertext for peer and which kind of message it is.
func (s *State) Encrypt(peer string, plain []byte) (int, []byte, error) {
	cp := C.CString(peer)
	defer C.free(unsafe.Pointer(cp))
	var out *C.uint8_t
	var n C.size_t
	var kind C.int
	if C.sg_encrypt(s.c, cp, ptr(plain), C.size_t(len(plain)), nowMS(), &out, &n, &kind) != 0 {
		return 0, nil, lastError("could not encrypt")
	}
	return int(kind), take(out, n), nil
}

// Decrypt opens a message from peer.
func (s *State) Decrypt(peer string, kind int, ct []byte) ([]byte, error) {
	cp := C.CString(peer)
	defer C.free(unsafe.Pointer(cp))
	var out *C.uint8_t
	var n C.size_t
	if C.sg_decrypt(s.c, cp, C.int(kind), ptr(ct), C.size_t(len(ct)), &out, &n) != 0 {
		return nil, lastError("could not decrypt")
	}
	return take(out, n), nil
}

// HasSession reports whether a session with peer exists.
func (s *State) HasSession(peer string) bool {
	cp := C.CString(peer)
	defer C.free(unsafe.Pointer(cp))
	return C.sg_has_session(s.c, cp) != 0
}

// DropSession forgets the session with peer but keeps their identity.
func (s *State) DropSession(peer string) {
	cp := C.CString(peer)
	defer C.free(unsafe.Pointer(cp))
	C.sg_drop_session(s.c, cp)
}

// ForgetIdentity lets a peer's identity key be replaced. A key that differs
// from the saved one is refused until this is called.
func (s *State) ForgetIdentity(peer string) {
	cp := C.CString(peer)
	defer C.free(unsafe.Pointer(cp))
	C.sg_forget_identity(s.c, cp)
}

// PeerIdentity returns the serialized identity key saved for peer.
func (s *State) PeerIdentity(peer string) ([]byte, error) {
	cp := C.CString(peer)
	defer C.free(unsafe.Pointer(cp))
	var out *C.uint8_t
	var n C.size_t
	if C.sg_peer_identity(s.c, cp, &out, &n) != 0 {
		return nil, lastError("no identity is known for that contact")
	}
	return take(out, n), nil
}

// OwnIdentity returns our serialized public identity key.
func (s *State) OwnIdentity() ([]byte, error) {
	var out *C.uint8_t
	var n C.size_t
	if C.sg_own_identity(s.c, &out, &n) != 0 {
		return nil, lastError("could not read our identity")
	}
	return take(out, n), nil
}

// SafetyNumber is the 60 digit number two people compare to confirm they hold
// each other's real keys.
func (s *State) SafetyNumber(peer string) (string, error) {
	cp := C.CString(peer)
	defer C.free(unsafe.Pointer(cp))
	var out *C.char
	if C.sg_safety_number(s.c, cp, &out) != 0 {
		return "", lastError("could not compute the safety number")
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out), nil
}
