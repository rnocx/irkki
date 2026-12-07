package ui

import (
	"context"
	"fyne.io/fyne/v2/test"
	"strings"
	"testing"
)

func TestMultipleNetworksKeepIndependentState(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	s.w.Show()
	first := s.networks[0].view
	first.profile = connectionProfile{ID: "one", Name: "Network one"}
	first.ready = true
	first.nick = "alex"
	first.ensureBuffer("#general", true)
	first.input.setTextAtEnd("draft one")
	ctx1, cancel1 := context.WithCancel(context.Background())
	first.sessionContext = ctx1
	first.cancel = cancel1
	second := makeView(a, s.w)
	second.profile = connectionProfile{ID: "two", Name: "Network two"}
	second.ready = true
	second.nick = "alex"
	n2 := s.attach(second)
	s.tabs.Select(n2.item)
	second.ensureBuffer("#general", true)
	second.input.setTextAtEnd("draft two")
	ctx2, cancel2 := context.WithCancel(context.Background())
	second.sessionContext = ctx2
	second.cancel = cancel2
	if len(s.tabs.Items) != 3 {
		t.Fatal("missing network tabs or duplicate add tab")
	}
	first.addLine("#general", chatLine{Author: "mira", Text: "message on first network"}, true)
	if len(second.history["#general"]) != 0 || first.counts.Unread("#general") != 1 || strings.Contains(s.networks[0].item.Text, "(1)") {
		t.Fatal("background network traffic leaked or was marked read")
	}
	s.tabs.Select(s.networks[0].item)
	if first.input.Text != "draft one" || second.input.Text != "draft two" {
		t.Fatal("network drafts mixed")
	}
	second.disconnect()
	if ctx1.Err() != nil || ctx2.Err() == nil || !first.ready {
		t.Fatal("disconnecting one network affected another")
	}
	s.w.Close()
	if ctx1.Err() == nil {
		t.Fatal("closing workspace did not disconnect all networks")
	}
}
func TestConnectingExistingLiveProfileFocusesItsNetwork(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	defer s.w.Close()
	v := s.networks[0].view
	v.profile = connectionProfile{ID: "p", Name: "Saved", Address: "host:6697", Nick: "alex"}
	v.ready = true
	gen := v.generation
	s.connect(v.profile, "", v)
	if len(s.networks) != 1 || v.generation != gen || !v.ready {
		t.Fatal("duplicate connection or unwanted reconnect")
	}
}
