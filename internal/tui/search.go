package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// searchWindow is the read-only window /search fills in.
const searchWindow = "Search"

// searchNets lists the networks whose chat Irkki logs: direct IRC only, since
// WeeChat Relay and Injected keep their own history on the server.
func (a *app) searchNets() []core.SearchNet {
	var out []core.SearchNet
	for _, n := range a.networks {
		if n.state == nil || (n.profile.Backend != "" && n.profile.Backend != "irc") {
			continue
		}
		out = append(out, core.SearchNet{ID: n.profile.ID, Name: n.profile.Name, Roster: n.state.Roster})
	}
	return out
}

// searchCommand handles /search and reports whether text was that command.
func (a *app) searchCommand(text string) bool {
	name, args, _ := strings.Cut(strings.TrimSpace(text), " ")
	if !strings.EqualFold(name, "/search") {
		return false
	}
	spec, err := core.ParseSearch(args)
	if err != nil {
		a.message(err.Error())
		return true
	}
	hits, err := core.RunSearch(spec, a.searchNets())
	if err != nil {
		a.message("Search failed: " + err.Error())
		return true
	}
	b := a.openWindow(searchWindow)
	b.Entries, b.Lines, b.Unread, b.Highlights = nil, nil, 0, 0
	a.chatCache = nil
	now := time.Now()
	b.Add(core.Entry{Text: fmt.Sprintf("%d result(s) for %q. Newest at the bottom.", len(hits), strings.TrimSpace(args)), At: now.Add(-time.Hour * 24 * 365 * 100)})
	for i := len(hits) - 1; i >= 0; i-- {
		b.Add(core.Entry{Text: clean(hits[i].Line()), At: hits[i].Record.At, Highlight: false})
	}
	a.selectBuffer(selection{a.windowsNet, b.Name})
	return true
}
