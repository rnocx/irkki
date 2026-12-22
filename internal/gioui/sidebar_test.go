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
	// Both stay known to the manager, so the Connections window can list them.
	if a.mgr.Network("demo-snoonet") == nil {
		t.Fatal("offline profile must stay in the manager")
	}
	a.openConnect("")
	names := map[string]session.Phase{}
	act, sav := a.connRows()
	for _, r := range append(act, sav...) {
		names[r.p.Name] = r.phase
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

func TestNicklistAndNetworkListOptionsLoadAndSave(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.flatNicklist || a.plainNicklist || a.flatNetworks {
		t.Fatal("defaults must keep the grouped, coloured, nested look")
	}
	a.applyConfig(core.Config{Theme: core.ThemeSettings{Name: "Irkki"}, Desktop: &core.DesktopSettings{FlatNicklist: true, PlainNicklist: true, FlatNetworkList: true}})
	if !a.flatNicklist || !a.plainNicklist || !a.flatNetworks {
		t.Errorf("flat=%v plain=%v nets=%v", a.flatNicklist, a.plainNicklist, a.flatNetworks)
	}
	// Dropping the [desktop] table on a reload restores the defaults.
	a.reloadConfig(core.Config{Theme: core.ThemeSettings{Name: "Irkki"}})
	if a.flatNicklist || a.plainNicklist || a.flatNetworks {
		t.Error("reload without [desktop] kept the old options")
	}
}
