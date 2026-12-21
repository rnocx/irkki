//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/session"
)

func sidebarLabels(a *App) []string {
	var out []string
	for _, r := range a.sidebarRows() {
		if r.header {
			out = append(out, r.net.Label())
		}
	}
	return out
}

func TestSidebarListsOnlyConnectedNetworks(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	got := strings.Join(sidebarLabels(a), ",")
	for _, offline := range []string{"Snoonet", "EFnet"} {
		if strings.Contains(","+got+",", ","+offline+",") {
			t.Errorf("offline profile %s is in the sidebar: %s", offline, got)
		}
	}
	for _, live := range []string{"Libera", "OFTC", "Home soju", "Home soju / Libera"} {
		if !strings.Contains(got, live) {
			t.Errorf("connected network %s missing from the sidebar: %s", live, got)
		}
	}
	// Both stay known to the manager, so the Connections dialog can list them.
	if a.mgr.Network("demo-snoonet") == nil {
		t.Fatal("offline profile must stay in the manager")
	}
	a.openConnect("")
	names := map[string]session.Phase{}
	for _, p := range a.connect.saved {
		names[p.Name] = a.profilePhase(p)
	}
	if names["Snoonet"] != session.PhaseOffline || names["Libera"] != session.PhaseConnected {
		t.Errorf("dialog states: %v", names)
	}
}

func TestUserDisconnectLeavesSidebarAndKeepsBuffers(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	libera := a.netOf(a.mgr.Network("demo-libera"))
	a.selectBuffer(libera, "#irkki")
	a.submit("/disconnect")
	a.keepSelectionListed()
	if libera.Listed() {
		t.Fatal("/disconnect must unlist the network")
	}
	if strings.Contains(","+strings.Join(sidebarLabels(a), ",")+",", ",Libera,") {
		t.Errorf("sidebar still shows Libera: %v", sidebarLabels(a))
	}
	if a.sel.net == libera {
		t.Error("selection stayed on a network that left the sidebar")
	}
	if len(libera.State.Buffer("#irkki").Entries) == 0 {
		t.Error("transcripts must stay in memory for the next connect")
	}
	for _, r := range a.allBuffers() {
		if r.net == libera {
			t.Errorf("buffer navigation still visits %s", r.name)
		}
	}
}

func TestCloseServerBufferUnlistsNetwork(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	oftc := a.netOf(a.mgr.Network("demo-oftc"))
	a.selectBuffer(oftc, "Server")
	a.closeBuffer()
	if oftc.Listed() {
		t.Error("closing Server must disconnect and unlist")
	}
}

func TestEmptySidebarShowsHint(t *testing.T) {
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mgr.Add(profileFor("saved"))
	empty := false
	for _, r := range a.sidebarRows() {
		empty = empty || r.empty
		if r.header {
			t.Error("an offline profile must not have a header")
		}
	}
	if !empty {
		t.Error("expected the hint row")
	}
}

func profileFor(name string) core.Profile {
	return core.Profile{ID: "id-" + name, Name: name, Address: "127.0.0.1:1", Nick: "x"}
}
