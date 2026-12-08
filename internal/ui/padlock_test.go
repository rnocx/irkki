package ui

import (
	"encoding/xml"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

func TestPadlocksAreValidAndDistinct(t *testing.T) {
	seen := map[string]otr.Lock{}
	for _, lock := range []otr.Lock{otr.LockVerified, otr.LockUnverified, otr.LockPlain} {
		svg := padlockSVG(lock, "#33aa55")
		var doc struct{ XMLName xml.Name }
		if err := xml.Unmarshal(svg, &doc); err != nil {
			t.Fatalf("%s is not valid SVG: %v", lock, err)
		}
		if other, dup := seen[string(svg)]; dup {
			t.Fatalf("%s and %s draw the same lock", lock, other)
		}
		seen[string(svg)] = lock
		if padlockWords(lock) == "" {
			t.Errorf("%s has no description", lock)
		}
	}
}

// Only an Injected line may claim a padlock. A WeeChat line, or text from
// anyone, must not be able to show one.
func TestOnlyInjectedLinesCanShowAPadlock(t *testing.T) {
	line := relay.Line{Tags: []string{otr.LockLineTag(otr.LockVerified)}}
	v := &view{}
	if got := relayLock(v, line); got != otr.LockNone {
		t.Fatalf("a non-Injected line showed %q", got)
	}
	v.profile.Backend = "injected-api"
	if got := relayLock(v, line); got != otr.LockVerified {
		t.Fatalf("an Injected line showed %q", got)
	}
}

func TestMessageRowShowsThePadlockBesideTheNick(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	hasIcon := func(line chatLine) bool {
		box := v.messageRow(line).(*messageBox)
		nick, ok := box.row.(*fyne.Container).Objects[0].(*fyne.Container)
		if !ok {
			return false // a bare nick, no icon wrapped around it
		}
		for _, o := range nick.Objects {
			if _, ok := o.(*canvas.Image); ok {
				return true
			}
		}
		return false
	}
	if hasIcon(chatLine{Author: "bob", Text: "hi"}) {
		t.Fatal("an ordinary line got a padlock")
	}
	for _, lock := range []otr.Lock{otr.LockVerified, otr.LockUnverified, otr.LockPlain} {
		if !hasIcon(chatLine{Author: "bob", Text: "hi", Lock: lock}) {
			t.Errorf("no padlock for %s", lock)
		}
	}
}
