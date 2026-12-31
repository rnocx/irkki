package tui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
)

// A bouncer can replay what you sent under an earlier nick, and it then looks
// like a message from someone else. The relay host remembers your nicks per
// network and server so it can keep those lines to itself.

const maxUsedNicks = 1000

type usedNicks struct {
	// path is empty in tests, which keeps the list in memory.
	path string
	seen map[string][]string
}

func (u *usedNicks) load() {
	config, err := core.ConfigPath()
	if err != nil {
		return
	}
	u.path = filepath.Join(filepath.Dir(config), "relay-nicks.json")
	if !u.merge() {
		// Leave a file we can't read for its owner to look at.
		u.path = ""
	}
}

// merge adds the saved nicks, including those another instance wrote.
func (u *usedNicks) merge() bool {
	data, err := os.ReadFile(u.path)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	var saved map[string][]string
	if err != nil || json.Unmarshal(data, &saved) != nil {
		return false
	}
	for key, nicks := range saved {
		for _, nick := range nicks {
			u.add(key, nick)
		}
	}
	return true
}

// add keeps the earliest nicks when the list is full, so later renames can't
// push an old one out.
func (u *usedNicks) add(key, nick string) bool {
	if slices.Contains(u.seen[key], nick) || len(u.seen[key]) >= maxUsedNicks {
		return false
	}
	if u.seen == nil {
		u.seen = make(map[string][]string)
	}
	u.seen[key] = append(u.seen[key], nick)
	return true
}

func nickKey(n *network, server string) string {
	id := n.profile.ID
	if id == "" {
		id = n.profile.Name
	}
	return id + "\x00" + server
}

func (u *usedNicks) note(n *network, server, nick string) {
	key, nick := nickKey(n, server), otr.Fold(nick)
	if nick == "" || !u.add(key, nick) || u.path == "" || !u.merge() {
		return
	}
	data, err := json.Marshal(u.seen)
	if err != nil || os.MkdirAll(filepath.Dir(u.path), 0o700) != nil {
		return
	}
	// Replace the file whole, so an interrupted write can't empty the list.
	temp := u.path + ".tmp"
	if os.WriteFile(temp, data, 0o600) == nil {
		_ = os.Rename(temp, u.path)
	}
}

func (u *usedNicks) has(n *network, server, nick string) bool {
	return slices.Contains(u.seen[nickKey(n, server)], otr.Fold(nick))
}

// withoutOwn drops lines signed with one of your nicks.
func (u *usedNicks) withoutOwn(n *network, server string, entries []core.Entry) []core.Entry {
	mine := func(e core.Entry) bool { return e.Personal && u.has(n, server, e.Author) }
	if !slices.ContainsFunc(entries, mine) {
		return entries
	}
	return slices.DeleteFunc(slices.Clone(entries), mine)
}
