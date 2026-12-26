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
func (a *app) searchCommand(text string, localOnly bool) bool {
	name, args, _ := strings.Cut(strings.TrimSpace(text), " ")
	if !strings.EqualFold(name, "/search") {
		return false
	}
	spec, err := core.ParseSearch(args)
	if err != nil {
		a.message(err.Error())
		return true
	}
	if n := a.selected.n; !localOnly && n != nil && core.IsWeeChatBackend(n.profile.Backend) {
		selected, gen, client := a.selected, n.generation, n.relay
		target := selected.name
		if spec.In != "" {
			target = ""
			server := n.metadata[selected.name].Local["server"]
			if spec.Net != "" {
				server = spec.Net
			}
			for name, meta := range n.metadata {
				if strings.EqualFold(name, spec.In) || strings.EqualFold(meta.Local["channel"], spec.In) && (server == "" || strings.EqualFold(server, meta.Local["server"])) {
					if target != "" {
						a.message("Select a WeeChat network or use net:server")
						return true
					}
					target = name
				}
			}
		}
		id, label := n.remote[target], n.profile.Name
		if spec.Net != "" && !strings.EqualFold(spec.Net, n.metadata[target].Local["server"]) && !strings.EqualFold(spec.Net, label) {
			a.message("Select that WeeChat network first")
			return true
		}
		a.message("Searching the latest 1,000 WeeChat lines…")
		a.remoteSearch++
		seq := a.remoteSearch
		go func() {
			hits, err := core.SearchWeeChat(client, id, label, target, spec)
			a.post(func() {
				if seq != a.remoteSearch || n.generation != gen || a.selected != selected || n.remote[target] != id {
					return
				}
				if err != nil {
					a.message(err.Error())
					return
				}
				a.showSearchHits(args, hits)
			})
		}()
		return true
	}
	hits, err := core.RunSearch(spec, a.searchNets())
	if err != nil {
		a.message("Search failed: " + err.Error())
		return true
	}
	a.showSearchHits(args, hits)
	return true
}

func (a *app) showSearchHits(args string, hits []core.SearchHit) {
	b := a.openWindow(searchWindow)
	b.Entries, b.Lines, b.Unread, b.Highlights = nil, nil, 0, 0
	a.chatCache = nil
	now := time.Now()
	b.Add(core.Entry{Text: fmt.Sprintf("%d result(s) for %q. Newest at the bottom.", len(hits), strings.TrimSpace(args)), At: now.Add(-time.Hour * 24 * 365 * 100)})
	for i := len(hits) - 1; i >= 0; i-- {
		b.Add(core.Entry{Text: clean(hits[i].Line()), At: hits[i].Record.At, Highlight: false})
	}
	a.selectBuffer(selection{a.windowsNet, b.Name})
}
