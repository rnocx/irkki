package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/irc"
)

type sojuChat struct{ fakeChat }

func (*sojuChat) AddBouncerNetwork(irc.BouncerNetwork) error    { return nil }
func (*sojuChat) ChangeBouncerNetwork(irc.BouncerNetwork) error { return nil }
func (*sojuChat) DeleteBouncerNetwork(string) error             { return nil }

func TestNetworksCommandFromSojuChildOpensAccountManager(t *testing.T) {
	s, root, _, _ := scriptFixture(t, nil)
	root.profile.Bouncer = "soju"
	root.client = &sojuChat{}
	root.discovery = &networkDiscovery{networks: map[string]discoveredNetwork{"42": {id: "42", name: "Libera"}}}
	child := makeView(root.app, s.w)
	child.profile = connectionProfile{ID: "n/42", ParentID: "n", Bouncer: "soju", NetworkID: "42"}
	child.bouncerParent = root
	s.attach(child)
	child.ensureBuffer("#go", true)
	child.input.OnSubmitted("/networks")
	var list *widget.List
	visitWidgets(root.w.Canvas().Overlays().Top(), func(o fyne.CanvasObject) {
		if found, ok := o.(*widget.List); ok {
			list = found
		}
	})
	if list == nil || list.Length() != 1 {
		t.Fatal("/networks did not open the account's discovered-network list")
	}
}

func TestSojuManagerTracksDiscoveryRepliesAndRemoval(t *testing.T) {
	v := featureView(t)
	v.profile = connectionProfile{ID: "soju", Bouncer: "soju"}
	v.client = &sojuChat{}
	v.bouncerControl = true
	v.manageSojuNetworks()
	var list *widget.List
	visitWidgets(v.w.Canvas().Overlays().Top(), func(o fyne.CanvasObject) {
		if found, ok := o.(*widget.List); ok {
			list = found
		}
	})
	if list == nil || list.Length() != 0 {
		t.Fatal("missing empty network manager")
	}
	if !v.bouncerMessage(irc.Message{Command: "BOUNCER", Params: []string{"NETWORK", "42", "name=Libera;host=irc.example.org;port=6697"}}) {
		t.Fatal("discovery reply not handled")
	}
	if list.Length() != 1 {
		t.Fatal("late discovery reply did not update the open manager")
	}
	list.Select(0)
	v.bouncerMessage(irc.Message{Command: "BOUNCER", Params: []string{"NETWORK", "42", "*"}})
	if list.Length() != 0 {
		t.Fatal("deleted network remained in the open manager")
	}
	before := len(v.w.Canvas().Overlays().List())
	v.manageSojuNetworks()
	if len(v.w.Canvas().Overlays().List()) != before {
		t.Fatal("reopening /networks duplicated the account manager")
	}
	v.disconnect()
	if v.sojuNetworks != nil {
		t.Fatal("disconnect retained the network manager")
	}
}
