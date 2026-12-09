package script

import (
	"encoding/hex"
	"strings"

	"github.com/rnocx/irkki/internal/otr"
	lua "github.com/yuin/gopher-lua"
)

// irkki.otr(buffer, operation[, fullFingerprint or protocol]) is a control API. It never
// exposes private keys, plaintext encryption functions, or an insecure send.
func (s *Script) apiOTR(L *lua.LState) int {
	if !s.granted(PermEncryption) {
		L.RaiseError("irkki.otr needs the %q permission", PermEncryption)
		return 0
	}
	h, ok := s.host.(OTRController)
	if !ok {
		L.RaiseError("OTR controls are unavailable in this client")
		return 0
	}
	network, name := s.bufferArg(L, 1)
	if !otr.Peer(name) || !s.hasBuffer(network, name) {
		L.RaiseError("select an existing private nickname buffer for OTR")
		return 0
	}
	op := L.CheckString(2)
	arg := L.OptString(3, "")
	switch op {
	case "start":
		if arg != "" && arg != otr.ProtoOTR && arg != otr.ProtoSignal {
			L.ArgError(3, "start takes otr or signal")
		}
	case "stop", "status", "off", "trust":
		if arg != "" {
			L.ArgError(3, "this operation takes no fingerprint")
		}
	case "verify":
		arg = strings.ReplaceAll(arg, " ", "")
		raw, err := hex.DecodeString(arg)
		digits := len(arg) == 60 && strings.Trim(arg, "0123456789") == ""
		if !digits && (err != nil || (len(raw) != 20 && len(raw) != 56)) {
			L.ArgError(3, "enter the full fingerprint (40 or 112 hex digits) or the 60-digit Signal safety number checked out of band")
		}
	default:
		L.ArgError(2, "use start, stop, status, verify, trust or off")
	}
	if !s.allowSend() {
		L.RaiseError("OTR controls called too fast")
		return 0
	}
	h.OTR(network, name, op, arg)
	return 0
}
