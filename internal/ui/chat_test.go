package ui

import (
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func TestCoveredChatStaysUnread(t *testing.T) {
	s, _, v := unifiedFixture(t)
	s.activate(v)
	v.selectBuffer("#same")
	s.openMentions()
	v.addLine("#same", chatLine{Author: "bob", Text: "ordinary hidden chat"}, true)
	v.scroll.OnScrolled(v.scroll.Offset)
	if n := v.counts.Unread("#same"); n != 1 || !v.history["#same"][0].Unread {
		t.Fatalf("covered chat unread=%d, line=%+v", n, v.history["#same"][0])
	}
	if v.lastRead["#same"] != 0 {
		t.Fatal("covered transcript advanced the read boundary")
	}
}

func TestLiveHiddenEventsStayHidden(t *testing.T) {
	for _, global := range []bool{false, true} {
		t.Run(map[bool]string{false: "per buffer", true: "global"}[global], func(t *testing.T) {
			v := featureView(t)
			v.profile.ID = "hidden-events"
			v.jumpBuffer("#go")
			if global {
				v.hideEvents = true
			} else {
				v.setBufferFlag("#go", core.FlagHideEvents, true)
			}
			for _, kind := range []core.EventKind{core.EventJoin, core.EventPart, core.EventQuit} {
				v.addLine("#go", chatLine{Text: "membership event", Kind: kind}, false)
			}
			v.addLine("#go", chatLine{Author: "bob", Text: "visible chat"}, true)
			for _, obj := range v.feed.Objects {
				if box, ok := obj.(*messageBox); ok && box.line.Kind.Hideable() {
					t.Fatalf("hidden live event rendered: %+v", box.line)
				}
			}
			if len(v.history["#go"]) != 4 {
				t.Fatal("hiding events discarded history")
			}
		})
	}
}

func TestOtherUserCannotSettleOwnPendingRelayMessage(t *testing.T) {
	v := featureView(t)
	v.jumpBuffer("#go")
	v.addPendingChat("#go", []string{"hello"}, false)
	line := relay.Line{Prefix: "bob", Message: "hello", Tags: []string{"irc_privmsg", "nick_bob"}}
	if v.reconcileRelayPending("#go", line, chatLine{Author: "bob", Text: "hello"}) {
		t.Fatal("another user's message consumed a pending send")
	}
	if len(v.pendingEchoes["#go"]) != 1 || v.history["#go"][0].Author != v.nick {
		t.Fatal("another user's message changed the optimistic echo")
	}
	if !v.reconcileRelayPending("#go", line, chatLine{Author: v.nick, Text: "hello"}) {
		t.Fatal("own echo did not settle the pending send")
	}
}
