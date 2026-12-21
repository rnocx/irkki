package ui

import (
	"fmt"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/rnocx/irkki/internal/core"
)

type catchSettings struct {
	enabled  bool
	mode     string
	channels []core.CatchUpChannel
}

func (s *workspace) loadCatchUp(t core.ThemeSettings) {
	s.catchUp = catchSettings{t.CatchUp, t.CatchUpMode, t.CatchUpChannels}
	if s.review != nil && s.review.query == nil && (len(s.review.tabs) > 0) != t.CatchUp {
		s.closePane()
	}
}

// Relay groups display short labels, but Classic stores the parent connection
// and full backend buffer name. Keep the two frontends' selections compatible.
func (v *view) catchChannel(target string) core.CatchUpChannel {
	ch := core.CatchUpChannel{Profile: v.profile.ID, Buffer: target}
	if c, ok := v.client.(*relayCommands); ok {
		if b, ok := c.buffer(target); ok && b.Name != "" {
			ch.Buffer = b.Name
			if v.relayOwner != nil {
				ch.Profile = v.relayOwner.profile.ID
			}
		}
	}
	return ch
}

func (v *view) matchesCatch(ch core.CatchUpChannel) func(core.CatchUpChannel) bool {
	return func(other core.CatchUpChannel) bool {
		return other.Profile == ch.Profile && v.roster.Same(other.Buffer, ch.Buffer)
	}
}

func (c catchSettings) includes(v *view, target string) bool {
	if target == "Server" {
		return false
	}
	if c.mode != "only" && c.mode != "exclude" {
		return true
	}
	selected := isChannel(target) && slices.ContainsFunc(c.channels, v.matchesCatch(v.catchChannel(target)))
	return selected == (c.mode == "only")
}

func (c catchSettings) unread(v *view, target string) bool {
	return v.counts.Unread(target) > 0 && c.includes(v, target) && (!v.profile.BufferFlag(v.roster, target, core.FlagMute) || v.counts.Highlights(target) > 0)
}

func (s *workspace) catchCount() int {
	total := 0
	for _, n := range s.networks {
		for _, target := range n.view.channels {
			if s.catchUp.unread(n.view, target) {
				total++
			}
		}
	}
	return total
}

func (v *view) catchSettingsDialog() {
	s := v.workspace
	if s == nil {
		return
	}
	enabled := widget.NewCheck("Enable Catch up", nil)
	enabled.SetChecked(s.catchUp.enabled)
	modes := []string{"", "only", "exclude"}
	mode := widget.NewSelect([]string{"All conversations", "Only selected channels", "Exclude selected channels"}, nil)
	mode.SetSelectedIndex(max(0, slices.Index(modes, s.catchUp.mode)))
	type option struct {
		ch  core.CatchUpChannel
		box *widget.Check
	}
	var choices []option
	list := container.NewVBox()
	add := func(ch core.CatchUpChannel, label string, on bool) {
		box := widget.NewCheck(label, nil)
		box.SetChecked(on)
		choices = append(choices, option{ch, box})
		list.Add(box)
	}
	remaining := slices.Clone(s.catchUp.channels)
	for _, n := range s.networks {
		for _, target := range n.view.channels {
			if !isChannel(target) {
				continue
			}
			ch := n.view.catchChannel(target)
			match := n.view.matchesCatch(ch)
			add(ch, n.view.profile.Name+" / "+target, slices.ContainsFunc(remaining, match))
			remaining = slices.DeleteFunc(remaining, match)
		}
	}
	for _, ch := range remaining {
		add(ch, ch.Profile+" / "+ch.Buffer+" (closed)", true)
	}
	if len(choices) == 0 {
		list.Add(widget.NewLabel("No open channels"))
	}
	hint := widget.NewLabel("Only selected channels excludes private messages. Filters leave Saved, alerts and regular unread badges unchanged.")
	hint.Wrapping = fyne.TextWrapWord
	body := container.NewBorder(container.NewVBox(enabled, mode), hint, nil, nil, container.NewVScroll(list))
	d := dialog.NewCustomConfirm("Catch up channels", "Save", "Cancel", body, func(ok bool) {
		if !ok {
			return
		}
		var channels []core.CatchUpChannel
		for _, item := range choices {
			if item.box.Checked {
				channels = append(channels, item.ch)
			}
		}
		var updated core.ThemeSettings
		err := core.UpdateConfig(func(cfg *core.Config) error {
			cfg.Theme.CatchUp = enabled.Checked
			cfg.Theme.CatchUpMode = modes[mode.SelectedIndex()]
			cfg.Theme.CatchUpChannels = channels
			updated = cfg.Theme
			return nil
		})
		if err != nil {
			dialog.ShowError(err, v.w)
			return
		}
		s.loadCatchUp(updated)
		s.refreshTree()
	}, v.w)
	d.Resize(fyne.NewSize(440, 410))
	d.Show()
}

// Store bookmarks on the retained lines themselves. Trimming history or
// closing a buffer drops its bookmarks without a second copy of the message.
func (v *view) toggleSaved(ref mentionRef) {
	for i, line := range v.history[ref.Buffer] {
		if line.ID != ref.ID {
			continue
		}
		v.history[ref.Buffer][i].Saved = !line.Saved
		if ref.Buffer == v.target && v.transcriptVisible() {
			v.renderLines()
		}
		if v.workspace != nil {
			v.workspace.refreshTree()
		}
		if line.Saved {
			v.flashStatus("Removed from Saved")
		} else {
			v.flashStatus("Message saved")
		}
		return
	}
}

type reviewResult struct {
	networkMention
	unread   int
	priority bool
}

func matchesLine(v *view, target string, line chatLine, terms []string) bool {
	var text string
	for _, term := range terms {
		key, value, _ := strings.Cut(term, ":")
		switch {
		case key == "from" && value != "":
			if !v.roster.Same(line.Author, value) {
				return false
			}
		case key == "network" && value != "":
			if !strings.Contains(strings.ToLower(v.profile.Name), value) {
				return false
			}
		case key == "in" && value != "":
			if !v.roster.Same(target, value) {
				return false
			}
		case term == "has:link":
			if !linkPattern.MatchString(line.Text) {
				return false
			}
		default:
			if text == "" {
				text = strings.ToLower(line.At.Format("15:04:05") + " " + line.Author + " " + plainIRC(line.Text))
			}
			if !strings.Contains(text, term) {
				return false
			}
		}
	}
	return true
}

func (s *workspace) reviewRows(tab, query string, all bool) []reviewResult {
	var rows []reviewResult
	terms := strings.Fields(strings.ToLower(query))
	if tab == "Search" && len(terms) == 0 {
		return nil
	}
	for _, n := range s.networks {
		v := n.view
		for _, target := range v.channels {
			if tab == "Unread" && !s.catchUp.unread(v, target) || tab == "Mentions" && !s.catchUp.includes(v, target) || tab == "Search" && !all && (n != s.active || target != v.target) {
				continue
			}
			muted := v.profile.BufferFlag(v.roster, target, core.FlagMute)
			hidden := v.hideEvents || v.profile.BufferFlag(v.roster, target, core.FlagHideEvents)
			row := reviewResult{networkMention: networkMention{view: v, ref: mentionRef{Buffer: target}}}
			for _, line := range v.history[target] {
				if hidden && line.Kind.Hideable() {
					continue
				}
				switch tab {
				case "Unread":
					if !line.Unread || muted && !line.Highlight {
						continue
					}
				case "Mentions":
					if !line.Highlight && (isChannel(target) || line.Author == "" || v.roster.Same(line.Author, v.nick) || line.Kind != core.EventNone) {
						continue
					}
				case "Saved":
					if !line.Saved {
						continue
					}
				case "Search":
					if !matchesLine(v, target, line, terms) {
						continue
					}
				}
				row.ref.ID, row.line = line.ID, line
				if tab == "Unread" {
					break
				}
				rows = append(rows, row)
			}
			if tab == "Unread" {
				row.priority = v.counts.Highlights(target) > 0
				row.unread = v.counts.Unread(target)
				rows = append(rows, row)
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b reviewResult) int {
		if a.priority != b.priority {
			if a.priority {
				return -1
			}
			return 1
		}
		return b.line.At.Compare(a.line.At)
	})
	return rows
}

func (r reviewResult) label() string {
	text := r.view.profile.Name + " / " + r.ref.Buffer
	if r.unread > 0 {
		text += fmt.Sprintf("  ·  %d unread", r.unread)
	}
	if r.priority {
		text += "  ·  highlight"
	}
	if r.ref.ID != 0 {
		text += "  ·  " + r.line.At.Format("15:04")
	}
	return text
}
