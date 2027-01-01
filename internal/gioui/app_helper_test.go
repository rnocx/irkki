//go:build cgo && !ci

package gioui

import "testing"

// testApp is newApp for tests. It drops the app's OTR watcher when the test
// ends. Without that the watcher list keeps every App reachable until the
// process exits.
func testApp(t testing.TB) *App {
	t.Helper()
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.unwatchOTR)
	// A save still running when the folders go would write wherever the
	// environment points by then.
	t.Cleanup(a.saves.wait)
	return a
}

// demoNew is New in demo mode, with the same cleanup as testApp.
func demoNew(t testing.TB) *App {
	t.Helper()
	a, err := New(Options{Demo: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.unwatchOTR)
	t.Cleanup(a.saves.wait)
	return a
}
