package tui

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

type inputRelay struct {
	dialogRelay
	sent chan string
}

func (r inputRelay) Input(_ relay.ID, text string) error { r.sent <- text; return nil }

func TestTerminalChannelCommandsOnDirectAndRelay(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	lines := make(chan string, 64)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(20 * time.Second))
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			switch line := scanner.Text(); {
			case strings.HasPrefix(line, "CAP LS"):
				fmt.Fprint(conn, ":s CAP * LS :\r\n")
			case strings.HasPrefix(line, "USER "):
				fmt.Fprint(conn, ":s 001 me :Welcome\r\n")
			case line == "JOIN #go":
				fmt.Fprint(conn, ":me JOIN #go\r\n:s 353 me = #go :@me bob\r\n:s 366 me #go :end\r\n")
			case !strings.HasPrefix(line, "PING") && !strings.HasPrefix(line, "PONG"):
				select {
				case lines <- line:
				default:
				}
			}
		}
	}()

	a := newApp()
	defer a.cancel()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(100, 30)
	a.ui.SetScreen(screen)
	ready := make(chan struct{})
	var once sync.Once
	a.ui.SetBeforeDrawFunc(func(tcell.Screen) bool { once.Do(func() { close(ready) }); return false })
	done := make(chan error, 1)
	go func() { done <- a.ui.Run() }()
	<-ready
	defer func() {
		a.ui.QueueUpdateDraw(a.shutdown)
		<-done
	}()
	a.ui.QueueUpdateDraw(func() {
		a.connect(core.Profile{ID: "test", Name: "Local", Address: listener.Addr().String(), Nick: "me", DisableTLS: true, Channels: []string{"#go"}}, "", "")
	})
	waitSim(t, a, func() bool {
		if len(a.networks) == 0 || a.networks[0].status != "connected" || len(a.networks[0].state.Roster.Members("#go")) != 2 {
			return false
		}
		a.selectBuffer(selection{a.networks[0], "#go"})
		return true
	})

	expect := func(from chan string, input, want string) {
		t.Helper()
		a.ui.QueueUpdateDraw(func() { a.send(input) })
		timeout := time.After(3 * time.Second)
		for {
			select {
			case got := <-from:
				if got == want {
					return
				}
			case <-timeout:
				t.Errorf("%s did not send %q", input, want)
				return
			}
		}
	}
	expect(lines, "/op bob", "MODE #go +o bob")
	expect(lines, "/VOICE bob", "MODE #go +v bob")
	expect(lines, "/kick bob bye now", "KICK #go bob :bye now")
	expect(lines, "/mode +m", "MODE #go +m")
	expect(lines, "/invite bob", "INVITE bob #go")
	expect(lines, "/notice bob psst", "NOTICE bob :psst")
	expect(lines, "/AWAY lunch", "AWAY :lunch")

	inputs := make(chan string, 16)
	a.ui.QueueUpdateDraw(func() {
		n := &network{profile: core.Profile{ID: "w", Name: "Relay", Backend: "weechat"}, state: core.NewState("me"), status: "connected", relay: inputRelay{sent: inputs}, ids: map[relay.ID]string{}, remote: map[string]relay.ID{"#go": 1}}
		n.state.Buffer("#go")
		a.networks = append(a.networks, n)
		a.selected = selection{n, "#go"}
	})
	expect(inputs, "/op bob", "/mode #go +o bob")
	expect(inputs, "/voice bob", "/mode #go +v bob")
	expect(inputs, "/kick bob", "/kick #go bob")
	expect(inputs, "/kick bob bye now", "/kick #go bob bye now")
	expect(inputs, "/mode +m", "/mode +m")
	expect(inputs, "/topic -", "/topic -delete")
}
