//go:build libotrng && cgo

package otr

/*
#include <stdlib.h>
#include "bridge_v3.h"
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"
)

// legacyDriver is retained for interoperation tests and explicit backend checks.
// Normal construction always selects the v4/v3 driver when libotrng is built.
type legacyDriver struct{ ptr *C.irkki_otr_v3 }

func newLegacyDriver(dir, nick string) (driver, error) {
	nativeMu.Lock()
	defer nativeMu.Unlock()
	cd, cn := C.CString(dir), C.CString(nick)
	defer C.free(unsafe.Pointer(cd))
	defer C.free(unsafe.Pointer(cn))
	p := C.irkki_otr_v3_new(cd, cn)
	if p == nil {
		return nil, errors.New("cannot load legacy OTR identity")
	}
	return &legacyDriver{p}, nil
}
func (d *legacyDriver) close() {
	nativeMu.Lock()
	defer nativeMu.Unlock()
	C.irkki_otr_v3_free(d.ptr)
	d.ptr = nil
}
func (d *legacyDriver) run(op, peer, text string, budget int) ([]packet, error) {
	nativeMu.Lock()
	defer nativeMu.Unlock()
	co, cp, ct := C.CString(op), C.CString(peer), C.CString(text)
	defer C.free(unsafe.Pointer(co))
	defer C.free(unsafe.Pointer(cp))
	defer C.free(unsafe.Pointer(ct))
	bad := C.irkki_otr_v3_run(d.ptr, co, cp, ct, C.int(budget)) != 0
	defer C.irkki_otr_v3_clear(d.ptr)
	var packets []packet
	var notes []string
	for p := C.irkki_otr_v3_packets(d.ptr); p != nil; p = p.next {
		packets = append(packets, packet{int(p.kind), C.GoString(p.peer), C.GoString(p.text)})
		if p.kind == 3 {
			notes = append(notes, C.GoString(p.text))
		}
	}
	if bad {
		return nil, errors.New(strings.Join(notes, "; "))
	}
	return packets, nil
}
