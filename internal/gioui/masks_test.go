//go:build cgo && !ci

package gioui

import (
	"gioui.org/io/key"
	"image"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

type maskClient struct {
	demoOTRClient
	calls chan string
}

func (c maskClient) Tool(a irc.ToolAction) error { c.calls <- a.Wire(); return nil }

func TestMasksDesktop(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	client := maskClient{calls: make(chan string, 8)}
	n.Client, n.Ready = client, true
	a.selectBuffer(n, "#irkki")
	a.submit("/masks")
	d := a.dlg
	if d == nil {
		t.Fatal("dialog missing")
	}
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-client.calls:
			if got != want {
				t.Fatal(got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("command missing", want)
		}
	}
	expect("MODE #irkki +b")
	d.rows[0].sel = 2
	d.rows[0].onPick(2)
	expect("MODE #irkki +I")
	n.Masks.Finish("")
	d.rows[2].ed.SetText("*!*@host")
	d.refresh()
	if d.actions[2].disabled {
		t.Fatal("add unavailable")
	}
	d.actions[2].run()
	expect("MODE #irkki +I *!*@host")
	expect("MODE #irkki +I")
	a.dismissDialog()
	if n.Masks != nil {
		t.Fatal("list still active after close")
	}
}

func TestMasksDesktopKeyboard(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	n.Client, n.Ready = maskClient{calls: make(chan string, 8)}, true
	a.selectBuffer(n, "#irkki")
	a.submit("/masks")
	d := a.dlg
	for _, mask := range []string{"*!*@test.example", "alice!*@*", "*!*@*.bad.example"} {
		n.Masks.Accept(n.State.Roster, irc.Message{Command: "367", Params: []string{"me", "#irkki", mask, "admin!irc@example.org", "1700000000"}})
	}
	n.Masks.Finish("")
	a.mgr.Unlock()
	r.frames(3)
	if !r.focused(d.rows[1].ed) {
		t.Fatal("search should start focused")
	}
	r.typ("alice")
	if got := n.Masks.Filter(d.rows[1].ed.Text()); len(got) != 1 || got[0].Mask != "alice!*@*" {
		t.Fatal(got)
	}
	r.size = image.Pt(900, 600)
	r.frames(3)
	r.tabTo(d.rows[2].ed)
	r.typ("bob!*@*")
	if d.actions[2].disabled || a.input.Text() != "" {
		t.Fatal("mask entry failed")
	}
	r.key(key.NameEscape, 0)
	if a.dlg != nil || n.Masks != nil {
		t.Fatal("Escape did not dismiss mask list")
	}
}
