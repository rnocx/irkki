package tui

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

// Suspend conversations without closing them on the server or losing drafts.
// Classic keeps cached conversations visible during recovery. A relay host's
// networks listed beside this computer's own stay in the list too.
func (a *app) suspendConnectionBuffers(n *network) {
	if n.state == nil {
		return
	}
	if a.classic() && n.recovery.Active || a.flat(n) {
		for _, b := range n.state.Buffers {
			if b.Name == "Server" {
				continue
			}
			if n.recovery.Active {
				n.recovery.Track(n.state.Roster.Fold(b.Name), b)
			}
			s := selection{n, b.Name}
			v := a.view(s)
			if a.selected == s {
				v.Draft = a.input.GetText()
			}
			v.heldDraft = plainDraft(v.Draft)
		}
	} else {
		if a.selected.n == n && a.selected.name != "Server" {
			n.resumeBuffer = a.selected.name
			a.selectBuffer(selection{n, "Server"})
		}
		if a.splitSelection.n == n && a.splitSelection.name != "Server" {
			n.resumeSplitBuffer = a.splitSelection.name
			a.splitSelection.name = "Server"
		}
		if a.previous.n == n {
			a.previous = selection{}
		}
		server := n.state.Buffer("Server")
		for _, b := range n.state.Buffers {
			if b != server {
				n.offlineBuffers = append(n.offlineBuffers, b)
				b.Topic = ""
			}
		}
		n.state.Buffers = []*core.Buffer{server}
	}
	n.state.Roster = irc.NewRoster()
	n.groups = map[string]relay.Group{}
	n.parkedQueries = nil
	n.metadata = map[string]relay.Buffer{}
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.monitors = map[string]bool{}
	n.pending = nil
	n.topicAsked = nil
	n.historyPending = map[string]bool{}
	n.typing = nil
	if a.typingNet == n {
		a.typingSender.Stop()
		a.typingNet = nil
	}
	if a.job != nil && a.job.n == n {
		a.cancelShare()
	}
	a.completion = nil
	a.completionRequest++
	a.completionBusy = false
	a.refreshTyping()
}

func (a *app) restoreConnectionBuffers(n *network) {
	for _, b := range n.offlineBuffers {
		if !n.closed.Has(n.state.Roster, b.Name) {
			var current *core.Buffer
			for _, existing := range n.state.Buffers {
				if n.state.Roster.Same(existing.Name, b.Name) {
					current = existing
					break
				}
			}
			if current == nil {
				n.state.Buffers = append(n.state.Buffers, b)
			} else {
				for _, e := range b.Entries {
					current.Add(e)
				}
			}
		}
	}
	n.offlineBuffers = nil
	if n.resumeBuffer != "" && a.selected == (selection{n, "Server"}) {
		for _, b := range n.state.Buffers {
			if n.state.Roster.Same(b.Name, n.resumeBuffer) {
				a.selectBuffer(selection{n, b.Name})
				break
			}
		}
	}
	n.resumeBuffer = ""
	if n.resumeSplitBuffer != "" && a.splitSelection == (selection{n, "Server"}) {
		for _, b := range n.state.Buffers {
			if n.state.Roster.Same(b.Name, n.resumeSplitBuffer) {
				a.splitSelection.name = b.Name
				break
			}
		}
	}
	n.resumeSplitBuffer = ""
	a.finishRecovery(n)
}

func (a *app) refreshConnectionBanner() {
	lines := []string{}
	a.bannerNetworks = nil
	watching := false
	for _, n := range a.networks {
		watching = watching || !n.recovery.RetryAt.IsZero()
		if a.classic() && n.status == "connected" && !n.recovery.Lost.IsZero() {
			if summary := recoverySummary(n); summary != "" {
				a.bannerNetworks = append(a.bannerNetworks, n)
				lines = append(lines, clean(n.displayName()+" · "+summary+" · Details"))
			}
			continue
		}
		if n.status == "" || n.status == "connected" {
			continue
		}
		// Put the state first so it survives a narrow window or a long name.
		text := retryStatus(n) + " · " + n.displayName()
		if a.classic() {
			text += " · Details"
		}
		if n.connectionError != "" {
			if n.status != "disconnected" {
				text = "Disconnected · " + text
			}
			reason := []rune(n.connectionError)
			if len(reason) > 240 {
				reason = append(reason[:240], '…')
			}
			text += " · " + string(reason)
		}
		a.bannerNetworks = append(a.bannerNetworks, n)
		lines = append(lines, clean(text))
	}
	a.retryWatch.Store(watching)
	if len(lines) > 3 {
		lines = lines[:3]
	}
	a.connectionBanner.SetText(strings.Join(lines, "\n"))
	if a.connectionBannerRows != len(lines) {
		a.clearChatSelection()
		a.connectionBannerRows = len(lines)
		a.buildRoot()
	}
}
