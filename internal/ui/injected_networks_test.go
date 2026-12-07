package ui

import (
	"context"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/relay"
)

type networkSession struct {
	relay.Session
	listed chan struct{}
}

func (*networkSession) Close() error { return nil }

// ListNetworks reports that it was asked, then never answers. The test driver
// runs UI updates on the calling goroutine, so a reply would race with the test.
func (s *networkSession) ListNetworks(context.Context) ([]injected.Network, error) {
	select {
	case s.listed <- struct{}{}:
	default:
	}
	select {}
}
func (*networkSession) SaveNetwork(context.Context, injected.Network) error { return nil }
func (*networkSession) DeleteNetwork(context.Context, string) error         { return nil }
func (*networkSession) ConnectNetwork(context.Context, string) error        { return nil }
func (*networkSession) DisconnectNetwork(context.Context, string) error     { return nil }
func (*networkSession) ReconnectNetwork(context.Context, string) error      { return nil }

func TestNetworksCommandOpensTheInjectedNetworkManager(t *testing.T) {
	for _, backend := range []string{"injected", "injected-api"} {
		t.Run(backend, func(t *testing.T) {
			_, v, _, _ := scriptFixture(t, nil)
			v.profile.Backend = backend
			session := &networkSession{listed: make(chan struct{}, 1)}
			v.relayState = &relayState{session: session, bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
			before := len(v.w.Canvas().Overlays().List())
			v.client = v.newRelayCommands(true)
			v.input.OnSubmitted("/networks")
			if len(v.w.Canvas().Overlays().List()) <= before {
				t.Fatal("/networks did not open the Injected networks dialog")
			}
			<-session.listed
		})
	}
}

func TestNetworksCommandFromAnInjectedNetworkWindowUsesItsConnection(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	v.profile.Backend = "injected-api"
	v.relayState = &relayState{session: &networkSession{listed: make(chan struct{}, 1)}, bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	v.relayBuffer(relay.Buffer{ID: 5, Name: "injected.net.#go", Local: map[string]string{"type": "channel", "channel": "#go", "nick": "me", "server": "Libera", "server_id": "net", "plugin": "injected"}}, false)
	child := v.relayState.bindings[5].view
	if child == v || child.relayOwner != v {
		t.Fatal("expected a network window")
	}
	before := len(v.w.Canvas().Overlays().List())
	child.input.OnSubmitted("/networks")
	if len(v.w.Canvas().Overlays().List()) <= before {
		t.Error("/networks from a network window did not open the manager")
	}
	<-v.relayState.session.(*networkSession).listed
}

func TestNetworksCommandFromRestoredInjectedChildUsesItsConnection(t *testing.T) {
	s, root, _, _ := scriptFixture(t, nil)
	root.profile.Backend = "injected-api"
	session := &networkSession{listed: make(chan struct{}, 1)}
	root.relayState = &relayState{session: session, bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	child := makeView(root.app, s.w)
	child.profile = connectionProfile{ID: "n/relay/injected:Libera", ParentID: "n", Backend: "weechat"}
	child.bouncerParent = root
	s.attach(child)
	child.input.OnSubmitted("/networks")
	select {
	case <-session.listed:
	case <-time.After(time.Second):
		t.Fatal("restored Injected network did not route to the account manager")
	}
}

func TestNetworkDialogGrowsWithTheNumberOfNetworks(t *testing.T) {
	window := fyne.NewSize(1200, 900)
	few, many, lots := networkDialogSize(window, 1, 700), networkDialogSize(window, 8, 700), networkDialogSize(window, 200, 700)
	if many.Height <= few.Height {
		t.Errorf("8 networks (%v) should be taller than 1 (%v)", many, few)
	}
	if few.Height < 300 || few.Width < 700 {
		t.Errorf("a short list is still a usable window: %v", few)
	}
	if lots.Height > window.Height*0.85+1 || lots.Width > window.Width {
		t.Errorf("200 networks must stay inside the window: %v", lots)
	}
	small := networkDialogSize(fyne.NewSize(600, 400), 50, 700)
	if small.Width != 700 {
		t.Errorf("the button row needs its width even in a small window: %v", small)
	}
}

type readOnlyInjectedSession struct{ relay.Session }

func (readOnlyInjectedSession) APIScopeAllowed(scope string) bool { return scope == "read" }

func TestInjectedReadOnlyComposerKeepsLocalCommandsAvailable(t *testing.T) {
	v := featureView(t)
	v.ready = true
	v.client = &relayCommands{session: readOnlyInjectedSession{}}
	v.updateComposer()
	if !v.sendButton.Disabled() {
		t.Fatal("read-only token enabled sending")
	}
	if v.input.Disabled() {
		t.Fatal("read-only token disabled local commands")
	}
}
