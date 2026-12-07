package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/rnocx/irkki/internal/core"
)

// searchNets lists the networks whose chat Irkki logs. WeeChat Relay and
// Injected keep their own history on the server, so they stay out.
func (v *view) searchNets() []core.SearchNet {
	views := []*view{v}
	if v.workspace != nil {
		views = nil
		for _, n := range v.workspace.networks {
			views = append(views, n.view)
		}
	}
	var out []core.SearchNet
	for _, w := range views {
		if w == nil || w.roster == nil || (w.profile.Backend != "" && w.profile.Backend != "irc") {
			continue
		}
		out = append(out, core.SearchNet{ID: w.profile.ID, Name: w.profile.Name, Roster: w.roster})
	}
	return out
}

// searchHistory runs /search and shows the hits in a read-only dialog.
func (v *view) searchHistory(args string) {
	spec, err := core.ParseSearch(args)
	if err != nil {
		dialog.ShowInformation("Search", err.Error(), v.w)
		return
	}
	hits, err := core.RunSearch(spec, v.searchNets())
	if err != nil {
		dialog.ShowError(err, v.w)
		return
	}
	var b strings.Builder
	for i := len(hits) - 1; i >= 0; i-- {
		b.WriteString(plainIRC(hits[i].Line()))
		b.WriteByte('\n')
	}
	shown := strings.TrimRight(b.String(), "\n")
	if len(hits) == 0 {
		shown = "Nothing found."
	}
	body := widget.NewMultiLineEntry()
	body.Wrapping = fyne.TextWrapWord
	body.SetText(shown)
	// An Entry keeps the text selectable and copyable, but nobody should edit it.
	body.OnChanged = func(text string) {
		if text != shown {
			body.SetText(shown)
		}
	}
	title := fmt.Sprintf("Search: %d result(s), newest at the bottom", len(hits))
	d := dialog.NewCustom(title, "Close", container.NewScroll(body), v.w)
	d.Resize(fyne.NewSize(720, 460))
	d.Show()
}
