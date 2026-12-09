package otr

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// sigPrefix starts every Signal frame. The OTR prefix stays "?OTR", so each
// engine only ever sees frames meant for it.
const sigPrefix = "?SIG1|"

// IsFrame reports whether text is an end-to-end protocol frame from either
// engine, as opposed to something a person typed. Transports use it to keep
// ciphertext out of chat and plaintext out of the protocol path.
func IsFrame(text string) bool {
	return strings.HasPrefix(text, "?OTR") || strings.HasPrefix(text, sigPrefix)
}

// IsSignalFrame reports whether text belongs to the Signal engine.
func IsSignalFrame(text string) bool { return strings.HasPrefix(text, sigPrefix) }

// Protocols a contact can use.
const (
	ProtoOTR    = "otr"
	ProtoSignal = "signal"
)

// ErrSignalUnavailable is what a build without libsignal reports.
var ErrSignalUnavailable = errors.New("Signal is unavailable in this build; it needs CGO_ENABLED=1 and -tags libsignal")

// Joiner puts back OTR frames that something on the way split in two. A
// backend that caps message text below the frame size sends the head as one
// line and the tail as another with no "?OTR" in front, and neither half is
// usable alone. The head is held, the next bare line from the same sender is
// appended, and the whole frame comes out once it is complete.
type Joiner struct {
	mu   sync.Mutex
	held map[string]heldFrame
}

type heldFrame struct {
	text string
	at   time.Time
}

const (
	joinWindow = 15 * time.Second
	joinMax    = 8192
)

// unfinished reports whether text is the start of an OTR frame that stops
// before its end marker. Encoded messages end in "." and fragments in ",".
func unfinished(text string) bool {
	switch {
	case strings.HasPrefix(text, "?OTR:"):
		return !strings.HasSuffix(text, ".")
	case strings.HasPrefix(text, "?OTR|"), strings.HasPrefix(text, "?OTR,"):
		parts := strings.Split(text, ",")
		return !(len(parts) == 5 && parts[3] != "" && parts[4] == "")
	}
	return false
}

// continuation reports whether text could be the tail of a split frame.
func continuation(text string) bool {
	if text == "" || len(text) > 600 {
		return false
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("+/=.,|", c) >= 0) {
			return false
		}
	}
	return true
}

// Join takes one incoming line from peer. It returns the text to process and
// whether the line was swallowed because more of its frame is still to come.
func (j *Joiner) Join(peer, text string, now time.Time) (string, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	key := Fold(peer)
	h, ok := j.held[key]
	if ok {
		delete(j.held, key)
		if now.Sub(h.at) <= joinWindow && !IsFrame(text) && continuation(text) && len(h.text)+len(text) <= joinMax {
			text = h.text + text
		} else if now.Sub(h.at) <= joinWindow && !IsFrame(text) {
			return text, false
		}
	}
	if unfinished(text) && len(text) <= joinMax {
		if j.held == nil {
			j.held = map[string]heldFrame{}
		}
		if len(j.held) >= 64 {
			for k, v := range j.held {
				if now.Sub(v.at) > joinWindow {
					delete(j.held, k)
				}
			}
		}
		if len(j.held) < 64 {
			j.held[key] = heldFrame{text, now}
			return "", true
		}
	}
	return text, false
}
