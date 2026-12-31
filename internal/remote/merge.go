package remote

import "github.com/rnocx/irkki/internal/core"

// Source is one window's lines and the name they are shown under.
type Source struct {
	Tag     string
	Entries []core.Entry
}

// Line is an entry of a merged window.
type Line struct {
	Tag string
	core.Entry
}

// MergeWindows shows several windows as one. The earliest head goes next, and each
// source keeps its own order, so a host with a wrong clock can't scramble its
// lines.
func MergeWindows(sources []Source) []Line {
	var out []Line
	for {
		next := -1
		for i, s := range sources {
			if len(s.Entries) > 0 && (next < 0 || s.Entries[0].At.Before(sources[next].Entries[0].At)) {
				next = i
			}
		}
		if next < 0 {
			return out
		}
		out = append(out, Line{sources[next].Tag, sources[next].Entries[0]})
		sources[next].Entries = sources[next].Entries[1:]
	}
}
