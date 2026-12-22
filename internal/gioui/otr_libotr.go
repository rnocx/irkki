//go:build cgo && !ci && libotr

package gioui

// otrBuilt is true when the binary links libotr (-tags libotr), so the
// end-to-end controls are offered. Plain builds report OTR unavailable and
// show no controls, as the Fyne client did.
const otrBuilt = true
