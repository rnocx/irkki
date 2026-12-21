//go:build cgo && !ci && !libotr

package gioui

// otrBuilt is false in builds without libotr: no OTR controls are shown.
const otrBuilt = false
