package session

import (
	"fmt"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// Missed-line tracking. When a connection that was up drops, every buffer
// notes the time of its newest line. After the reconnect the server replays
// what it kept (IRCv3 chathistory, ZNC playback) and the lines newer than
// that mark are counted as recovered. A buffer whose server cannot replay, or
// whose replay never arrives, is marked as having a possible gap. The
// frontend shows the summary and offers to jump to the first recovered line.

// recoveryWait is how long a buffer may wait for its replay before it counts
// as a possible gap.
const recoveryWait = 30 * time.Second

// beginRecovery starts tracking after a drop. A drop during a recovery that
// is still running keeps the earlier marks, so the gap only ever grows.
func (n *Network) beginRecovery() {
	if n.IRC == nil && n.Client == nil {
		return
	}
	n.Recovery.Begin(time.Now())
	for _, b := range n.State.Buffers {
		if b.Name == "Server" {
			continue
		}
		since := n.Recovery.Lost
		if size := len(b.Entries); size > 0 {
			since = b.Entries[size-1].At
		}
		n.Recovery.TrackSince(n.Fold(b.Name), b.Name, since)
	}
}

// finishRecovery runs when the server accepts the new connection: it asks each
// tracked conversation for what it missed and gives the replay time to arrive.
func (n *Network) finishRecovery(gen int) {
	r := &n.Recovery
	if !r.Active {
		return
	}
	r.Active = false
	r.RetryAt = time.Time{}
	if n.Profile.Bouncer != "" && n.Profile.NetworkID == "" {
		*r = core.Recovery{} // a bouncer control login carries no chat
		return
	}
	for _, t := range r.Targets {
		if n.Closed.Has(n.State.Roster, t.Name) {
			continue
		}
		if n.IRC == nil || !n.IRC.HasHistory() && !n.IRC.HasCapability("znc.in/playback") {
			t.Missing = true
			continue
		}
		t.Waiting = true
		if !IsChannel(t.Name) && n.IRC.HasHistory() {
			n.RequestHistory(t.Name, false)
		}
	}
	if _, _, waiting, _ := r.Summary(); waiting == 0 {
		return
	}
	n.m.After(recoveryWait, func() {
		if n.Gen != gen {
			return
		}
		for _, t := range n.Recovery.Targets {
			if t.Waiting {
				t.Waiting, t.Missing = false, true
			}
		}
	})
}

// recovered files the replay of one buffer. before is the buffer as it was
// ahead of the batch, entries what it holds now.
func (n *Network) recovered(target string, before, entries []core.Entry, fullPage bool) {
	t := n.Recovery.Targets[n.Fold(target)]
	if t == nil || !t.Waiting {
		return
	}
	t.Finish(before, entries, fullPage)
	n.Diag.Restored(t.Count)
}

// historyFailed marks a buffer whose replay request failed.
func (n *Network) historyFailed(key string) {
	if t := n.Recovery.Targets[key]; t != nil && t.Waiting {
		t.Waiting, t.Missing = false, true
	}
}

// RecoverySummary is one line about the last interruption, or "" when there
// is nothing to report (no drop since the notice was dismissed, or nothing
// was missed).
func (n *Network) RecoverySummary() string {
	r := &n.Recovery
	if r.Lost.IsZero() || r.Active {
		return ""
	}
	count, buffers, waiting, missing := r.Summary()
	if count == 0 && waiting == 0 && missing == 0 {
		return ""
	}
	text := "Back online"
	if waiting > 0 {
		text = fmt.Sprintf("Syncing %d conversations", waiting)
	}
	if count > 0 {
		text += fmt.Sprintf(" · %d recovered across %d buffers", count, buffers)
	}
	if missing > 0 {
		text += " · possible gaps since " + r.Lost.Local().Format("15:04")
	}
	return text
}

// DismissRecovery clears the notice and the per-buffer marks.
func (n *Network) DismissRecovery() { n.Recovery = core.Recovery{} }

// Recovered lists the buffers that got lines back, in sidebar order, with the
// first recovered entry of each.
func (n *Network) Recovered() []RecoveredBuffer {
	var out []RecoveredBuffer
	for _, name := range n.AllBuffers() {
		t := n.Recovery.Targets[n.Fold(name)]
		if t == nil || t.Count == 0 && !t.Missing {
			continue
		}
		out = append(out, RecoveredBuffer{Name: name, Count: t.Count, Missing: t.Missing, First: t.First})
	}
	return out
}

// RecoveredBuffer is what one buffer got back after a reconnect.
type RecoveredBuffer struct {
	Name    string
	Count   int
	Missing bool // history may be incomplete
	First   core.Entry
}
