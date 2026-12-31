package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/rivo/tview"
)

func plainDraft(text string) bool {
	return strings.TrimSpace(text) != "" && (!strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") || strings.HasPrefix(text, "/me "))
}

// Check before clearing the composer, recording input or invoking Lua filters.
func (a *app) holdOfflineDraft(text string) bool {
	s := a.selected
	if s.n != nil && s.n.profile.Backend == "irkki" {
		// A plain message gets the review dialog below. A command gets a second look.
		if v := a.view(s); v.rebound {
			v.rebound = false
			if strings.HasPrefix(text, "/") && !plainDraft(text) {
				a.message("Restored draft · press Enter again to run it in " + clean(s.n.bufferPath(s.name)))
				return true
			}
		}
	}
	if s.n != nil && s.n.profile.Backend == "irkki" && s.n.status == "connected" && s.name != "Server" && !s.n.isRelayStatus(s.name) && (plainDraft(text) || strings.HasPrefix(strings.ToLower(text), "/msg ")) {
		if w, ok := s.n.remoteWindows[s.n.remote[s.name]]; ok && !w.writable {
			a.message(s.n.unwritable(s.name))
			return true
		}
	}
	// An offline chat listed beside this computer's own keeps what is typed in
	// it, for review once the link is back.
	if s.n != nil && s.n.profile.Backend == "irkki" && s.n.status != "connected" && s.name != "Server" && (plainDraft(text) || strings.HasPrefix(strings.ToLower(text), "/msg ")) {
		v := a.view(s)
		v.heldDraft, v.Draft = plainDraft(text), text
		a.message("Draft kept · " + clean(s.n.profile.Name) + " is offline")
		return true
	}
	if a.injectedReadOnly() && plainDraft(text) {
		a.message("Read-only token: send access required")
		return true
	}
	if s.n == nil || isVirtual(s) || s.name == "Server" || !plainDraft(text) {
		return false
	}
	v := a.view(s)
	if s.n.recovery.Active {
		v.heldDraft = true
		v.Draft = text
		a.message("Draft kept · nothing sent")
		return true
	}
	if !v.heldDraft {
		return false
	}
	generation := s.n.generation
	form := tview.NewForm().AddTextView("", clean(a.place(s))+"\n"+clean(text), 58, 4, false, true)
	form.AddButton("Keep editing", a.dismiss).AddButton("Send now", func() {
		a.dismiss()
		if a.selected != s || s.n.generation != generation || s.n.status != "connected" || a.input.GetText() != text {
			a.message("Destination or connection changed · draft kept")
			return
		}
		v.heldDraft = false
		a.input.SetText("")
		v.Draft = ""
		a.recordInput(text)
		a.typingSender.Sent()
		a.send(text)
	}).SetFocus(1)
	a.modal("Review offline draft", form)
	return true
}

func retryStatus(n *network) string {
	if !n.recovery.RetryAt.IsZero() {
		seconds := max(0, (time.Until(n.recovery.RetryAt)+time.Second-1)/time.Second)
		return fmt.Sprintf("retry in %ds", seconds)
	}
	return n.status
}

func (a *app) finishRecovery(n *network) {
	r := &n.recovery
	if !r.Active {
		return
	}
	r.Active = false
	r.RetryAt = time.Time{}
	a.chatCache = nil
	for _, b := range n.state.Buffers {
		key := n.state.Roster.Fold(b.Name)
		t := r.Targets[key]
		if t == nil {
			continue
		}
		if n.irc == nil || !n.irc.HasHistory() && !n.irc.HasCapability("znc.in/playback") {
			t.Missing = true
			continue
		}
		t.Waiting = true
		if n.irc.HasHistory() && !strings.HasPrefix(b.Name, "#") {
			a.requestHistory(n, b.Name, false)
		}
	}
	_, _, waiting, _ := r.Summary()
	if waiting == 0 {
		return
	}
	gen := n.generation
	time.AfterFunc(30*time.Second, func() {
		a.post(func() {
			if gen != n.generation {
				return
			}
			for key := range n.recovery.Targets {
				a.historyUnavailable(n, key)
			}
		})
	})
}

func (a *app) historyUnavailable(n *network, key string) {
	if t := n.recovery.Targets[key]; t != nil && t.Waiting {
		t.Waiting = false
		t.Missing = true
		a.render()
	}
}

func recoverySummary(n *network) string {
	count, buffers, waiting, missing := n.recovery.Summary()
	text := "Back online"
	if waiting > 0 {
		text = fmt.Sprintf("Rejoining and syncing · %d pending", waiting)
	}
	if count > 0 {
		text += fmt.Sprintf(" · %d recovered across %d buffers", count, buffers)
	}
	if missing > 0 {
		text += " · possible gaps since " + n.recovery.Lost.Format("15:04")
	}
	return text
}

func (a *app) networkStatus() { a.showNetworkStatus(a.selected.n) }
