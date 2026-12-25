//go:build cgo && !ci

package gioui

import (
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func TestDraftText(t *testing.T) {
	for in, want := range map[string]bool{"hello": true, "  ": false, "": false, "/join #x": false, "//literal": true, "/me waves": true, "/ME waves": true} {
		if got := draftText(in); got != want {
			t.Errorf("draftText(%q) = %v", in, got)
		}
	}
}

func TestDraftsSurviveBufferSwitches(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	a.selectBuffer(n, "#irkki")
	a.input.SetText("half a thought")
	a.selectBuffer(n, "#development")
	if a.input.Text() != "" {
		t.Fatalf("a fresh buffer starts empty, got %q", a.input.Text())
	}
	a.input.SetText("other draft")
	a.selectBuffer(n, "#irkki")
	if a.input.Text() != "half a thought" {
		t.Errorf("draft lost on switch: %q", a.input.Text())
	}
	a.selectBuffer(n, "#development")
	if a.input.Text() != "other draft" {
		t.Errorf("second draft lost: %q", a.input.Text())
	}
}

func TestSubmitWhileOfflineKeepsTheDraft(t *testing.T) {
	a := demoApp(t) // demo networks have no live client: they cannot send
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	a.selectBuffer(n, "#irkki")
	a.input.SetText("typed while offline")
	a.submitInput()
	if a.input.Text() != "typed while offline" {
		t.Fatalf("the draft must stay in the input, got %q", a.input.Text())
	}
	if !n.view("#irkki").held {
		t.Error("the draft should be marked held")
	}
	if a.flash != "Draft kept · nothing sent" {
		t.Errorf("flash = %q", a.flash)
	}
	for _, e := range n.State.Buffer("#irkki").Entries {
		if e.Text == "<rnocx> typed while offline" {
			t.Error("nothing may be sent or echoed")
		}
	}
	// Commands are not drafts and still run.
	a.input.SetText("/events on")
	a.submitInput()
	if a.input.Text() != "" {
		t.Errorf("commands are not held: %q", a.input.Text())
	}
}

func TestReconnectedDraftNeedsReview(t *testing.T) {
	srv := newFakeServer(t)
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	p := core.Profile{ID: "d1", Name: "Test", Address: srv.ln.Addr().String(), Nick: "tester", DisableTLS: true, Channels: []string{"#go"}}
	a.mgr.Lock()
	a.connectProfile(p, "")
	n := a.networks()[0]
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(n); a.mgr.Unlock() })
	waitFor(t, a, "autojoin", func() bool { return n.Ready && len(n.State.Roster.Members("#go")) == 3 })

	a.mgr.Lock()
	a.selectBuffer(n, "#go")
	a.noteOutages() // sees the network up
	a.input.SetText("see you after the outage")
	a.trackDraft()
	// The link drops.
	n.Ready, n.Client = false, nil
	a.noteOutages()
	v := n.view("#go")
	if !v.held {
		t.Fatal("a draft present at connection loss must be held")
	}
	a.submitInput()
	if a.input.Text() == "" {
		t.Fatal("Enter while down must not discard the draft")
	}
	a.mgr.Unlock()
}

func TestHeldDraftIsSentOnlyFromTheReviewBar(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	n.Client = demoOTRClient{} // connected again
	a.selectBuffer(n, "#irkki")
	a.input.SetText("held line")
	v := n.view("#irkki")
	v.held = true
	if !a.heldDraftVisible() {
		t.Fatal("the review bar should show for a held draft on a connected network")
	}
	a.submitInput()
	if a.input.Text() != "held line" || a.flash != "Review the unsent draft first" {
		t.Fatalf("Enter must not send a held draft: input=%q flash=%q", a.input.Text(), a.flash)
	}
	a.keepEditing()
	if v.held || a.heldDraftVisible() {
		t.Error("Keep editing releases the hold")
	}
	v.held = true
	a.sendReviewed()
	if a.input.Text() != "" || v.held {
		t.Errorf("Send clears the input and the hold: %q held=%v", a.input.Text(), v.held)
	}
	a.mgr.Unlock()
	waitFor(t, a, "echo", func() bool {
		for _, e := range n.State.Buffer("#irkki").Entries {
			if e.Text == "<rnocx> held line" {
				return true
			}
		}
		return false
	})
}

func TestTypingClearsTheHold(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	a.selectBuffer(n, "#irkki")
	a.input.SetText("abc")
	a.trackDraft()
	v := n.view("#irkki")
	if !v.held {
		t.Fatal("typing into an unconnected buffer holds the draft")
	}
	a.input.SetText("")
	a.trackDraft()
	if v.held {
		t.Error("an emptied input releases the hold")
	}
}
