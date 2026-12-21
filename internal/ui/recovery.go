package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func draftText(text string) bool {
	return strings.TrimSpace(text) != "" && (!strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") || strings.HasPrefix(strings.ToLower(text), "/me "))
}

func (v *view) trackDraft(text string) {
	if v.target == "Server" {
		return
	}
	if !draftText(text) {
		delete(v.heldDrafts, v.target)
	} else if v.recovery.Active {
		v.heldDrafts[v.target] = true
	}
	v.refreshDraftReview()
}

func (v *view) holdDraft(text string) bool {
	if v.target == "Server" || !draftText(text) {
		return false
	}
	if v.recovery.Active {
		v.drafts[v.target] = text
		v.heldDrafts[v.target] = true
		v.flashStatus("Draft kept · nothing sent")
		return true
	}
	if v.heldDrafts[v.target] {
		v.refreshDraftReview()
		return true
	}
	return false
}

func (v *view) refreshDraftReview() {
	if v.draftReview == nil {
		return
	}
	if !v.ready || !v.heldDrafts[v.target] || !draftText(v.input.Text) || v.workspace != nil && v.workspace.paneShowing(v) {
		v.draftReview.Hide()
		return
	}
	v.draftDestination.SetText("Unsent draft → " + v.profile.Name + " / " + v.target)
	v.draftReview.Show()
}
func (v *view) keepEditing() {
	delete(v.heldDrafts, v.target)
	v.refreshDraftReview()
	v.w.Canvas().Focus(v.input)
}
func (v *view) sendReviewed() {
	if !v.ready || v.client == nil || !v.heldDrafts[v.target] || !v.draftReview.Visible() || !v.transcriptVisible() || !draftText(v.input.Text) {
		return
	}
	if isChannel(v.target) && !v.isRelay() && !v.roster.Has(v.target) {
		v.flashStatus("Wait for the channel to rejoin")
		return
	}
	v.keepEditing()
	v.send(v.input.Text)
}

func (v *view) beginRecovery() {
	if !v.ready && !v.recovery.Active {
		return
	}
	v.recovery.Begin(time.Now())
	v.drafts[v.target] = v.input.Text
	for _, target := range v.channels {
		if target == "Server" {
			continue
		}
		if draftText(v.drafts[target]) {
			v.heldDrafts[target] = true
		}
		since := v.recovery.Lost
		if lines := v.history[target]; len(lines) > 0 {
			since = lines[len(lines)-1].At
		}
		v.recovery.TrackSince(v.roster.Fold(target), target, since)
	}
}

func (v *view) finishRecovery() {
	if !v.recovery.Active {
		return
	}
	v.recovery.Active = false
	v.recovery.RetryAt = time.Time{}
	v.emitScript("reconnected")
	for _, t := range v.recovery.Targets {
		if v.closedBuffers.Has(v.roster, t.Name) {
			continue
		}
		if v.isRelay() {
			t.Waiting = true
			continue
		}
		if v.client == nil || v.bouncerControl || !v.client.HasHistory() && !v.client.HasCapability("znc.in/playback") {
			t.Missing = true
			continue
		}
		t.Waiting = true
		if !isChannel(t.Name) && v.client.HasHistory() {
			v.requestHistory(t.Name, false)
		}
	}
	v.updateComposer()
	v.refreshMembers()
	v.refreshRecovery()
	_, _, waiting, _ := v.recovery.Summary()
	if waiting == 0 || v.connectionContext == nil {
		return
	}
	gen, ctx := v.generation, v.connectionContext
	time.AfterFunc(30*time.Second, func() {
		if ctx.Err() != nil {
			return
		}
		fyne.Do(func() {
			if gen != v.generation {
				return
			}
			for _, t := range v.recovery.Targets {
				if t.Waiting {
					t.Waiting = false
					t.Missing = true
				}
			}
			v.refreshRecovery()
		})
	})
}

func (v *view) refreshRecovery() {
	if v.workspace == nil {
		v.refreshConnectionBanner()
		return
	}
	for _, n := range v.workspace.networks {
		n.view.refreshConnectionBanner()
	}
}

func (v *view) historyFailed(key string) {
	if t := v.recovery.Targets[key]; t != nil && t.Waiting {
		t.Waiting = false
		t.Missing = true
		v.refreshRecovery()
	}
}

// The desktop timeline has already removed duplicate IDs and fingerprints.
// Only newly inserted lines still present after trimming can be reviewed.
func (v *view) recovered(target string, merged []chatLine, previous uint64, full bool) {
	t := v.recovery.Targets[v.roster.Fold(target)]
	if t == nil || !t.Waiting {
		return
	}
	var added []core.Entry
	for _, line := range merged {
		if line.ID > previous {
			added = append(added, core.Entry{ID: strconv.FormatUint(line.ID, 10), At: line.At})
		}
	}
	t.Finish(nil, added, full)
	v.diagnostics.Restored(t.Count)
	if v.isRelay() {
		t.Missing = true
	}
	v.refreshRecovery()
}
func (v *view) recoveredID(target string) uint64 {
	if t := v.recovery.Targets[v.roster.Fold(target)]; t != nil && t.Count > 0 {
		id, _ := strconv.ParseUint(t.First.ID, 10, 64)
		return id
	}
	return 0
}

func (v *view) recoverySummary() string {
	count, buffers, waiting, missing := v.recovery.Summary()
	text := "Back online"
	if waiting > 0 {
		text = fmt.Sprintf("Syncing %d conversations", waiting)
	}
	if count > 0 {
		text += fmt.Sprintf(" · %d recovered across %d buffers", count, buffers)
	}
	if missing > 0 {
		text += " · possible gaps since " + v.recovery.Lost.Format("15:04")
	}
	return text
}

func (v *view) reviewHistory(target string) {
	if !slices.Contains(v.channels, target) {
		return
	}
	v.jumpBuffer(target)
	id := v.recoveredID(target)
	for _, o := range v.feed.Objects {
		if box, ok := o.(*messageBox); ok && box.line.ID == id {
			v.scroll.ScrollToOffset(fyne.NewPos(0, max(0, o.Position().Y-28)))
			return
		}
	}
	v.flashStatus("Recovered messages are no longer in scrollback")
}

func (v *view) canRetryNow() bool {
	return !v.ready && v.relayOwner == nil && (v.connectionContext == nil || v.connectionContext.Err() != nil)
}

func (v *view) retryNow() {
	if v.relayOwner != nil {
		v.relayOwner.retryNow()
		return
	}
	if v.sessionContext == nil || v.sessionContext.Err() != nil || v.profile.ID == "" {
		v.connectDialog()
		return
	}
	if v.ready {
		v.beginRecovery()
		v.startProfileHere(v.profile, v.sessionPassword)
		return
	}
	if v.connectionContext != nil && v.connectionContext.Err() == nil {
		return
	}
	v.dialSession(v.sessionContext, v.sessionID)
}

func (v *view) cancelRetry() {
	if v.recovery.RetryAt.IsZero() {
		return
	}
	v.generation++
	v.recovery.RetryAt = time.Time{}
	v.diagnostics.Retry(0)
	v.recovery.RetryPaused = true
	v.setConnectionStatus("Offline · retry canceled")
}

func (v *view) awayEvent(m irc.Message) {
	nick := m.Nick()
	away := false
	switch m.Command {
	case "AWAY":
		away = len(m.Params) > 0 && m.Params[0] != ""
	case "305", "306":
		nick = v.nick
		away = m.Command == "306"
	default:
		return
	}
	v.workspace.emitScript("away_changed", map[string]any{"network": v.profile.Name, "nick": nick, "away": away})
}
