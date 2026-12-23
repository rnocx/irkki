package tui

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// zncStub is a ZNC account: a control login that lists networks, and a
// playback module on each network. It offers no echo-message.
type zncStub struct {
	ln       net.Listener
	mu       sync.Mutex
	networks []string
	lines    map[string][]string // by login, everything the client sent
	kept     []zncKept           // the playback buffer of the query with bob
	replays  int
}

type zncKept struct {
	at   time.Time
	line string
}

func newZNCStub(t *testing.T, networks ...string) *zncStub {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	z := &zncStub{ln: ln, networks: networks, lines: map[string][]string{}}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go z.serve(conn)
		}
	}()
	return z
}

func (z *zncStub) sent(login, line string) int {
	z.mu.Lock()
	defer z.mu.Unlock()
	count := 0
	for _, l := range z.lines[login] {
		if strings.HasPrefix(l, line) {
			count++
		}
	}
	return count
}

func (z *zncStub) keep(at time.Time, line string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.kept = append(z.kept, zncKept{at, line})
}

func (z *zncStub) serve(conn net.Conn) {
	defer conn.Close()
	send := func(s string) { fmt.Fprint(conn, s+"\r\n") }
	sc := bufio.NewScanner(conn)
	login := ""
	for sc.Scan() {
		line := sc.Text()
		if rest, ok := strings.CutPrefix(line, "PASS :"); ok {
			login, _, _ = strings.Cut(rest, ":")
		}
		z.mu.Lock()
		z.lines[login] = append(z.lines[login], line)
		networks, kept := append([]string(nil), z.networks...), append([]zncKept(nil), z.kept...)
		z.mu.Unlock()
		switch {
		case strings.HasPrefix(line, "CAP LS"):
			send(":irc.znc.in CAP * LS :batch server-time znc.in/self-message znc.in/playback")
		case strings.HasPrefix(line, "CAP REQ :"):
			send(":irc.znc.in CAP tester ACK :" + strings.TrimPrefix(line, "CAP REQ :"))
		case line == "CAP END":
			send(":irc.znc.in 001 tester :Welcome")
		case line == "PRIVMSG *status :ListNetworks":
			send(":*status!znc@znc.in PRIVMSG tester :| Network | On IRC | IRC Server | IRC User | Channels |")
			for _, name := range networks {
				send(":*status!znc@znc.in PRIVMSG tester :| " + name + " | Yes | irc.example | tester | 1 |")
			}
		case strings.HasPrefix(line, "PRIVMSG *playback :PLAY * "):
			from, _ := strconv.ParseFloat(strings.TrimPrefix(line, "PRIVMSG *playback :PLAY * "), 64)
			send(":irc.znc.in BATCH +p znc.in/playback bob")
			for _, k := range kept {
				if float64(k.at.UnixMilli())/1000 > from+0.0005 {
					send("@batch=p;time=" + k.at.UTC().Format("2006-01-02T15:04:05.000Z") + " " + k.line)
				}
			}
			send(":irc.znc.in BATCH -p")
		case strings.HasPrefix(line, "PING :"):
			send(":irc.znc.in PONG irc.znc.in " + strings.TrimPrefix(line, "PING :"))
			if strings.Contains(line, "playback") {
				z.mu.Lock()
				z.replays++
				n := z.replays
				z.mu.Unlock()
				send(fmt.Sprintf(":irc.znc.in 332 tester #end :%d", n))
			}
		}
	}
}

// runZNC starts the terminal client on a simulated screen. do runs a function
// on its UI goroutine, and wait polls a condition there.
func runZNC(t *testing.T) (a *app, do func(func()), wait func(string, func() bool)) {
	t.Helper()
	a = newApp()
	screen := tcell.NewSimulationScreen("UTF-8")
	screen.Init()
	screen.SetSize(110, 32)
	a.ui.SetScreen(screen)
	ready := make(chan struct{})
	var once sync.Once
	a.ui.SetBeforeDrawFunc(func(tcell.Screen) bool { once.Do(func() { close(ready) }); return false })
	done := make(chan error, 1)
	go func() { done <- a.ui.Run() }()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("startup failed")
	}
	do = func(fn func()) { a.ui.QueueUpdateDraw(fn) }
	t.Cleanup(func() {
		do(a.shutdown)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("shutdown failed")
		}
	})
	wait = func(what string, cond func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			ok := false
			do(func() { ok = cond() })
			if ok {
				return
			}
		}
		t.Fatalf("timed out waiting for %s", what)
	}
	return a, do, wait
}

func findNetwork(a *app, id string) *network {
	for _, n := range a.networks {
		if n.profile.ID == id {
			return n
		}
	}
	return nil
}

func lineTexts(n *network, buffer string) string {
	var out []string
	for _, e := range n.state.Buffer(buffer).Entries {
		out = append(out, e.Text)
	}
	return strings.Join(out, "|")
}

func TestZNCAccountOpensEachNetwork(t *testing.T) {
	z := newZNCStub(t, "libera", "oftc")
	z.keep(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC), ":bob!b@h PRIVMSG tester :one")
	a, do, wait := runZNC(t)
	do(func() {
		a.connect(core.Profile{ID: "z", Name: "ZNC", Address: z.ln.Addr().String(), Nick: "tester", SASLUser: "u", Bouncer: "znc", DisableTLS: true}, "secret", "")
	})
	wait("both networks and their replay", func() bool {
		l, o := findNetwork(a, "z/libera"), findNetwork(a, "z/oftc")
		return l != nil && o != nil && lineTexts(l, "bob") == "<bob> one" && lineTexts(o, "bob") == "<bob> one"
	})
	for _, login := range []string{"u@irkki-control", "u/libera", "u/oftc"} {
		if z.sent(login, "PASS :"+login+":secret") != 1 {
			t.Errorf("no PASS login as %s: %v", login, z.lines)
		}
	}
	if z.sent("u@irkki-control", "PRIVMSG *playback") != 0 {
		t.Error("the control login asked for a replay")
	}
	do(func() {
		for _, b := range findNetwork(a, "z").state.Buffers {
			if b.Name != "Server" {
				t.Errorf("control login opened buffer %q", b.Name)
			}
		}
	})

	// A network removed in ZNC goes away on refresh, one added appears.
	z.mu.Lock()
	z.networks = []string{"libera", "efnet"}
	z.mu.Unlock()
	do(func() {
		a.selectBuffer(selection{findNetwork(a, "z/libera"), "Server"})
		a.send("/networks")
		if !a.pages.HasPage("dialog") {
			t.Error("/networks did not list the ZNC networks")
		}
		a.dismiss()
		a.discoverZNC(findNetwork(a, "z"))
	})
	wait("refreshed list", func() bool {
		return findNetwork(a, "z/oftc") == nil && findNetwork(a, "z/efnet") != nil
	})

	// Pointing the profile at another login drops the old networks.
	do(func() {
		p := findNetwork(a, "z").profile
		p.SASLUser = "other"
		a.connect(p, "secret", "")
		if len(a.networks) != 1 {
			t.Errorf("networks of the old login kept: %d", len(a.networks))
		}
	})
}

func TestZNCPlaybackInTheTerminal(t *testing.T) {
	z := newZNCStub(t)
	t0 := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	z.keep(t0, ":bob!b@h PRIVMSG tester :one")
	a, do, wait := runZNC(t)
	// A network-scoped profile, as the terminal client used before.
	p := core.Profile{ID: "one", Name: "One", Address: z.ln.Addr().String(), Nick: "tester", SASLUser: "u", Bouncer: "znc", NetworkID: "libera", DisableTLS: true}
	do(func() { a.connect(p, "secret", "") })
	var n *network
	ended := func(nth int) func() bool {
		return func() bool {
			n = findNetwork(a, "one")
			return n != nil && n.state.Buffer("#end").Topic == strconv.Itoa(nth)
		}
	}
	wait("first replay", ended(1))
	if z.sent("u/libera", "PRIVMSG *playback :PLAY * 0") != 1 {
		t.Fatalf("first request: %v", z.lines)
	}
	do(func() { a.sendIRCChat(n, "bob", "ok", false, false) })
	wait("the server to get the line", func() bool { return z.sent("u/libera", "PRIVMSG bob :ok") == 1 })
	// Nothing will echo it, so it must not wait to be marked "[timed out]".
	wait("no pending echo", func() bool { return len(n.pending["bob"]) == 0 })
	now := time.Now()
	z.keep(now.Add(time.Second), ":tester!t@h PRIVMSG bob :ok")
	z.keep(now.Add(2*time.Second), ":bob!b@h PRIVMSG tester :missed")
	do(func() {
		a.selectBuffer(selection{n, "Server"})
		n.state.Buffer("bob").MarkRead(now.Add(500 * time.Millisecond))
		a.saveRead(n, n.state.Buffer("bob"))
		a.connect(p, "secret", "")
	})
	wait("second replay", ended(2))
	if z.sent("u/libera", "PRIVMSG *playback :PLAY * 1772359200.000") != 1 {
		t.Errorf("second request should start at the last line seen: %v", z.lines["u/libera"])
	}
	do(func() {
		if got := lineTexts(n, "bob"); got != "<bob> one|<tester> ok|<bob> missed" {
			t.Errorf("conversation = %q", got)
		}
		if got := n.state.Buffer("bob").Unread; got != 1 {
			t.Errorf("unread = %d, want the missed line only", got)
		}
	})
}

func TestConnectionEditorKeepsZNCProfiles(t *testing.T) {
	a := newApp()
	defer a.cancel()
	a.profiles = []core.Profile{{ID: "z", Name: "ZNC", Address: "znc.invalid:6697", Nick: "me", SASLUser: "u", Bouncer: "znc"}}
	a.connectionDialog()
	form := a.frontForm()
	if form == nil {
		t.Fatal("no connection form")
	}
	form.GetFormItem(0).(*tview.DropDown).SetCurrentOption(1)
	_, kind := form.GetFormItemByLabel("Backend ").(*tview.DropDown).GetCurrentOption()
	if kind != "ZNC (all networks)" {
		t.Errorf("a saved ZNC profile shows as %q", kind)
	}
}

// The mark is kept where the desktop client keeps it, so either client carries
// on from where the other stopped.
func TestPlaybackMarkIsSharedAndKept(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	a := newApp()
	defer a.cancel()
	a.persist = true
	p := core.Profile{ID: "z/libera", ParentID: "z", NetworkID: "libera", Address: "znc.invalid:6697", SASLUser: "u", Bouncer: "znc"}
	n := &network{profile: p}
	a.networks = []*network{n}
	a.loadPlayback(n, p)
	_, token := n.play.Request()
	n.play.Done(irc.Message{Command: "PONG", Params: []string{"znc", token}})
	m, err := irc.Parse("@time=2026-03-01T10:00:00.000Z :bob!b@h PRIVMSG me :hi")
	if err != nil {
		t.Fatal(err)
	}
	if !n.play.Saw(m) {
		t.Fatal("the mark did not move")
	}
	a.playbackMoved(n)
	a.saveTimer.Stop()
	a.saveSettingsNow()
	repo, err := core.DefaultRepository()
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	if got := repo.LoadPlaybackMark("z", "libera", core.PlaybackSource(p)); !got.Equal(want) {
		t.Errorf("saved mark = %v, want %v", got, want)
	}
}
