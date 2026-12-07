package tui

import (
	"bufio"
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/gdamore/tcell/v2"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSojuDiscoveryBindsIndependentNetworks(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	stop := make(chan struct{})
	defer close(stop)
	var handlers sync.WaitGroup
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			handlers.Add(1)
			go func() {
				defer handlers.Done()
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(8 * time.Second))
				scanner := bufio.NewScanner(conn)
				bound := ""
				registered := false
				for scanner.Scan() {
					line := scanner.Text()
					switch {
					case strings.HasPrefix(line, "CAP LS"):
						fmt.Fprint(conn, ":s CAP * LS :draft/bouncer-networks draft/bouncer-networks-notify draft/read-marker\r\n")
					case strings.HasPrefix(line, "CAP REQ"):
						_, caps, _ := strings.Cut(line, " :")
						fmt.Fprintf(conn, ":s CAP me ACK :%s\r\n", caps)
					case strings.HasPrefix(line, "BOUNCER BIND "):
						if registered {
							t.Error("BIND sent after registration")
						}
						bound = strings.TrimPrefix(line, "BOUNCER BIND ")
					case line == "CAP END":
						registered = true
						fmt.Fprint(conn, ":s 001 me :Welcome\r\n")
						if bound != "" {
							fmt.Fprint(conn, ":me JOIN #closed\r\n:alice PRIVMSG #closed :replay\r\n")
							fmt.Fprintf(conn, ":me JOIN #same\r\n:s 353 me = #same :@+operator%s me\r\n:s 366 me #same :end\r\n:operator%s PRIVMSG #same :network-%s\r\n", bound, bound, bound)
						}
					case strings.HasPrefix(line, "MARKREAD "):
						if bound == "" || strings.HasPrefix(line, "MARKREAD Server ") {
							t.Error("read marker sent to control/server buffer", line)
						}
					case line == "BOUNCER LISTNETWORKS":
						fmt.Fprint(conn, ":s BOUNCER NETWORK 1 :name=Libera;state=connected\r\n:s BOUNCER NETWORK 2 :name=OFTC;state=connected\r\n:s BOUNCER NETWORK 1 :name=Libera;state=connected\r\n")
					}
					select {
					case <-stop:
						return
					default:
					}
				}
			}()
		}
	}()
	a := newApp()
	defer a.cancel()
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
		a.connect(core.Profile{ID: "soju", Name: "Bouncer", Address: listener.Addr().String(), Nick: "me", Bouncer: "soju", DisableTLS: true, NetworkSettings: map[string]core.BufferSettings{"1": {Closed: map[string]bool{"#closed": true}}}}, "", "")
	})
	found := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		a.ui.QueueUpdateDraw(func() {
			if len(a.networks) != 3 {
				return
			}
			for _, n := range a.networks {
				if n.profile.NetworkID == "1" {
					for _, b := range n.state.Buffers {
						if b.Name == "#closed" {
							t.Error("saved closed buffer restored by soju discovery")
						}
					}
				}
				if n.profile.NetworkID == "" {
					continue
				}
				if !strings.Contains(strings.Join(n.state.Buffer("#same").Lines, "\n"), "network-"+n.profile.NetworkID) {
					return
				}
				if len(n.state.Roster.Members("#same")) != 2 {
					return
				}
			}
			found = true
		})
		if found {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !found {
		a.ui.QueueUpdateDraw(func() {
			for _, n := range a.networks {
				t.Logf("network=%s status=%s nick=%s buffers=%+v", n.profile.Name, n.status, n.state.Nick, n.state.Buffers)
				for _, b := range n.state.Buffers {
					t.Logf("%s lines=%v members=%v", b.Name, b.Lines, n.state.Roster.Members(b.Name))
				}
			}
		})
		t.Fatal("bound networks/channels did not appear")
	}
	a.ui.QueueUpdateDraw(func() {
		if a.selected.n != a.networks[0] {
			t.Error("discovery stole focus")
		}
		root := a.networks[0]
		m, _ := irc.Parse(":s BOUNCER NETWORK 1 :*")
		a.sojuMessage(root, m, "")
		if len(a.networks) != 2 {
			t.Error("removed network retained")
		}
		a.removeChildren(root)
		if len(a.networks) != 1 {
			t.Error("parent disconnect retained children")
		}
	})
}
