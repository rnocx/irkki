package tui

import (
	"sort"
	"strings"

	"github.com/rnocx/irkki/internal/core"
)

// mentionsName is the global virtual "Mentions" window: every highlight from
// all eligible network buffers in one read-only timeline.
const mentionsName = "Mentions"
const globalMentionsID = "__irkki_global_mentions__"

func isMentions(s selection) bool {
	return s.n != nil && s.name == mentionsName && s.n.profile.ID == globalMentionsID
}

// hasHighmon reports a network buffer named highmon (also "irc.x.highmon" and
// Injected/relay labels), which already does this job.
func (n *network) hasHighmon() bool {
	for _, b := range n.state.Buffers {
		for _, name := range []string{b.Name, n.bufferLabel(b.Name)} {
			low := strings.ToLower(name)
			if low == "highmon" || strings.HasSuffix(low, ".highmon") || strings.HasSuffix(low, "/highmon") {
				return true
			}
		}
	}
	return false
}

func (a *app) mentionsWindowFor() bool {
	if a.visual.HideMentions {
		return false
	}
	for _, n := range a.networks {
		if !n.hasHighmon() {
			return true
		}
	}
	return false
}

func (a *app) unreadMentions() int {
	total := 0
	for _, n := range a.networks {
		if n.hasHighmon() {
			continue
		}
		for _, b := range n.state.Buffers {
			total += b.Highlights
		}
	}
	return total
}

// markMentionsRead is what viewing the Mentions window does. Its badge counts
// every buffer's highlights, and a buffer only clears its own when it is
// opened, so without this the badge never went down however much had been read.
// Each buffer is read up to its newest highlight and the position is saved and
// synced like any other read.
func (a *app) markMentionsRead() {
	for _, n := range a.networks {
		if n.hasHighmon() {
			continue
		}
		for _, b := range n.state.Buffers {
			if _, changed := b.MarkHighlightsRead(); changed {
				a.view(selection{n, b.Name}).LocallyRead = true
				a.saveRead(n, b)
				a.syncRead(n, b)
			}
		}
	}
}

func (a *app) mentionsSelection() selection { return selection{a.mentions, mentionsName} }

func (a *app) mentionEntries() []core.Entry {
	var out []core.Entry
	for _, n := range a.networks {
		if n.hasHighmon() {
			continue
		}
		for _, b := range n.state.Buffers {
			for _, e := range b.Entries {
				if e.Highlight && e.Kind == core.EventNone {
					e.Text = "[" + a.mentionSource(n, b.Name) + "] " + e.Text
					out = append(out, e)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	if len(out) > 500 {
		out = out[len(out)-500:]
	}
	return out
}

// mentionSource keeps global mentions unambiguous when one relay or bouncer
// carries several IRC networks. Direct connections retain the shorter
// network/channel form.
func (a *app) mentionSource(n *network, bufferName string) string {
	meta, _ := n.described(bufferName)
	relayName := n.displayName()
	subnetwork := ""
	if n.profile.ParentID != "" {
		for _, parent := range a.networks {
			if parent.profile.ID == n.profile.ParentID {
				relayName = parent.displayName()
				break
			}
		}
		subnetwork = strings.TrimSpace(strings.TrimPrefix(n.profile.Name, relayName+" / "))
	}
	if subnetwork == "" && (n.grouped() || n.profile.Bouncer != "") {
		// The buffer tree uses the human-readable server field for grouped
		// rows. server_id is only an internal routing key and must not leak
		// into the global Mentions label.
		subnetwork = strings.TrimSpace(meta.Local["server"])
		if subnetwork == "" {
			subnetwork = serverOf(meta)
		}
	}
	channel := n.bufferLabel(bufferName)
	if a.flat(n) && subnetwork != "" {
		relayName, subnetwork = subnetwork, ""
	}
	parts := []string{relayName}
	if subnetwork != "" && !strings.EqualFold(subnetwork, relayName) {
		parts = append(parts, subnetwork)
	}
	if channel != "" {
		parts = append(parts, channel)
	}
	return strings.Join(parts, " / ")
}

// renderMentions fills the chat pane with the Mentions window.
func (a *app) renderMentions() {
	entries := a.mentionEntries()
	lines := []string{}
	if len(entries) == 0 {
		lines = append(lines, "No mentions yet. Lines that mention you in any network show up here.")
	}
	var prev core.Entry
	a.nickCtx = selection{}
	a.prepareRows(entries, a.chat)
	for i, e := range entries {
		if i > 0 && core.DayChanged(prev.At, e.At) {
			lines = append(lines, a.dayLine(e.At))
		}
		prev = e
		lines = append(lines, a.entryText(e))
	}
	a.chat.SetTitle(" Irkki / " + mentionsName + " · read-only ")
	if a.chatSelection == nil {
		a.chat.SetText(strings.Join(lines, "\n"))
		a.chat.ScrollToEnd()
	}
	a.nicks.SetText("")
	a.rendered = a.selected
}

// mentionsCommand handles /mentionwin [on|off].
func (a *app) mentionsCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || fields[0] != "/mentionwin" {
		return false
	}
	arg := ""
	if len(fields) > 1 {
		arg = fields[1]
	}
	show, ok := core.ParseToggle(arg, !a.visual.HideMentions)
	if !ok || len(fields) > 2 {
		a.message("Usage: /mentionwin [on|off]")
		return true
	}
	a.visual.HideMentions = !show
	a.saveVisual()
	if !show && isMentions(a.selected) {
		if len(a.networks) > 0 {
			a.selectBuffer(selection{a.networks[0], "Server"})
		}
		return true
	}
	a.render()
	if show {
		a.message("Mentions window shown (hidden on networks with a highmon buffer)")
	} else {
		a.message("Mentions window hidden")
	}
	return true
}
