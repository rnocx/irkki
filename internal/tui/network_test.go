package tui

import (
	"bufio"
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTerminalConnectJoinAndSend(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	sent := make(chan struct{}, 1)
	literal := make(chan struct{}, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(6 * time.Second))
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "CAP LS"):
				fmt.Fprint(conn, ":s CAP * LS :\r\n")
			case strings.HasPrefix(line, "USER "):
				fmt.Fprint(conn, ":s 001 me :Welcome\r\n")
			case line == "JOIN #go":
				fmt.Fprint(conn, ":me JOIN #go\r\n:s 353 me = #go :@+owner me\r\n:s 366 me #go :end\r\n:owner PRIVMSG #go :hello from server\r\n")
			case line == "PRIVMSG #go :/quit":
				literal <- struct{}{}
			case line == "PRIVMSG #go :hello back":
				select {
				case sent <- struct{}{}:
				default:
				}
			}
		}
	}()
	a := newApp()
	defer a.cancel()
	screen := tcell.NewSimulationScreen("UTF-8")
	screen.Init()
	screen.SetSize(100, 30)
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
	defer func() {
		if a.ctx.Err() == nil {
			a.ui.QueueUpdateDraw(a.shutdown)
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("shutdown failed")
		}
	}()
	a.ui.QueueUpdateDraw(func() {
		a.connect(core.Profile{ID: "test", Name: "Local", Address: listener.Addr().String(), Nick: "me", DisableTLS: true, Channels: []string{"#go"}}, "", "")
	})
	deadline := time.Now().Add(4 * time.Second)
	received := false
	for time.Now().Before(deadline) {
		a.ui.QueueUpdateDraw(func() {
			if len(a.networks) == 0 {
				return
			}
			n := a.networks[0]
			b := n.state.Buffer("#go")
			if strings.Contains(strings.Join(b.Lines, "\n"), "hello from server") {
				a.selected = selection{n, "#go"}
				a.render()
				if !strings.Contains(a.nicks.GetText(true), "@ owner") {
					t.Error("nicklist missing highest mode")
				}
				a.send("hello back")
				received = true
			}
		})
		if received {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !received {
		t.Fatal("chat never arrived")
	}
	select {
	case <-sent:
	case <-time.After(2 * time.Second):
		t.Fatal("outgoing message missing")
	}
	a.ui.QueueUpdateDraw(func() {
		a.input.PasteHandler()("/quit", func(tview.Primitive) {})
		f := a.frontForm()
		if f == nil {
			t.Error("missing paste review")
			return
		}
		pressButton(f, "Send")
	})
	select {
	case <-literal:
	case <-time.After(2 * time.Second):
		t.Fatal("reviewed slash paste was not sent literally")
	}
	if a.ctx.Err() != nil {
		t.Fatal("paste executed a local command")
	}

}
