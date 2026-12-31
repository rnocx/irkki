//go:build !noweb

package tui

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/webbridge"
)

func TestRelayCommandsDirectIRC(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	wire := make(chan string, 16)
	go func() {
		c, err := listener.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(20 * time.Second))
		scan := bufio.NewScanner(c)
		for scan.Scan() {
			line := scan.Text()
			switch {
			case strings.HasPrefix(line, "CAP LS"):
				fmt.Fprint(c, ":s CAP * LS :\r\n")
			case strings.HasPrefix(line, "CAP END"), strings.HasPrefix(line, "USER "):
				fmt.Fprint(c, ":s 001 me :Welcome\r\n")
			case line == "JOIN #go":
				fmt.Fprint(c, ":me JOIN #go\r\n:s 353 me = #go :@me ann\r\n:s 366 me #go :end\r\n")
			default:
				for _, verb := range []string{"JOIN", "PART", "AWAY", "INVITE", "MODE #go +", "NOTICE", "KICK", "PRIVMSG"} {
					if strings.HasPrefix(line, verb) {
						wire <- line
						break
					}
				}
			}
		}
	}()
	a := newApp()
	runSim(t, a)
	var native, browser *webView
	a.ui.QueueUpdateDraw(func() {
		a.connect(core.Profile{ID: "relay-test", Name: "Local", Address: listener.Addr().String(), Nick: "me", DisableTLS: true, Channels: []string{"#go"}}, "", "")
		a.nativeView = a.newWebView()
		native = a.nativeView
		a.startWebView()
		browser = a.web
	})
	bind := func(v *webView) (m webbridge.Action) {
		waitSim(t, a, func() bool {
			for _, n := range v.previous {
				for _, b := range n.Buffers {
					if b.Name == "#go" && b.Target != 0 {
						m = webbridge.Action{Network: n.ID, Buffer: b.ID, Target: b.Target}
						return true
					}
				}
			}
			return false
		})
		return m
	}
	bound := bind(native)
	for _, tc := range []struct{ kind, name, args, want string }{
		{"join", "#keyed", "secret", "JOIN #keyed secret"},
		{"part", "#keyed", "bye all", "PART #keyed :bye all"},
		{"away", "", "lunch break", "AWAY :lunch break"},
		{"invite", "bob", "", "INVITE bob #go"},
		{"mode", "", "+m", "MODE #go +m"},
		{"notice", "ann", "heads up", "NOTICE ann :heads up"},
		{"ban", "*!*@bad.example", "", "MODE #go +b *!*@bad.example"},
		{"kick", "ann", "too loud", "KICK #go ann :too loud"},
		{"ctcp", "ann", "VERSION", "PRIVMSG ann :\x01VERSION\x01"},
	} {
		m := bound
		m.Kind, m.Name, m.Args = tc.kind, tc.name, tc.args
		if err := native.Act(t.Context(), m); err != nil {
			t.Fatal(tc.kind, err)
		}
		select {
		case got := <-wire:
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no %q", tc.want)
		}
		// The browser must not reach any of these forms.
		m = bind(browser)
		m.Kind, m.Name, m.Args = tc.kind, tc.name, tc.args
		if err := browser.Act(t.Context(), m); !errors.Is(err, webbridge.ErrText) {
			t.Fatal("browser ran", tc.kind, err)
		}
	}

	// A guest can't be told apart from the browser by the action alone.
	m := bind(browser)
	m.Kind = "close"
	if err := browser.Act(t.Context(), m); !errors.Is(err, webbridge.ErrText) {
		t.Fatal("browser closed", err)
	}
	// Closing leaves the channel and doesn't move the host's selection.
	if err := native.Act(t.Context(), webbridge.Action{Kind: "part", Network: bound.Network, Buffer: bound.Buffer, Target: bound.Target, Args: "brb"}); err != nil {
		t.Fatal("part", err)
	}
	<-wire
	a.ui.QueueUpdateDraw(func() {
		parted := a.networks[len(a.networks)-1]
		m, _ := irc.Parse(":me PART #go :brb")
		a.ircMessage(parted, m)
		a.render()
	})
	var host *network
	a.ui.QueueUpdateDraw(func() {
		host = a.networks[len(a.networks)-1]
		a.selectBuffer(selection{host, "Server"})
	})
	// A second channel to reopen the first from.
	a.ui.QueueUpdateDraw(func() {
		parted := a.networks[len(a.networks)-1]
		for _, line := range []string{":me JOIN #two", ":s 353 me = #two :me", ":s 366 me #two :end"} {
			m, _ := irc.Parse(line)
			a.ircMessage(parted, m)
		}
		a.render()
	})
	// The parted channel has no write target left, only a close target.
	waitSim(t, a, func() bool {
		for _, n := range native.previous {
			for _, b := range n.Buffers {
				if b.ID == bound.Buffer && b.Target == 0 && b.Close != 0 {
					bound.Target = b.Close
					return true
				}
			}
		}
		return false
	})
	m = bound
	m.Kind = "close"
	if err := native.Act(t.Context(), m); err != nil {
		t.Fatal("close", err)
	}
	a.ui.QueueUpdate(func() {
		if !host.closed.Has(host.state.Roster, "#go") || a.selected != (selection{host, "Server"}) {
			t.Error("closed", host.closed, "selected", a.selected.name)
		}
		for _, b := range host.state.Buffers {
			if b.Name == "#go" {
				t.Error("#go is still open")
			}
		}
	})
	var two webbridge.Action
	waitSim(t, a, func() bool {
		for _, n := range native.previous {
			for _, b := range n.Buffers {
				if b.Name == "#two" && b.Target != 0 {
					two = webbridge.Action{Kind: "join", Network: n.ID, Buffer: b.ID, Target: b.Target, Name: "#go"}
					return true
				}
			}
		}
		return false
	})
	if err := native.Act(t.Context(), two); err != nil {
		t.Fatal("join after close", err)
	}
	waitSim(t, a, func() bool {
		for _, n := range native.previous {
			for _, b := range n.Buffers {
				if b.Name == "#go" && b.Target != 0 {
					return true
				}
			}
		}
		return false
	})
}

func TestBrowserCannotRunOTR(t *testing.T) {
	v := &webView{app: &app{}}
	m := webbridge.Action{Kind: "otr", Network: 1, Buffer: 2, Target: 3, Name: "status"}
	if err := v.Act(t.Context(), m); !errors.Is(err, webbridge.ErrText) {
		t.Fatal(err)
	}
}

// The rejection happens before anything reaches the backend.
func TestRelayCommandsRefuseBackendSyntax(t *testing.T) {
	v := &webView{app: &app{}}
	for _, m := range []webbridge.Action{
		{Kind: "away", Args: "a;b"},
		{Kind: "kick", Name: "ann", Args: "$nick"},
		{Kind: "notice", Name: "ann", Args: `a\b`},
		{Kind: "part", Args: "-all"},
	} {
		result := make(chan error, 1)
		v.relayExtended(&network{}, webBinding{remote: 8, channel: "#go"}, m, nil, result)
		if err := <-result; !errors.Is(err, webbridge.ErrText) {
			t.Error(m.Kind, m.Args, err)
		}
	}
}
