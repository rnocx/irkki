package session

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/relay"
)

type metadataManager struct{ injected.NetworkManager }

func (metadataManager) ListNetworks(context.Context) ([]injected.Network, error) {
	return []injected.Network{{ID: "net", Bouncer: true}}, nil
}
func (metadataManager) APIScopeAllowed(scope string) bool { return scope != "send" }
func (metadataManager) AccountSummary() string            { return "test account" }

func TestInjectedAccountSession(t *testing.T) {
	owner, child := new(Network), new(Network)
	owner.ShowInjected(metadataManager{}, map[string]*Network{"net": child})
	if !child.InjectedReadOnly() || !child.CanManageInjected() || child.InjectedAccount() != "test account" {
		t.Fatal("child did not inherit account permissions")
	}
	update := func(body string) {
		owner.injectedResponse(relay.Response{Type: "network-state", Body: json.RawMessage(body)})
	}
	update(`{"id":"net","status":"connected","isOper":true,"modes":"+io","channelCount":5}`)
	update(`{"id":"net","nickname":"new"}`)
	n, _ := child.InjectedNetwork("net")
	if n.State.Nickname != "new" || !n.State.IsOper || n.State.Modes != "+io" || n.State.ChannelCount != 5 {
		t.Fatal(n.State)
	}
	update(`{"id":"net","isOper":false,"modes":"","channelCount":0}`)
	n, _ = child.InjectedNetwork("net")
	if n.State.IsOper || n.State.Modes != "" || n.State.ChannelCount != 0 {
		t.Fatal(n.State)
	}
	var denied error
	owner.RemoveInjected("net", func(err error) { denied = err })
	if !errors.Is(denied, injected.ErrManagedZNC) {
		t.Fatal(denied)
	}
}
