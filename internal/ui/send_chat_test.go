package ui

import "testing"

// gatedChat holds SendChat until the test lets it go, like a slow network.
type gatedChat struct {
	*fakeChat
	gate chan struct{}
}

func (g *gatedChat) SendChat(target, text string, action bool) (bool, error) {
	<-g.gate
	return g.fakeChat.SendChat(target, text, action)
}

// The input clears when Enter is pressed, not after the server round trip.
// The send stays blocked for the whole test, like a slow network.
func TestInputClearsBeforeTheSendReturns(t *testing.T) {
	_, v, _, chat := scriptFixture(t, nil)
	v.client = &gatedChat{fakeChat: chat, gate: make(chan struct{})}
	v.target = "#go"
	v.input.SetText("hello there")
	v.send("hello there")
	if v.input.Text != "" {
		t.Fatalf("input still holds %q while the send is in flight", v.input.Text)
	}
}

// A failed send puts the text back, unless something new was typed meanwhile.
func TestFailedSendRestoresTheInput(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	v.target = "#go"
	v.restoreInput("#go", "hello there")
	if v.input.Text != "hello there" {
		t.Fatalf("got %q", v.input.Text)
	}
	v.input.SetText("newer draft")
	v.restoreInput("#go", "older")
	if v.input.Text != "newer draft" {
		t.Fatalf("overwrote a newer draft: %q", v.input.Text)
	}
	v.input.SetText("")
	v.restoreInput("#other", "elsewhere")
	if v.input.Text != "" {
		t.Fatalf("restored into the wrong conversation: %q", v.input.Text)
	}
}
