//go:build libotr && cgo

package otr

/*
#cgo pkg-config: libotr libgcrypt
#cgo CFLAGS: -Wall -Wextra
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"errors"
	"strings"
	"sync"
	"unsafe"
)

// libotr has process-global state; all calls are serialized, including init.
var nativeMu sync.Mutex

type nativeDriver struct{ ptr *C.irkki_otr }

func newDriver(dir, nick string) (driver, error) {
	nativeMu.Lock()
	defer nativeMu.Unlock()
	p := C.CString(dir)
	defer C.free(unsafe.Pointer(p))
	cn := C.CString(nick)
	defer C.free(unsafe.Pointer(cn))
	o := C.irkki_otr_new(p, cn)
	if o == nil {
		return nil, errors.New("cannot load or create OTR identity; check the private key files and libotr installation")
	}
	return &nativeDriver{ptr: o}, nil
}
func (d *nativeDriver) close() {
	nativeMu.Lock()
	defer nativeMu.Unlock()
	C.irkki_otr_free(d.ptr)
	d.ptr = nil
}

// session is the state of the session with peer. The status operation only
// reports, so it is safe to ask at any time.
func (d *nativeDriver) session(peer string) Lock {
	packets, err := d.run("status", peer, "", 80)
	if err != nil {
		return LockNone
	}
	for _, p := range packets {
		if l := lockIn(p.text); p.kind == 3 && l != LockNone {
			return l
		}
	}
	return LockNone
}

func (d *nativeDriver) run(op, peer, text string, budget int) ([]packet, error) {
	nativeMu.Lock()
	defer nativeMu.Unlock()
	cop, cp, ct := C.CString(op), C.CString(peer), C.CString(text)
	defer C.free(unsafe.Pointer(cop))
	defer C.free(unsafe.Pointer(cp))
	defer C.free(unsafe.Pointer(ct))
	bad := C.irkki_otr_run(d.ptr, cop, cp, ct, C.int(budget)) != 0
	defer C.irkki_otr_clear(d.ptr)
	var packets []packet
	var notices []string
	for p := C.irkki_otr_packets(d.ptr); p != nil; p = p.next {
		packets = append(packets, packet{int(p.kind), C.GoString(p.peer), C.GoString(p.text)})
		if p.kind == 3 {
			notices = append(notices, C.GoString(p.text))
		}
	}
	if bad {
		if len(notices) == 0 {
			return nil, errors.New("OTR operation failed")
		}
		return nil, errors.New(strings.Join(notices, "; "))
	}
	return packets, nil
}

// Available reports whether this build can run OTRv3.
func Available() bool { return true }
