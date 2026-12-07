package core

import "github.com/rnocx/irkki/internal/irc"

// Per-buffer settings a user, or a script they approved, can turn on.
const (
	// FlagMute keeps a buffer quiet: no alerts, and no plain unread count. A
	// mention in it still shows as a highlight.
	FlagMute = "mute"
	// FlagHideEvents hides join, part and quit lines in one buffer, on top of
	// the global setting.
	FlagHideEvents = "hide_events"
)

// ValidFlag reports whether name is a per-buffer setting.
func ValidFlag(name string) bool { return name == FlagMute || name == FlagHideEvents }

func (p *Profile) flagMap(flag string) *map[string]bool {
	if flag == FlagMute {
		return &p.MutedBuffers
	}
	return &p.QuietBuffers
}

// BufferFlag reports whether flag is on for the named buffer.
func (p Profile) BufferFlag(r *irc.Roster, name, flag string) bool {
	if !ValidFlag(flag) {
		return false
	}
	return (*p.flagMap(flag))[r.Fold(name)]
}

// SetBufferFlag turns flag on or off for the named buffer. The map is replaced,
// not edited in place, so a copy of the profile never shares it.
func (p *Profile) SetBufferFlag(r *irc.Roster, name, flag string, on bool) {
	if !ValidFlag(flag) {
		return
	}
	m := p.flagMap(flag)
	out := map[string]bool{}
	for k, v := range *m {
		out[k] = v
	}
	if on {
		out[r.Fold(name)] = true
	} else {
		delete(out, r.Fold(name))
	}
	if len(out) == 0 {
		out = nil
	}
	*m = out
}
