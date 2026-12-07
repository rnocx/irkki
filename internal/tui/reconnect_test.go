package tui

import (
	"bufio"
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"github.com/gdamore/tcell/v2"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReconnectHistoryAndReadMarkerWire(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	drop := make(chan struct{})
	var dropOnce sync.Once
	defer dropOnce.Do(func() { close(drop) })
	var connections atomic.Int32
	read := make(chan struct{}, 10)
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			number := connections.Add(1)
			go func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(10 * time.Second))
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					line := scanner.Text()
					switch {
					case strings.HasPrefix(line, "CAP LS"):
						fmt.Fprint(conn, ":s CAP * LS :message-tags server-time batch draft/chathistory draft/read-marker\r\n")
					case strings.HasPrefix(line, "CAP REQ"):
						_, caps, _ := strings.Cut(line, " :")
						fmt.Fprintf(conn, ":s CAP me ACK :%s\r\n", caps)
					case line == "CAP END":
						fmt.Fprint(conn, ":s 001 me :Welcome\r\n")
					case line == "JOIN #go":
						fmt.Fprint(conn, ":me JOIN #go\r\n:s 353 me = #go :@alice me\r\n:s 366 me #go :end\r\n@time=2026-11-10T10:01:00Z;msgid=live :alice PRIVMSG #go :hello\r\n")
					case strings.HasPrefix(line, "CHATHISTORY LATEST"):
						fmt.Fprint(conn, ":s BATCH +h chathistory #go\r\n@batch=h;time=2026-11-10T10:00:00Z;msgid=old :alice PRIVMSG #go :history\r\n@batch=h;time=2026-11-10T10:01:00Z;msgid=live :alice PRIVMSG #go :hello\r\n:s BATCH -h\r\n")
						if number == 1 {
							<-drop
							return
						}
					case strings.HasPrefix(line, "CHATHISTORY BEFORE"):
						fmt.Fprint(conn, ":s BATCH +o chathistory #go\r\n@batch=o;time=2026-11-10T09:00:00Z;msgid=older :alice PRIVMSG #go :older history\r\n:s BATCH -o\r\n")
					case strings.HasPrefix(line, "MARKREAD #go timestamp="):
						select {
						case read <- struct{}{}:
						default:
						}
					}
				}
			}()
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
		t.Fatal("start failed")
	}
	defer func() {
		a.ui.QueueUpdateDraw(a.shutdown)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("stop failed")
		}
	}()
	a.ui.QueueUpdateDraw(func() {
		a.connect(core.Profile{ID: "retry", Name: "Local", Address: listener.Addr().String(), Nick: "me", DisableTLS: true, Reconnect: true, Channels: []string{"#go"}}, "", "")
	})
	wait := func(check func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			ok := false
			a.ui.QueueUpdateDraw(func() { ok = check() })
			if ok {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("timed out waiting for protocol state")
	}
	wait(func() bool {
		if len(a.networks) == 0 {
			return false
		}
		for _, e := range a.networks[0].state.Buffer("#go").Entries {
			if e.ID == "old" {
				return true
			}
		}
		return false
	})
	a.ui.QueueUpdateDraw(func() { a.selectBuffer(selection{a.networks[0], "#go"}); a.input.SetText("unsent draft") })
	dropOnce.Do(func() { close(drop) })
	wait(func() bool {
		return connections.Load() >= 2 && a.networks[0].status == "connected" && a.networks[0].state.Roster.Has("#go") && !a.networks[0].historyPending["#go"]
	})
	a.ui.QueueUpdateDraw(func() {
		if a.input.GetText() != "unsent draft" {
			t.Error("reconnect lost draft")
		}
		count := 0
		for _, e := range a.networks[0].state.Buffer("#go").Entries {
			if e.ID == "live" {
				count++
			}
		}
		if count != 1 {
			t.Error("replay duplicated live message", count)
		}
		a.older()
	})
	wait(func() bool {
		for _, e := range a.networks[0].state.Buffer("#go").Entries {
			if e.ID == "older" {
				return true
			}
		}
		return false
	})
	select {
	case <-read:
	case <-time.After(2 * time.Second):
		t.Fatal("read marker not sent")
	}
}
