package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
)

type followRig struct {
	*testing.T
	a *app
	n int
}

func newFollowRig(t *testing.T, classic bool, lines int) *followRig {
	a := renderFixture(t)
	a.setClassic(classic)
	r := &followRig{T: t, a: a}
	for range lines {
		r.add()
	}
	r.draw()
	return r
}

func (r *followRig) add() {
	r.n++
	r.a.selected.n.state.Buffer(r.a.selected.name).Add(core.Entry{ID: fmt.Sprint("f", r.n), At: time.Now(), Text: fmt.Sprintf("<ronny> line %d %s", r.n, strings.Repeat("word ", r.n%40))})
	r.a.render()
}

func (r *followRig) draw() string { return classicScreen(r.a, 112) }

// wheel turns the mouse wheel over the chat, through the same path as a real
// event: the app sees it first and the text view gets whatever is left.
func (r *followRig) wheel(action tview.MouseAction, times int) {
	x, y, _, _ := r.a.chat.GetInnerRect()
	for range times {
		e, action := r.a.chatMouse(tcell.NewEventMouse(x+2, y+2, tcell.ButtonNone, 0), action)
		if e != nil {
			r.a.chat.MouseHandler()(action, e, func(tview.Primitive) {})
		}
		r.draw()
	}
}

func (r *followRig) key(k tcell.Key) {
	if e := r.a.ui.GetInputCapture()(tcell.NewEventKey(k, 0, 0)); e != nil {
		r.a.chat.InputHandler()(e, func(tview.Primitive) {})
	}
	r.draw()
}

func (r *followRig) held() bool { return r.a.view(r.a.selected).Hold }

func (r *followRig) mustFollow(what string) {
	r.Helper()
	if r.held() {
		r.Fatalf("%s: still held at the bottom", what)
	}
	r.add()
	if want := fmt.Sprintf("line %d ", r.n); !strings.Contains(r.draw(), want) {
		r.Fatalf("%s: new message %q is off screen", what, want)
	}
}

func TestScrollingToTheBottomFollowsLiveChat(t *testing.T) {
	for _, classic := range []bool{true, false} {
		t.Run(fmt.Sprintf("classic=%v", classic), func(t *testing.T) {
			r := newFollowRig(t, classic, 80)
			b := r.a.selected.n.state.Buffer(r.a.selected.name)
			r.wheel(tview.MouseScrollUp, 10)
			if !r.held() {
				t.Fatal("scrolling up should hold the view")
			}
			top, _ := r.a.chat.GetScrollOffset()
			r.add()
			r.draw()
			if now, _ := r.a.chat.GetScrollOffset(); now != top {
				t.Fatalf("a new message moved the held view from %d to %d", top, now)
			}
			r.wheel(tview.MouseScrollDown, 5)
			if !r.held() {
				t.Fatal("followed before reaching the bottom")
			}
			r.wheel(tview.MouseScrollDown, 40)
			r.mustFollow("wheel")
			if b.Unread != 0 {
				t.Fatalf("%d messages still unread at the bottom", b.Unread)
			}
			r.wheel(tview.MouseScrollUp, 3)
			for range 10 {
				r.key(tcell.KeyPgDn)
			}
			r.mustFollow("Page Down")
		})
	}
}

func TestScrollingAShortBufferKeepsFollowing(t *testing.T) {
	r := newFollowRig(t, true, 0)
	r.wheel(tview.MouseScrollUp, 3)
	r.mustFollow("wheel up with nothing above")
}

func TestMovingPastTheLastMessageFollowsLiveChat(t *testing.T) {
	r := newFollowRig(t, true, 80)
	r.key(tcell.KeyPgUp)
	if r.a.chrome.cursor == "" {
		t.Fatal("Page Up should select a message")
	}
	rows := len(r.a.transcript().rows)
	r.a.selectRow(rows - 1)
	if !r.held() {
		t.Fatal("the last message should be selectable")
	}
	r.key(tcell.KeyDown)
	r.mustFollow("Down on the last message")
	if !r.a.input.HasFocus() {
		t.Fatal("typing should go to the message box again")
	}
}

func TestWheelToTheBottomReturnsTypingToTheInput(t *testing.T) {
	r := newFollowRig(t, true, 80)
	r.key(tcell.KeyPgUp)
	r.wheel(tview.MouseScrollDown, 60)
	r.mustFollow("wheel after selecting a message")
	if !r.a.input.HasFocus() {
		t.Fatal("typing should go to the message box again")
	}
}
