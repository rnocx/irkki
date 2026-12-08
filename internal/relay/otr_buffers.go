package relay

import (
	"errors"
	"strings"
)

// OTRBuffers is implemented by sessions that encrypt private conversations
// themselves, as Injected does. WeeChat has its own plugin and does not.
type OTRBuffers interface {
	OTRRequire(id ID)
	OTRControl(id ID, operation, fingerprint string) ([]string, error)
}

// OTRByName gives an OTRBuffers session the person-keyed handle scripts use.
// Find turns what the user typed, such as "bob" or the buffer's own name, into
// a buffer, or says why it can't.
type OTRByName struct {
	Session OTRBuffers
	Find    func(name string) (ID, error)
}

func (o OTRByName) OTRRequire(peer string) {
	if id, err := o.Find(peer); err == nil {
		o.Session.OTRRequire(id)
	}
}

func (o OTRByName) OTRControl(peer, operation, fingerprint string) ([]string, error) {
	id, err := o.Find(peer)
	if err != nil {
		return nil, err
	}
	return o.Session.OTRControl(id, operation, fingerprint)
}

var (
	// ErrNoOTRBuffer asks the user to open the conversation first.
	ErrNoOTRBuffer = errors.New("open a private conversation with that person first")
	// ErrAmbiguousOTRBuffer is for a bare nickname that exists on two networks.
	ErrAmbiguousOTRBuffer = errors.New("that name matches conversations on more than one network; select the conversation and run the command there")
)

func foldName(s string) string {
	return strings.NewReplacer("[", "{", "]", "}", "\\", "|", "^", "~").Replace(strings.ToLower(s))
}

// matchKind says how a typed name relates to a buffer name: 2 for the same
// name, 1 for the person after "network / " or the last dot-separated part of
// "injected.network.person", 0 for no match. Names fold like IRC nicknames.
func matchKind(name, candidate string) int {
	name, candidate = foldName(name), foldName(candidate)
	switch {
	case name == "":
		return 0
	case name == candidate:
		return 2
	}
	if _, after, ok := strings.Cut(candidate, " / "); ok && after == name {
		return 1
	}
	if strings.HasSuffix(candidate, "."+name) {
		return 1
	}
	return 0
}

// MatchBufferName reports whether name, as typed, picks out a buffer.
func MatchBufferName(name, candidate string) bool { return matchKind(name, candidate) > 0 }

// PickBuffer resolves what the user typed to one buffer. The full name wins.
// A bare nickname must match exactly one buffer: with the same person on two
// networks, guessing could switch encryption off for the wrong one.
func PickBuffer(name string, buffers map[string]ID) (ID, error) {
	for _, want := range []int{2, 1} {
		var found []ID
		for candidate, id := range buffers {
			if matchKind(name, candidate) == want {
				found = append(found, id)
			}
		}
		switch len(found) {
		case 0:
		case 1:
			return found[0], nil
		default:
			return 0, ErrAmbiguousOTRBuffer
		}
	}
	return 0, ErrNoOTRBuffer
}
