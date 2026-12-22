//go:build libsignal && libotr && cgo

package injected

import "testing"

// The same conversation as the OTR tests, over the Signal protocol.
func TestSignalInjectedStartedByUs(t *testing.T)   { talkEncrypted(t, "signal", "?SIG1|", true) }
func TestSignalInjectedStartedByPeer(t *testing.T) { talkEncrypted(t, "signal", "?SIG1|", false) }
