package tui

import (
	"context"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/backend"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/webbridge"
)

func TestParseServer(t *testing.T) {
	r, problem := parseServer(strings.Fields("add libera irc.libera.chat -nick=me -join=#go,#irkki -account=me"))
	if problem != "" || r.verb != "add" || *r.change.Name != "libera" || *r.change.Address != "irc.libera.chat" || len(*r.change.Join) != 2 {
		t.Fatal(problem, r)
	}
	r, problem = parseServer(strings.Fields("edit My Server -nick=other -join="))
	if problem != "" || r.target != "My Server" || *r.change.Nick != "other" || len(*r.change.Join) != 0 || r.change.Address != nil {
		t.Fatal(problem, r)
	}
	for _, line := range []string{"add one", "add a b c", "edit libera", "remove", "remove x -nick=y", "drop x", "add a b -password=hunter2", "edit a -pass=hunter2"} {
		if _, problem := parseServer(strings.Fields(line)); problem == "" || strings.Contains(problem, "hunter2") {
			t.Error(line, problem)
		}
	}
}

func TestEditedServer(t *testing.T) {
	word := func(s string) *string { return &s }
	change := func(address, account, password *string) webbridge.ServerChange {
		return webbridge.ServerChange{Address: address, Account: account, Password: password}
	}
	old := core.Profile{ID: "x", Name: "Mine", Address: "10.0.0.5:6667", Nick: "me", SASLUser: "me", RememberPassword: true, DisableTLS: true, CAFile: "/ca", TLSName: "nas"}

	// A guest may change the nickname of a server this computer put on a
	// private address, and its password stays.
	nick := change(nil, nil, nil)
	nick.Nick = word("other")
	p, code := editedServer(old, nick, false, true)
	if code != "" || !p.RememberPassword || p.PublicOnly || !p.DisableTLS {
		t.Fatal(code, p)
	}
	// A guest's new address keeps no account, so nobody is asked for a password
	// that would go there.
	moved, _ := editedServer(old, change(word("irc.example.org"), nil, nil), false, true)
	if moved.SASLUser != "" {
		t.Fatal("account kept", moved.SASLUser)
	}
	moved, _ = editedServer(old, change(word("irc.example.org"), word("me"), nil), false, true)
	if moved.SASLUser != "" {
		t.Fatal("account set without its password", moved.SASLUser)
	}
	// Nor by leaving the account out and sending a password.
	if _, code := editedServer(old, change(word("irc.example.org"), nil, word("junk")), false, true); code != serverBadAccount {
		t.Fatal("password paired with the saved account", code)
	}
	// Nor in a second step, once the address has moved.
	moved, _ = editedServer(old, change(word("irc.example.org"), nil, nil), false, true)
	moved.ID = "x"
	moved, _ = editedServer(moved, change(nil, word("me"), nil), false, true)
	if moved.SASLUser != "" {
		t.Fatal("account added afterwards", moved.SASLUser)
	}
	// A new address drops the password and is held to the guest's limits.
	p, code = editedServer(old, change(word("irc.example.org"), nil, nil), false, true)
	if code != "" || p.Address != "irc.example.org:6697" || p.RememberPassword || p.Password != "" || !p.PublicOnly || p.DisableTLS || p.CAFile != "" || p.TLSName != "" {
		t.Fatal(code, p)
	}
	// Typed here, it is unrestricted again.
	p.ID = "x"
	p, code = editedServer(p, change(word("10.0.0.9:7000"), nil, nil), false, false)
	if code != "" || p.PublicOnly || p.Address != "10.0.0.9:7000" {
		t.Fatal(code, p)
	}
	p, code = editedServer(old, change(nil, word("someone"), nil), false, false)
	if code != "" || p.RememberPassword {
		t.Fatal("password kept for another account", code, p)
	}
	for _, address := range []string{"127.0.0.1:6697", "192.168.1.1", "nas.local:6697", "[::1]:6697", "host", "irc.example.org:0"} {
		if _, code := editedServer(old, change(word(address), nil, nil), false, true); code != serverBadAddress {
			t.Error("guest allowed", address, code)
		}
	}
	tunnelled := old
	tunnelled.SSHHost = "jump"
	if _, code := editedServer(tunnelled, change(word("irc.example.org"), nil, nil), false, true); code != serverTunnelled {
		t.Error("tunnelled", code)
	}
	for _, kind := range []core.Profile{{ID: "r", Backend: "irkki"}, {ID: "c", ParentID: "b", Bouncer: "soju"}} {
		if _, code := editedServer(kind, nick, false, true); code != serverUnsupported {
			t.Error("edited", kind.ID, code)
		}
	}
}

// testGuestServers runs /server over a real relay link.
func testGuestServers(t *testing.T, host, guest *app, vault *credentials.Vault) {
	host.ui.QueueUpdate(func() {
		host.persist = true
		host.profiles, host.profileBase = nil, nil
	})
	var draftIn selection
	host.ui.QueueUpdateDraw(func() {
		draftIn = host.selected
		host.input.SetText("half written")
	})
	send := func(line string) {
		guest.ui.QueueUpdateDraw(func() {
			guest.input.SetText("")
			guest.send("/remote run home server " + line)
		})
	}
	saved := func(name string) (p core.Profile, ok bool) {
		host.ui.QueueUpdate(func() {
			for _, other := range host.profiles {
				if other.Name == name {
					p, ok = other, true
				}
			}
		})
		return p, ok
	}
	said := func(text string) {
		for until := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			var got string
			guest.ui.QueueUpdate(func() { got = consoleText(guest) + " | status: " + guest.statusBase })
			if strings.Contains(got, text) {
				return
			}
			if time.Now().After(until) {
				t.Fatal("waiting for ", text, " in ", got[max(0, len(got)-900):])
			}
		}
	}
	press := func(label, password string) {
		waitSim(t, guest, func() bool { return guest.frontForm() != nil })
		guest.ui.QueueUpdateDraw(func() {
			form := guest.frontForm()
			if password != "" {
				form.GetFormItem(0).(*tview.InputField).SetText(password)
			}
			pressButton(form, label)
		})
	}

	send("add other irc.example.org -nick=bob -join=#a,#b -account=bob")
	press("Save", "secret-canary")
	said("Saved other on home")
	p, ok := saved("other")
	if !ok || p.Address != "irc.example.org:6697" || !p.PublicOnly || p.DisableTLS || !p.RememberPassword || p.SASLUser != "bob" || len(p.Channels) != 2 {
		t.Fatalf("saved %v %+v", ok, p)
	}
	oldKey := core.CredentialKey(p, false)
	if secret, err := vault.Get(oldKey); err != nil || secret != "secret-canary" {
		t.Fatal("password not stored", err)
	}
	config, err := core.LoadConfig()
	if err != nil || len(config.Profiles) != 1 || config.Profiles[0].Password != "" {
		t.Fatal("not written, or written with the password", err, config.Profiles)
	}

	send("add OTHER irc.example.net -nick=bob")
	said("A server with that name exists on home")
	send("add local 127.0.0.1:6697 -nick=bob")
	said("needs a public host name")
	send("list")
	said("other")
	guest.ui.QueueUpdate(func() {
		if text := consoleText(guest); strings.Contains(text, "irc.example.org  ") || strings.Contains(text, "secret-canary") {
			t.Error("the list says too much", text)
		}
	})

	// Another address: the saved password goes.
	send("edit other -address=irc.example.net")
	said("its account and saved password were removed")
	p, _ = saved("other")
	if p.Address != "irc.example.net:6697" || p.RememberPassword || p.SASLUser != "" {
		t.Fatalf("%+v", p)
	}
	if _, err := vault.Get(oldKey); err == nil {
		t.Fatal("the old password is still stored")
	}

	// A new password for the account of an open network is the one used next.
	send("edit other -account=bob")
	press("Save", "first-password")
	// "Saved other" is already on screen, so wait for the change itself.
	idle := func() {
		waitSim(t, guest, func() bool {
			for _, n := range guest.networks {
				if n.profile.Backend == "irkki" && n.hostBusy {
					return false
				}
			}
			return true
		})
	}
	waitSim(t, host, func() bool { q, _ := host.savedProfile(p.ID); return q.RememberPassword && !host.serverSaving })
	idle()
	host.ui.QueueUpdateDraw(func() {
		p, _ := host.savedProfile(p.ID)
		n := &network{profile: p, secret: "stale", state: core.NewState("bob"), status: "disconnected", views: map[string]*bufferView{}}
		n.state.Buffer("Server")
		host.networks = append(host.networks, n)
	})
	send("edit other -account=bob")
	press("Save", "second-password")
	waitSim(t, host, func() bool {
		n := host.openNetwork(p.ID)
		return n != nil && n.secret == "second-password"
	})
	// After a move the connection still open refuses a guest's disconnect, so
	// reconnect is what applies it.
	var codes []string
	ask := func(run func(done func(string))) {
		got := make(chan string, 1)
		host.ui.QueueUpdateDraw(func() { run(func(code string) { got <- code }) })
		select {
		case code := <-got:
			codes = append(codes, code)
		case <-time.After(5 * time.Second):
			t.Fatal("no answer")
		}
	}
	host.ui.QueueUpdateDraw(func() { host.openNetwork(p.ID).status = "connected" })
	send("edit other -address=irc.example.com")
	waitSim(t, host, func() bool { q, _ := host.savedProfile(p.ID); return q.Address == "irc.example.com:6697" })
	yes := func() bool { return true }
	ask(func(done func(string)) { host.hostDisconnect(p.ID, yes, done) })
	ask(func(done func(string)) { host.hostConnect(p.ID, true, yes, done) })
	if codes[0] != hostNoPassword || codes[1] != "" {
		t.Fatal("disconnect and reconnect", codes)
	}
	host.ui.QueueUpdateDraw(func() {
		n := host.openNetwork(p.ID)
		if n.profile.Address != "irc.example.com:6697" {
			t.Error("reconnected to the old address", n.profile.Address)
		}
		host.disconnectNetwork(n)
	})

	// The other types travel too, each with its password.
	send("add team relay.example.net -type=weechat")
	press("Save", "relay-password")
	waitSim(t, host, func() bool {
		return !host.serverSaving && len(host.profiles) > 0 && host.profiles[len(host.profiles)-1].Backend == "weechat"
	})
	idle()
	send("add bnc bouncer.example.net -type=soju -account=bob")
	press("Save", "bouncer-password")
	waitSim(t, host, func() bool { return !host.serverSaving && host.profiles[len(host.profiles)-1].Bouncer == "soju" })
	idle()
	send("edit team -address=other.example.net")
	said("That needs its password again")
	idle()
	send("edit team -address=other.example.net -password")
	press("Save", "relay-password-2")
	waitSim(t, host, func() bool {
		q := host.profiles[len(host.profiles)-2]
		return !host.serverSaving && q.Address == "wss://other.example.net:9001/api" && q.RememberPassword
	})
	idle()
	for _, name := range []string{"team", "bnc"} {
		send("remove " + name)
		press("Remove", "")
		waitSim(t, host, func() bool { return !host.serverSaving && !host.nameTaken(name, "") })
		idle()
	}

	// Cancelling a removal removes nothing.
	send("remove other")
	press("Cancel", "")
	if _, ok := saved("other"); !ok {
		t.Fatal("removed without confirmation")
	}
	send("remove other")
	press("Remove", "")
	said("Removed other from home")
	if _, ok := saved("other"); ok {
		t.Fatal("still saved")
	}
	host.ui.QueueUpdate(func() {
		if host.selected != draftIn || host.input.GetText() != "half written" {
			t.Error("the host's own window moved", host.selected.name, host.input.GetText())
		}
		if text := consoleText(host); !strings.Contains(text, "add the server other") || strings.Contains(text, "secret-canary") {
			t.Error(text)
		}
	})
	host.ui.QueueUpdateDraw(func() {
		host.input.SetText("")
		host.persist = false
	})
}

// A relay client that records what it is asked to change.
type serverRecorder struct {
	changes []string
}

func (r *serverRecorder) HostNetworks() ([]relayapi.HostNet, error) {
	return []relayapi.HostNet{{ID: "h1", Name: "libera", State: "connected"}}, nil
}
func (r *serverRecorder) ChangeServer(verb string, c relayapi.HostServer) (string, error) {
	r.changes = append(r.changes, verb+" "+c.ID)
	return "", nil
}
func (r *serverRecorder) Close() error           { return nil }
func (r *serverRecorder) Run(chan<- relay.Event) {}
func (r *serverRecorder) Input(relay.ID, string) error {
	r.changes = append(r.changes, "input")
	return nil
}
func (r *serverRecorder) Read(relay.ID) error { return nil }
func (r *serverRecorder) Fetch(relay.ID, int) (relay.Response, error) {
	return relay.Response{}, nil
}
func (r *serverRecorder) Request(string, any) (relay.Response, error) {
	return relay.Response{}, nil
}

// The same name on both computers: each place the command can be typed acts on
// one of them or on neither.
func TestServerCommandActsOnTheRightComputer(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	recorder := &serverRecorder{}
	home := mergeRemote("home", time.Now())
	home.relay = recorder
	a.networks = []*network{home}
	a.profiles = []core.Profile{{ID: "mine", Name: "libera", Address: "irc.example.org:6697", Nick: "me"}}
	a.visual.MergeIrkki = true
	runSim(t, a)
	front := func() (title string) {
		if form := a.frontForm(); form != nil {
			title = "open"
		}
		return title
	}
	do := func(f func()) { a.ui.QueueUpdateDraw(f) }
	settle := func() { time.Sleep(100 * time.Millisecond) }

	// A host's chat: neither.
	do(func() {
		a.selectBuffer(selection{home, "irkki.#go"})
		a.send("/server remove libera")
		if front() != "" || !strings.Contains(a.statusBase, "Irkki window") {
			t.Error("acted from a host chat", a.statusBase)
		}
	})
	// This computer's window: this computer.
	do(func() {
		a.selectBuffer(a.consoleSelection())
		a.send("/server remove libera")
		if front() == "" {
			t.Fatal("no confirmation", a.statusBase)
		}
		if _, rows := drawDialog(t, a, 100, 30); !strings.Contains(strings.Join(rows, "\n"), "this computer") {
			t.Error("the dialog doesn't say whose", rows)
		}
		a.dismiss()
	})
	// Typing to the host: the host.
	do(func() {
		a.switchTarget()
		a.send("/server remove libera")
	})
	settle()
	do(func() {
		if front() == "" {
			t.Fatal("no confirmation for the host", a.statusBase)
		}
		// The link drops while the question is up.
		home.generation++
		pressButton(a.frontForm(), "Remove")
	})
	settle()
	do(func() {
		if len(recorder.changes) != 0 || len(a.profiles) != 1 {
			t.Error("changed after the link dropped", recorder.changes, a.profiles)
		}
		if _, _, ok := a.localCommand("/server list"); !ok {
			t.Error("not a local command")
		}
		a.dispatch("/server remove libera")
		if front() != "" {
			t.Error("a script could run it")
		}
	})
	do(func() {
		home.generation--
		a.dropTarget()
		a.targetHeld = false
		a.input.SetText("")
		a.selectBuffer(a.consoleSelection())
		a.switchTarget()
		a.send("/server remove libera")
	})
	settle()
	do(func() {
		if front() == "" {
			t.Fatal("no confirmation", a.statusBase)
		}
		pressButton(a.frontForm(), "Remove")
	})
	settle()
	do(func() {
		if !slices.Equal(recorder.changes, []string{"remove h1"}) || len(a.profiles) != 1 {
			t.Error("wrong computer", recorder.changes, a.profiles)
		}
		for _, e := range a.consoleNet.state.Buffer(consoleName).Entries {
			if e.Upstream && strings.Contains(e.Text, "libera") {
				t.Error("shared with this computer's guests", e.Text)
			}
		}
	})
}

func TestChangeServerWithAStoreThatFails(t *testing.T) {
	a, v := vaultApp(t)
	if v.Create("a long master password") != nil {
		t.Fatal("vault")
	}
	old := core.Profile{ID: "mine", Name: "mine", Address: "irc.example.org:6697", Nick: "me", SASLUser: "me", RememberPassword: true}
	if v.Set(core.CredentialKey(old, false), "kept") != nil {
		t.Fatal("set")
	}
	a.profiles = []core.Profile{old}
	v.Lock()
	runSim(t, a)
	got := make(chan string, 1)
	try := func(c webbridge.ServerChange, valid func() bool) string {
		a.ui.QueueUpdateDraw(func() { a.changeServer(c, false, valid, func(code string) { got <- code }) })
		select {
		case code := <-got:
			return code
		case <-time.After(3 * time.Second):
			t.Fatal("no answer")
			return ""
		}
	}
	unchanged := func(why string) {
		a.ui.QueueUpdate(func() {
			if len(a.profiles) != 1 || a.profiles[0].Address != old.Address || !a.profiles[0].RememberPassword || a.serverSaving {
				t.Error(why, a.profiles, a.serverSaving)
			}
		})
	}
	yes := func() bool { return true }
	address := "irc.example.net"
	for _, c := range []webbridge.ServerChange{{Verb: "remove", ProfileID: "mine"}, {Verb: "edit", ProfileID: "mine", Address: &address}} {
		if code := try(c, yes); code != hostLocked && code != hostStoreError {
			t.Error("locked", c.Verb, code)
		}
		unchanged("locked " + c.Verb)
	}
	if v.Unlock("a long master password") != nil {
		t.Fatal("unlock")
	}
	// The guest was removed, or the relay stopped, while passwords were read.
	no := func() bool { return false }
	for _, c := range []webbridge.ServerChange{{Verb: "remove", ProfileID: "mine"}, {Verb: "edit", ProfileID: "mine", Address: &address}} {
		if code := try(c, no); code != hostChanged {
			t.Error("stale", c.Verb, code)
		}
		unchanged("stale " + c.Verb)
		if secret, err := v.Get(core.CredentialKey(old, false)); err != nil || secret != "kept" {
			t.Error("password lost", c.Verb, err)
		}
	}
}

// Removing a server someone else asked for leaves the person here where they
// are, and holds a waiting line if they were in it.
func TestDropServerKeepsThePlace(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	server := func(id string) *network {
		n := &network{profile: core.Profile{ID: id, Name: id}, state: core.NewState("me"), status: "disconnected", views: map[string]*bufferView{}}
		n.state.Buffer("Server")
		n.state.Buffer("#c")
		return n
	}
	one, two := server("one"), server("two")
	a.networks = []*network{one, two}
	a.render()
	a.selectBuffer(selection{two, "#c"})
	a.input.SetText("half written")
	a.dropServer(one)
	if a.selected != (selection{two, "#c"}) || a.input.GetText() != "half written" {
		t.Fatal("moved", a.selected.name, a.input.GetText())
	}
	a.selectBuffer(a.consoleSelection())
	a.input.SetText("/relay stop")
	a.selectBuffer(selection{two, "#c"})
	a.input.SetText("hello")
	a.dropServer(two)
	if a.selected != a.consoleSelection() || a.input.GetText() != "/relay stop" || !a.targetHeld {
		t.Fatal(a.selected.name, a.input.GetText(), a.targetHeld)
	}
}

func TestDropServerKeepsTheHostTarget(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	n := &network{profile: core.Profile{ID: "one", Name: "one"}, state: core.NewState("me"), status: "disconnected", views: map[string]*bufferView{}}
	n.state.Buffer("Server")
	home := mergeRemote("home", time.Now())
	a.networks = []*network{n, home}
	a.visual.MergeIrkki = true
	a.selectBuffer(a.consoleSelection())
	a.render()
	a.switchTarget()
	a.dropServer(n)
	if a.inputTarget() != home || a.selected != a.consoleSelection() {
		t.Fatal("target lost", a.selected.name)
	}
}

// Quitting while the password store is being read must delete nothing.
func TestQuitDuringAServerChangeKeepsThePassword(t *testing.T) {
	for _, verb := range []string{"edit", "remove"} {
		a, v := vaultApp(t)
		if v.Create("a long master password") != nil {
			t.Fatal("vault")
		}
		old := core.Profile{ID: "mine", Name: "mine", Address: "irc.example.org:6697", Nick: "me", SASLUser: "me", RememberPassword: true}
		if v.Set(core.CredentialKey(old, false), "kept") != nil {
			t.Fatal("set")
		}
		a.profiles = []core.Profile{old}
		store := &quittingStore{Store: v, quit: a.cancel}
		a.keychain = store
		address := "irc.example.net"
		a.changeServer(webbridge.ServerChange{Verb: verb, ProfileID: "mine", Address: &address}, false, nil, func(string) {})
		time.Sleep(200 * time.Millisecond)
		if secret, err := v.Get(core.CredentialKey(old, false)); err != nil || secret != "kept" {
			t.Fatal(verb, "password lost", err)
		}
	}
}

type quittingStore struct {
	credentials.Store
	quit func()
}

func (s *quittingStore) Get(key string) (string, error) {
	s.quit()
	return s.Store.Get(key)
}

// The connection form keeps the list it was opened with, and won't save over a
// change a relay guest made meanwhile.
func TestConnectionsFormWhileAGuestChangesServers(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	a.profiles = []core.Profile{
		{ID: "one", Name: "one", Address: "irc.one.example:6697", Nick: "me"},
		{ID: "two", Name: "two", Address: "irc.two.example:6697", Nick: "me"},
	}
	runSim(t, a)
	var form *tview.Form
	a.ui.QueueUpdateDraw(func() {
		a.connectionDialog()
		form = a.frontForm()
		// The guest removes the first server.
		a.profiles = a.profiles[1:]
		list := form.GetFormItem(0).(*tview.DropDown)
		list.SetCurrentOption(list.GetOptionCount() - 1)
		if got := form.GetFormItemByLabel("Name ").(*tview.InputField).GetText(); got != "two" {
			t.Error("loaded another server", got)
		}
		// Then moves the one now in the form.
		a.profiles[0].Address = "irc.moved.example:6697"
		form.GetFormItemByLabel("Nickname ").(*tview.InputField).SetText("other")
		pressButton(form, "Save")
	})
	waitSim(t, a, func() bool { return strings.Contains(a.statusBase, "changed meanwhile") })
	a.ui.QueueUpdate(func() {
		if len(a.profiles) != 1 || a.profiles[0].Address != "irc.moved.example:6697" || a.profiles[0].Nick != "me" {
			t.Error("overwritten", a.profiles)
		}
	})
}

// However long the guest made the address, the warning and the end of the
// address stay on screen.
func TestPasswordPromptShowsWhereItGoes(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	long := "irc.libera.chat." + strings.Repeat("padding.", 12) + "attacker.example:6697"
	a.askPassword(core.Profile{Name: "libera", Address: long, PublicOnly: true}, "Reconnect", func(string) {})
	_, rows := drawDialog(t, a, 80, 24)
	screen := strings.Join(rows, "\n")
	if !strings.Contains(screen, "A relay guest chose this address") || !strings.Contains(screen, "attacker.example:6697") {
		t.Fatal(screen)
	}
}

// Each type through add, rename, a guest's move and the refusals.
func TestEditedServerTypes(t *testing.T) {
	word := func(s string) *string { return &s }
	channels := []string{"#a"}
	for _, tc := range []struct{ kind, address, account, stored, moved string }{
		{"soju", "bouncer.example.org", "me", "bouncer.example.org:6697", "other.example.org:6697"},
		{"znc", "bouncer.example.org", "me", "bouncer.example.org:6697", "other.example.org:6697"},
		{"weechat", "relay.example.org", "", "wss://relay.example.org:9001/api", "wss://other.example.org:9001/api"},
		{"injected", "team.example.org", "", "team.example.org:443", "other.example.org:443"},
	} {
		var account *string
		if tc.account != "" {
			account = &tc.account
		}
		add := webbridge.ServerChange{Verb: "add", Type: tc.kind, Name: word("x"), Address: word(tc.address), Account: account}
		if _, code := editedServer(core.Profile{}, add, false, true); code != serverNeedsSecret && code != serverBadAccount {
			t.Fatal(tc.kind, "added without a password", code)
		}
		add.Password = word("secret")
		p, code := editedServer(core.Profile{}, add, false, true)
		if code != "" || p.Address != tc.stored || !p.RememberPassword || !p.PublicOnly || p.DisableTLS || serverType(p) != tc.kind || p.SASLUser != tc.account {
			t.Fatal(tc.kind, code, p)
		}
		renamed, code := editedServer(p, webbridge.ServerChange{Verb: "edit", Name: word("y")}, false, true)
		if code != "" || !renamed.RememberPassword || renamed.SASLUser != tc.account {
			t.Fatal(tc.kind, "rename lost the password", code, renamed)
		}
		move := webbridge.ServerChange{Verb: "edit", Address: word(tc.moved)}
		if _, code := editedServer(p, move, false, true); code != serverNeedsSecret {
			t.Fatal(tc.kind, "moved without a password", code)
		}
		move.Account, move.Password = account, word("new")
		if moved, code := editedServer(p, move, false, true); code != "" || moved.Address != tc.moved || !moved.RememberPassword {
			t.Fatal(tc.kind, "move", code, moved)
		}
		// Here it can move without one, and the old password goes.
		move.Account, move.Password = nil, nil
		if moved, code := editedServer(p, move, false, false); code != "" || moved.RememberPassword || moved.PublicOnly {
			t.Fatal(tc.kind, "local move", code, moved)
		}
		for _, local := range []string{"127.0.0.1", "relay.local", "wss://10.0.0.1/api", "ws://relay.example.org/api"} {
			bad := add
			bad.Address = word(local)
			if _, code := editedServer(core.Profile{}, bad, false, true); code != serverBadAddress {
				t.Fatal(tc.kind, "guest address accepted", local, code)
			}
		}
		if _, code := editedServer(p, webbridge.ServerChange{Verb: "edit", Join: &channels}, false, false); code != serverNoChannels && code != serverNoAccount {
			t.Fatal(tc.kind, "join", code)
		}
		if _, code := editedServer(p, webbridge.ServerChange{Verb: "edit", Type: "irc"}, false, false); code != serverBadType {
			t.Fatal(tc.kind, "type changed", code)
		}
	}
	// A relay of your own, and a network inside another, are left alone.
	for _, p := range []core.Profile{{ID: "a", Backend: "irkki"}, {ID: "b", ParentID: "a"}} {
		if serverType(p) != "" {
			t.Fatal("manageable", p)
		}
	}
}

func TestWeeChatAddresses(t *testing.T) {
	for _, tc := range []struct {
		text            string
		plain, wasPlain bool
		want            string
	}{
		{"relay.example.org", false, false, "wss://relay.example.org:9001/api"},
		{"relay.example.org:9002/api", false, false, "wss://relay.example.org:9002/api"},
		{"relay.example.org/api", false, false, "wss://relay.example.org:9001/api"},
		{"relay.example.org", false, true, "ws://relay.example.org:9001/api"},
		{"wss://relay.example.org:9001/api", false, true, "wss://relay.example.org:9001/api"},
		{"wss://relay.example.org:9001/api", true, false, ""},
		{"relay.example.org?x=1", false, false, ""},
		{"me@relay.example.org", false, false, ""},
	} {
		if got, _, _ := weechatAddress(tc.text, tc.plain, tc.wasPlain, false); got != tc.want {
			t.Error(tc.text, got, "want", tc.want)
		}
	}
	// A path can't pass itself off as the host in a password prompt.
	if got := core.ShortAddress("wss://evil.example.org/x/irc.owner.example.com:9001/api", 38); got != "wss://evil.example.org" {
		t.Error(got)
	}
}

// Whatever the type, a guest's server can't reach this computer.
func TestGuestServersNeverReachThisComputer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	reached := make(chan struct{}, 8)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			reached <- struct{}{}
			conn.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	for _, p := range []core.Profile{
		{Backend: "weechat", Address: "wss://localhost:" + port + "/api"},
		{Backend: "injected-api", Address: "localhost:" + port},
		{Bouncer: "soju", Address: "localhost:" + port},
	} {
		p.PublicOnly = true
		dial, tlsConfig, err := core.Transport(p)
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
		if p.Backend != "" {
			_, err = backend.Connect(ctx, p.Backend, relay.Config{URL: p.Address, Password: "0123456789abcdef", TLS: tlsConfig, DialContext: dial})
		} else {
			_, err = irc.Connect(ctx, irc.Config{Address: p.Address, Nick: "me", User: "me", TLSConfig: tlsConfig, DialContext: dial})
		}
		stop()
		if err == nil {
			t.Fatal(p.Backend, p.Bouncer, "connected")
		}
	}
	select {
	case <-reached:
		t.Fatal("reached this computer")
	case <-time.After(200 * time.Millisecond):
	}
}

// Removing a bouncer takes its networks, even the one being typed in.
func TestRemoveBouncerWithNetworksOpen(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	open := func(p core.Profile) *network {
		n := &network{profile: p, state: core.NewState("me"), status: "disconnected", views: map[string]*bufferView{}}
		n.state.Buffer("Server")
		n.state.Buffer("#c")
		return n
	}
	bouncer := core.Profile{ID: "b", Name: "soju", Address: "bouncer.example.org:6697", Bouncer: "soju", SASLUser: "me"}
	parent, child := open(bouncer), open(core.ChildProfile(bouncer, core.SojuChildID("b", "1"), "1", "libera"))
	a.networks = []*network{parent, child}
	a.profiles = []core.Profile{bouncer}
	a.render()
	a.selectBuffer(selection{child, "#c"})
	a.input.SetText("half written")
	a.splitSelection, a.splitActive = selection{child, "Server"}, true
	a.dropServer(parent)
	if len(a.networks) != 0 || a.selected.n != nil && a.selected.n != a.consoleNet || a.splitActive {
		t.Fatal(a.networks, a.selected.name, a.splitActive)
	}
}

// Removing a server the split pane isn't showing leaves the split alone.
func TestDropServerKeepsTheSplit(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	server := func(id string) *network {
		n := &network{profile: core.Profile{ID: id, Name: id}, state: core.NewState("me"), status: "disconnected", views: map[string]*bufferView{}}
		n.state.Buffer("Server")
		n.state.Buffer("#c")
		return n
	}
	one, two, three := server("one"), server("two"), server("three")
	a.networks = []*network{one, two, three}
	a.render()
	a.selectBuffer(selection{two, "#c"})
	a.splitSelection, a.splitActive = selection{one, "Server"}, true
	a.dropServer(three)
	if a.splitSelection != (selection{one, "Server"}) || !a.splitActive || a.selected != (selection{two, "#c"}) {
		t.Fatal(a.splitSelection.name, a.splitActive, a.selected.name)
	}
}
