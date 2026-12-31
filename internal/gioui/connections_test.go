//go:build cgo && !ci

package gioui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/session"
)

// clockApp is an app whose config.toml lives in a temporary directory, with
// the given saved profiles, and a clock the test moves by hand.
func clockApp(t *testing.T, profiles ...core.Profile) (*App, *time.Time) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	a := testApp(t)
	a.mgr.Persist = true
	if len(profiles) > 0 {
		if err := core.SaveProfiles(profiles); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range profiles {
		a.netOf(a.mgr.Add(p))
	}
	t.Cleanup(a.saves.wait)
	now := time.Now()
	a.connect.clock = func() time.Time { return now }
	return a, &now
}

func savedProfiles(t *testing.T, a *App) []core.Profile {
	t.Helper()
	a.saves.wait()
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		t.Fatal(err)
	}
	return cfg.Profiles
}

func TestConnListGroupsAndFilters(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.netOf(a.mgr.Network("demo-efnet")).ShowRetry(12*time.Second, 3, false)
	a.netOf(a.mgr.Network("demo-snoonet")).ShowRetry(0, 5, true)
	a.openConnect("")
	names := func(rows []connRow) string {
		var out []string
		for _, r := range rows {
			out = append(out, r.p.Name)
		}
		return strings.Join(out, ",")
	}
	act, sav := a.connRows()
	if got := names(act); got != "Libera,OFTC,Snoonet,EFnet,Home soju,WeeChat relay,Injected" {
		t.Errorf("active: %s", got)
	}
	if sav != nil {
		t.Errorf("saved: %s", names(sav))
	}
	a.mgr.Network("demo-snoonet").UserDisconnect()
	act, sav = a.connRows()
	if names(sav) != "Snoonet" || strings.Contains(names(act), "Snoonet") {
		t.Errorf("a disconnected profile belongs under Saved: %s | %s", names(act), names(sav))
	}
	for q, want := range map[string]string{
		"soj":        "Home soju",
		"oftc.net":   "OFTC",
		"weechat":    "WeeChat relay",
		"rnocx libe": "Libera",
		"LIBERA":     "Libera",
		"nothinghit": "",
	} {
		a.connect.filter.SetText(q)
		act, sav := a.connRows()
		if got := names(append(act, sav...)); got != want {
			t.Errorf("filter %q: %q, want %q", q, got, want)
		}
	}
	a.connect.filter.SetText("")
	if conn, saved := a.connCounts(); conn != 5 || saved != 2 {
		t.Errorf("counts: %d connected, %d saved", conn, saved)
	}
}

func TestConnStateLabelsAndActions(t *testing.T) {
	for _, tc := range []struct {
		ph      session.Phase
		paused  bool
		label   string
		tone    tone
		p, s, x connAction
	}{
		{session.PhaseConnected, false, "Online", toneOK, actOpen, actDisconnect, actNone},
		{session.PhaseConnecting, false, "Connecting", toneWarn, actOpen, actDisconnect, actNone},
		{session.PhaseReconnecting, false, "Retrying", toneWarn, actOpen, actDisconnect, actNone},
		{session.PhaseOffline, true, "Paused", toneWarn, actResume, actDisconnect, actOpen},
		{session.PhaseOffline, false, "Offline", toneIdle, actConnect, actDuplicate, actNone},
	} {
		label, tn := connState(tc.ph, tc.paused)
		p, s, x := actionsFor(tc.ph, tc.paused, false)
		if label != tc.label || tn != tc.tone || p != tc.p || s != tc.s || x != tc.x {
			t.Errorf("%v paused=%v: %s %v %v/%v/%v", tc.ph, tc.paused, label, tn, p, s, x)
		}
	}
	if p, s, _ := actionsFor(session.PhaseOffline, false, true); p != actConnect || s != actNone {
		t.Errorf("a new profile offers Connect only: %v %v", p, s)
	}
	if actOpen.label() != "Open" || actResume.label() != "Resume retry" {
		t.Error("button labels")
	}
}

func TestConnStatusLines(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	row := func(id string) connRow {
		r, ok := a.connRow(id)
		if !ok {
			t.Fatalf("no row %s", id)
		}
		return r
	}
	if s, tn := a.connStatus(row("demo-libera")); s != "Connected · 2 channels · 50 ms" || tn != toneOK {
		t.Errorf("connected: %q", s)
	}
	if s, _ := a.connStatus(row("demo-soju")); s != "Connected · 3 networks" {
		t.Errorf("bouncer: %q", s)
	}
	a.netOf(a.mgr.Network("demo-efnet")).ShowRetry(12*time.Second, 3, false)
	if s, tn := a.connStatus(row("demo-efnet")); !strings.HasPrefix(s, "Reconnecting in 1") || !strings.HasSuffix(s, " s · attempt 3") || tn != toneWarn {
		t.Errorf("retrying: %q", s)
	}
	a.netOf(a.mgr.Network("demo-snoonet")).ShowRetry(0, 5, true)
	if s, _ := a.connStatus(row("demo-snoonet")); s != "Retry paused · attempt 5" {
		t.Errorf("paused: %q", s)
	}
	a.mgr.Add(core.Profile{ID: "off", Name: "Off", Address: "irc.example:6697", Nick: "a"})
	if s, tn := a.connStatus(row("off")); s != "Offline" || tn != toneIdle {
		t.Errorf("offline: %q", s)
	}
	if agoText(30*time.Second) != "just now" || agoText(5*time.Minute) != "5 min ago" || agoText(3*time.Hour) != "3 h ago" || agoText(72*time.Hour) != "3 days ago" {
		t.Error("agoText")
	}
}

func TestAutosaveWaitsThenWrites(t *testing.T) {
	a, now := clockApp(t, core.Profile{ID: "p1", Name: "Home", Address: "irc.example.org:6697", Nick: "alex", Reconnect: true})
	a.mgr.Lock()
	a.openConnect("p1")
	f := &a.connect.form
	f.nick.SetText("alexander")
	if due := a.autosaveStep(); due.IsZero() || !due.Equal(now.Add(autosaveDelay)) {
		t.Fatalf("a changed form must ask to be checked again after the delay, got %v", due)
	}
	*now = now.Add(400 * time.Millisecond)
	f.nick.SetText("alexander2") // typing restarts the wait
	if due := a.autosaveStep(); due.IsZero() {
		t.Fatal("still waiting")
	}
	*now = now.Add(400 * time.Millisecond)
	if due := a.autosaveStep(); due.IsZero() {
		t.Fatal("only 400 ms since the last keystroke")
	}
	a.mgr.Unlock()
	if got := savedProfiles(t, a)[0].Nick; got != "alex" {
		t.Fatalf("saved too early: %q", got)
	}
	a.mgr.Lock()
	*now = now.Add(300 * time.Millisecond)
	if due := a.autosaveStep(); !due.IsZero() {
		t.Fatalf("saved, nothing more to wait for: %v", due)
	}
	n := a.netOf(a.mgr.Network("p1"))
	if n.Profile.Nick != "alexander2" {
		t.Errorf("an offline connection uses the new nick at once: %q", n.Profile.Nick)
	}
	a.mgr.Unlock()
	got := savedProfiles(t, a)
	if len(got) != 1 || got[0].Nick != "alexander2" || got[0].Address != "irc.example.org:6697" || !got[0].Reconnect {
		t.Fatalf("saved: %+v", got)
	}
}

func TestAutosaveRejectsInvalidValues(t *testing.T) {
	a, now := clockApp(t, core.Profile{ID: "p1", Name: "Home", Address: "irc.example.org:6697", Nick: "alex"},
		core.Profile{ID: "p2", Name: "Work", Address: "irc.work.example:6697", Nick: "alex"})
	a.mgr.Lock()
	a.openConnect("p1")
	f := &a.connect.form
	f.nick.SetText("bad nick")
	f.port.SetText("99999")
	f.name.SetText("work") // taken, ignoring case
	a.autosaveStep()
	*now = now.Add(time.Second)
	a.autosaveStep()
	errs := a.connect.errs
	for _, k := range []string{"nick", "port", "name"} {
		if errs[k] == "" {
			t.Errorf("no inline error for %s: %v", k, errs)
		}
	}
	if text, _ := a.saveStatus(connRow{n: a.netOf(a.mgr.Network("p1"))}); !strings.Contains(text, "Not saved") {
		t.Errorf("status: %q", text)
	}
	if !strings.Contains(a.connect.errs["name"], "already") {
		t.Errorf("name error: %q", a.connect.errs["name"])
	}
	a.mgr.Unlock()
	if got := savedProfiles(t, a)[0]; got.Nick != "alex" || got.Name != "Home" {
		t.Errorf("an invalid form must not be saved: %+v", got)
	}
	// Fixing the form saves it.
	a.mgr.Lock()
	f.nick.SetText("alex2")
	f.port.SetText("6667")
	f.name.SetText("Home 2")
	a.autosaveStep()
	*now = now.Add(time.Second)
	a.autosaveStep()
	if len(a.connect.errs) != 0 {
		t.Errorf("errors remain: %v", a.connect.errs)
	}
	a.mgr.Unlock()
	if got := savedProfiles(t, a)[0]; got.Nick != "alex2" || got.Address != "irc.example.org:6667" || got.Name != "Home 2" {
		t.Errorf("saved: %+v", got)
	}
}

func TestNewConnectionIsSavedOnceItHasANameAndServer(t *testing.T) {
	a, now := clockApp(t)
	a.mgr.Lock()
	a.openConnect("")
	c := &a.connect
	if c.draft == nil || c.sel != c.draft.ID {
		t.Fatal("an empty window starts a new connection")
	}
	f := &c.form
	f.name.SetText("Libera")
	a.autosaveStep()
	*now = now.Add(time.Second)
	a.autosaveStep()
	if c.draft == nil || len(c.errs) != 0 {
		t.Fatalf("a missing server is not an error yet: %v", c.errs)
	}
	if text, _ := a.saveStatus(connRow{}); !strings.Contains(text, "name and a server") {
		t.Errorf("status: %q", text)
	}
	f.server.SetText("irc.libera.chat")
	a.autosaveStep()
	*now = now.Add(time.Second)
	a.autosaveStep()
	if c.draft != nil {
		t.Fatal("the connection should be saved now")
	}
	id := c.sel
	n := a.netOf(a.mgr.Network(id))
	if n == nil || n.Profile.Name != "Libera" || n.Profile.Address != "irc.libera.chat:6697" || n.Phase() != session.PhaseOffline {
		t.Fatalf("network: %+v", n)
	}
	if act, sav := a.connRows(); len(act) != 0 || len(sav) != 1 {
		t.Errorf("rows %d / %d", len(act), len(sav))
	}
	a.mgr.Unlock()
	got := savedProfiles(t, a)
	if len(got) != 1 || got[0].ID != id || got[0].Nick != "irkki_guest" || !got[0].Reconnect || got[0].DisableTLS {
		t.Fatalf("saved: %+v", got)
	}
}

func TestNewConnectionNeedsAUniqueName(t *testing.T) {
	a, now := clockApp(t, core.Profile{ID: "p1", Name: "Libera", Address: "irc.libera.chat:6697", Nick: "a"})
	a.mgr.Lock()
	a.openConnect("p1")
	a.newConn()
	f := &a.connect.form
	f.name.SetText("libera")
	f.server.SetText("irc.other.example")
	a.autosaveStep()
	*now = now.Add(time.Second)
	a.autosaveStep()
	if a.connect.draft == nil || a.connect.errs["name"] == "" {
		t.Errorf("a duplicate name must be refused: %v", a.connect.errs)
	}
	a.mgr.Unlock()
	if n := len(savedProfiles(t, a)); n != 1 {
		t.Errorf("profiles: %d", n)
	}
}

func TestLeavingAnEmptyNewConnectionDropsIt(t *testing.T) {
	a, _ := clockApp(t, core.Profile{ID: "p1", Name: "Home", Address: "irc.example.org:6697", Nick: "a"})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.openConnect("p1")
	a.newConn()
	if a.connect.draft == nil {
		t.Fatal("no draft")
	}
	a.selectConn("p1")
	if a.connect.draft != nil {
		t.Error("a draft nobody filled in is dropped when you move on")
	}
}

func TestDeleteNeedsDisconnectAndConfirm(t *testing.T) {
	a, _ := clockApp(t,
		core.Profile{ID: "p1", Name: "One", Address: "irc.one.example:6697", Nick: "a"},
		core.Profile{ID: "p2", Name: "Two", Address: "irc.two.example:6697", Nick: "a"})
	a.mgr.Lock()
	a.openConnect("p1")
	c := &a.connect
	// The footer button only asks; Esc backs out without deleting.
	c.confirmDelete = true
	a.connectEscape()
	if c.confirmDelete || !c.open {
		t.Fatal("Esc cancels the confirmation first and leaves the window open")
	}
	if a.mgr.Network("p1") == nil {
		t.Fatal("not deleted yet")
	}
	// A connection in use cannot be deleted.
	a.netOf(a.mgr.Network("p1")).ShowRetry(30*time.Second, 1, false)
	a.deleteConn()
	if !strings.Contains(c.saveErr, "Disconnect") || a.mgr.Network("p1") == nil {
		t.Fatalf("in use: %q", c.saveErr)
	}
	a.netOf(a.mgr.Network("p1")).UserDisconnect()
	a.deleteConn()
	// The row goes once the file has been written.
	a.mgr.Unlock()
	a.saves.wait()
	a.mgr.Lock()
	if a.mgr.Network("p1") != nil || c.sel != "p2" {
		t.Fatalf("deleted: network=%v selected=%q", a.mgr.Network("p1"), c.sel)
	}
	a.mgr.Unlock()
	got := savedProfiles(t, a)
	if len(got) != 1 || got[0].ID != "p2" {
		t.Errorf("config: %+v", got)
	}
}

func TestOpenDisconnectResumeAndDuplicate(t *testing.T) {
	a, _ := clockApp(t)
	a.mgr.Lock()
	// Profiles that point at nothing; no timer may fire before the test ends.
	for _, p := range []core.Profile{
		{ID: "up", Name: "Up", Address: "127.0.0.1:1", Nick: "a", DisableTLS: true},
		{ID: "paused", Name: "Paused", Address: "127.0.0.1:1", Nick: "a", DisableTLS: true, RememberPassword: true},
	} {
		a.netOf(a.mgr.Add(p))
	}
	up := a.netOf(a.mgr.Network("up"))
	up.Ready = true
	paused := a.netOf(a.mgr.Network("paused"))
	paused.ShowRetry(time.Hour, 2, true)
	t.Cleanup(func() { a.mgr.Lock(); paused.UserDisconnect(); up.UserDisconnect(); a.mgr.Unlock() })

	a.openConnect("up")
	a.runAction(actOpen)
	if a.connect.open || a.sel.net != up || a.sel.name != "Server" {
		t.Errorf("Open closes the window and shows the Server buffer: open=%v sel=%v/%q", a.connect.open, a.sel.net, a.sel.name)
	}

	a.openConnect("paused")
	if a.connect.sel != "paused" {
		t.Fatal("select")
	}
	a.runAction(actResume)
	if paused.RetryPaused() || paused.Phase() != session.PhaseReconnecting {
		t.Errorf("Resume retry: paused=%v phase=%v", paused.RetryPaused(), paused.Phase())
	}
	a.runAction(actDisconnect)
	if paused.Listed() || paused.Phase() != session.PhaseOffline {
		t.Errorf("Disconnect: listed=%v phase=%v", paused.Listed(), paused.Phase())
	}

	// Duplicate copies the profile but not its password settings.
	a.runAction(actDuplicate)
	copyID := a.connect.sel
	if copyID == "paused" || a.connect.loaded != copyID {
		t.Fatalf("the copy should be selected: %q", copyID)
	}
	cp := a.netOf(a.mgr.Network(copyID))
	if cp == nil || cp.Profile.Name != "Paused copy" || cp.Profile.RememberPassword || cp.Profile.Address != "127.0.0.1:1" {
		t.Fatalf("copy: %+v", cp)
	}
	a.runAction(actDuplicate)
	if n := a.netOf(a.mgr.Network(a.connect.sel)); n.Profile.Name != "Paused copy copy" {
		t.Errorf("names stay unique: %q", n.Profile.Name)
	}
	a.mgr.Unlock()
	var names []string
	for _, p := range savedProfiles(t, a) {
		names = append(names, p.Name)
	}
	if !strings.Contains(strings.Join(names, "|"), "Paused copy") {
		t.Errorf("config: %v", names)
	}
}

func TestEditingALiveConnectionAppliesOnNextConnect(t *testing.T) {
	a, now := clockApp(t)
	a.mgr.Lock()
	a.netOf(a.mgr.Add(core.Profile{ID: "live", Name: "Live", Address: "irc.example.org:6697", Nick: "alex", Reconnect: true}))
	n := a.netOf(a.mgr.Network("live"))
	n.Ready = true
	a.openConnect("live")
	a.connect.form.nick.SetText("other")
	a.autosaveStep()
	*now = now.Add(time.Second)
	a.autosaveStep()
	if n.Profile.Nick != "alex" || n.saved == nil || n.saved.Nick != "other" {
		t.Fatalf("running %q, saved %+v", n.Profile.Nick, n.saved)
	}
	// Going elsewhere and back shows the saved value, not the running one.
	a.netOf(a.mgr.Add(core.Profile{ID: "x", Name: "X", Address: "irc.x.example:6697", Nick: "a"}))
	a.selectConn("x")
	a.selectConn("live")
	if a.connect.form.nick.Text() != "other" {
		t.Errorf("form shows %q", a.connect.form.nick.Text())
	}
	n.adoptSaved()
	if n.Profile.Nick != "other" || n.saved != nil {
		t.Errorf("adopted: %q %v", n.Profile.Nick, n.saved)
	}
	n.Ready = false
	a.mgr.Unlock()
}

func TestConnectOnStart(t *testing.T) {
	srv := newFakeServer(t)
	a, _ := clockApp(t,
		core.Profile{ID: "auto", Name: "Auto", Address: srv.ln.Addr().String(), Nick: "tester", DisableTLS: true, ConnectOnStart: true},
		core.Profile{ID: "manual", Name: "Manual", Address: "127.0.0.1:1", Nick: "tester", DisableTLS: true})
	a.mgr.Lock()
	started := a.startupConnections()
	auto := a.netOf(a.mgr.Network("auto"))
	manual := a.netOf(a.mgr.Network("manual"))
	a.mgr.Unlock()
	if started != 1 {
		t.Fatalf("started %d", started)
	}
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(auto); a.mgr.Unlock() })
	waitFor(t, a, "auto connection", func() bool { return auto.Ready })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if manual.Phase() != session.PhaseOffline {
		t.Error("a profile without the flag stays offline")
	}
	a.mgr.Network("auto").UserDisconnect()
	for _, n := range a.networks() {
		n.Profile.ConnectOnStart = false
	}
	if a.startupConnections() != 0 {
		t.Error("nothing to start: the Connections window opens instead")
	}
}

func TestSettingsOfABouncerNetworkOpenTheBouncer(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.openConnect("demo-soju/soju/1")
	if a.connect.sel != "demo-soju" {
		t.Errorf("selected %q", a.connect.sel)
	}
}

func TestConnectUsesTheFormAndShowsTheServerBuffer(t *testing.T) {
	srv := newFakeServer(t)
	a, _ := clockApp(t, core.Profile{ID: "p1", Name: "Fake", Address: srv.ln.Addr().String(), Nick: "tester", DisableTLS: true})
	a.mgr.Lock()
	a.openConnect("p1")
	n := a.netOf(a.mgr.Network("p1"))
	a.connect.form.nick.SetText("changed")
	a.primaryAction() // Enter on an offline profile connects
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(n); a.mgr.Unlock() })
	waitFor(t, a, "connected", func() bool { return n.Ready })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if n.State.Nick != "changed" && n.Profile.Nick != "changed" {
		t.Errorf("the nick typed in the form is used: %q", n.Profile.Nick)
	}
	if a.connect.open || a.sel.net != n || a.sel.name != "Server" {
		t.Errorf("window open=%v selection %v/%q", a.connect.open, a.sel.net, a.sel.name)
	}
}

func TestConnectNeedsACompleteLogin(t *testing.T) {
	a, _ := clockApp(t,
		core.Profile{ID: "r", Name: "Relay", Address: "wss://relay.example/api", Nick: "a", Backend: "weechat"},
		core.Profile{ID: "d", Name: "Direct", Address: "irc.example:6697", Nick: "a", SASLUser: "me"})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	for id, field := range map[string]string{"r": "pass", "d": "pass"} {
		a.openConnect(id)
		a.connectConn()
		if a.connect.errs[field] == "" || a.connect.tab != tabLogin {
			t.Errorf("%s: errors %v, tab %d", id, a.connect.errs, a.connect.tab)
		}
		if a.netOf(a.mgr.Network(id)).Phase() != session.PhaseOffline {
			t.Errorf("%s connected without a password", id)
		}
	}
}

func TestListKeyboardNavigation(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.openConnect("")
	first := a.connect.sel
	rows := a.connVisible()
	if first != rows[0].id {
		t.Fatalf("starts at the top: %q", first)
	}
	press := func(name key.Name, mods key.Modifiers) {
		a.dispatchKey(layout.Context{}, key.Event{Name: name, Modifiers: mods, State: key.Press}, nil, true)
	}
	press(key.NameDownArrow, 0)
	press(key.NameDownArrow, 0)
	if a.connect.sel != rows[2].id {
		t.Errorf("two Down presses: %q", a.connect.sel)
	}
	press(key.NameUpArrow, 0)
	if a.connect.sel != rows[1].id {
		t.Errorf("Up: %q", a.connect.sel)
	}
	for i := 0; i < 20; i++ {
		press(key.NameDownArrow, 0)
	}
	if a.connect.sel != rows[len(rows)-1].id {
		t.Errorf("Down stops at the last row: %q", a.connect.sel)
	}
	a.focusTag = nil
	press("F", key.ModShortcut)
	if a.focusTag != &a.connect.filter {
		t.Error("Ctrl+F focuses the filter")
	}
	// Filtering keeps the selection on a visible row.
	a.connect.filter.SetText("snoonet")
	a.moveSel(0)
	a.moveSel(-1)
	if a.connect.sel != "demo-snoonet" {
		t.Errorf("selection after filtering: %q", a.connect.sel)
	}
	press(key.NameEscape, 0)
	if a.connect.open {
		t.Error("Esc closes the window")
	}
}

func TestBuildFormByKind(t *testing.T) {
	var f connForm
	load := func(p core.Profile) { f.load(p) }
	load(core.Profile{ID: "x", Name: "Home", Address: "bouncer.home:6697", Nick: "alex", SASLUser: "alex"})
	f.kind = 1
	p, errs := f.build(core.Profile{ID: "x"}, nil)
	if len(errs) != 0 || p.Bouncer != "soju" || p.Backend != "" {
		t.Fatalf("soju: %+v %v", p, errs)
	}
	f.sasl.SetText("")
	if _, errs := f.build(core.Profile{ID: "x"}, nil); len(errs) == 0 || errs[0].field != "sasl" || errs[0].tab != tabLogin {
		t.Errorf("a bouncer needs its username: %v", errs)
	}
	f.sasl.SetText("alex/net")
	if _, errs := f.build(core.Profile{ID: "x"}, nil); len(errs) == 0 {
		t.Error("the username has no /network")
	}
	f.kind = 3
	f.server.SetText("bouncer.home")
	if _, errs := f.build(core.Profile{ID: "x"}, nil); len(errs) == 0 || errs[0].field != "server" {
		t.Errorf("a relay needs a URL, not a host: %v", errs)
	}
	f.server.SetText("wss://weechat.home:9001/api")
	p, errs = f.build(core.Profile{ID: "x"}, nil)
	if len(errs) != 0 || p.Backend != "weechat" || p.SASLUser != "" || p.Bouncer != "" || p.Address != "wss://weechat.home:9001/api" {
		t.Fatalf("relay: %+v %v", p, errs)
	}
	if kindOf(p) != 3 {
		t.Errorf("kindOf = %d", kindOf(p))
	}
	f.kind = 0
	f.server.SetText("irc.example.org")
	f.port.SetText("")
	f.channels.SetText("#a, #b\n#c")
	p, errs = f.build(core.Profile{ID: "x"}, nil)
	if len(errs) != 0 || p.Address != "irc.example.org:6697" || strings.Join(p.Channels, " ") != "#a #b #c" {
		t.Fatalf("direct: %+v %v", p, errs)
	}
	f.tls.Value = false
	if p, _ = f.build(core.Profile{ID: "x"}, nil); p.Address != "irc.example.org:6667" || !p.DisableTLS {
		t.Errorf("no TLS means the plain port: %q", p.Address)
	}
	f.channels.SetText("general")
	if _, errs := f.build(core.Profile{ID: "x"}, nil); len(errs) == 0 || errs[0].tab != tabChannels {
		t.Errorf("channel names start with # or &: %v", errs)
	}
	f.channels.SetText(strings.Repeat("#c ", 21))
	if _, errs := f.build(core.Profile{ID: "x"}, nil); len(errs) == 0 {
		t.Error("at most 20 channels")
	}
	f.channels.SetText("")
	f.server.SetText("irc.example.org:6697")
	if _, errs := f.build(core.Profile{ID: "x"}, nil); len(errs) == 0 || errs[0].field != "server" {
		t.Errorf("the port has its own field: %v", errs)
	}
}

func TestServerChangeNeedsTheSavedPasswordAgain(t *testing.T) {
	var f connForm
	base := core.Profile{ID: "x", Name: "Home", Address: "irc.example.org:6697", Nick: "a", SASLUser: "me", RememberPassword: true}
	f.load(base)
	if _, errs := f.build(base, nil); len(errs) != 0 {
		t.Fatalf("unchanged: %v", errs)
	}
	f.server.SetText("irc.elsewhere.example")
	if _, errs := f.build(base, nil); len(errs) == 0 || errs[0].field != "pass" {
		t.Errorf("a saved password must not follow a new server: %v", errs)
	}
	f.pass.SetText("pw")
	if _, errs := f.build(base, nil); len(errs) != 0 {
		t.Errorf("retyped: %v", errs)
	}
}

func TestLockedVaultHoldsASavedPasswordUntilUnlocked(t *testing.T) {
	a, now := clockApp(t, core.Profile{ID: "p1", Name: "Home", Address: "irc.example.org:6697", Nick: "a", SASLUser: "me"})
	v := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	if err := v.Create("master"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	a.mgr.Lock()
	a.store, a.vault = v, v
	a.openConnect("p1")
	f := &a.connect.form
	f.remember.Value = true
	f.pass.SetText("secret")
	a.autosaveStep()
	*now = now.Add(time.Second)
	a.autosaveStep()
	a.mgr.Unlock()
	waitFor(t, a, "the lock to be noticed", func() bool { return a.connect.unlock != nil })
	if got := savedProfiles(t, a)[0]; got.RememberPassword {
		t.Fatal("nothing is saved while the vault is locked")
	}
	a.mgr.Lock()
	if text, _ := a.saveStatus(connRow{n: a.netOf(a.mgr.Network("p1"))}); !strings.Contains(text, "locked") {
		t.Errorf("status: %q", text)
	}
	a.mgr.Unlock()
	if err := v.Unlock("master"); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.flushForm(true, nil)
	a.mgr.Unlock()
	waitFor(t, a, "the save", func() bool { return a.connect.form.pass.Text() == "" })
	got := savedProfiles(t, a)[0]
	if !got.RememberPassword {
		t.Fatalf("saved: %+v", got)
	}
	if pw, err := v.Get(core.CredentialKey(got, false)); err != nil || pw != "secret" {
		t.Errorf("stored password: %q %v", pw, err)
	}
}
