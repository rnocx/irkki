package ui

import (
	"fyne.io/fyne/v2/test"
	"testing"
	"time"
)

func TestUnifiedLayoutRendersAfterSwitching(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	s.w.Show()
	defer s.w.Close()
	v := s.networks[0].view
	v.profile = connectionProfile{ID: "libera", Name: "Libera"}
	v.nick = "alex"
	v.ready = true
	v.status.SetText("alex · connected")
	for _, line := range []string{":s 005 alex PREFIX=(qaohv)~&@%+ :supported", ":alex JOIN #irkki", ":s 353 alex = #irkki :~mira &jonas @emma +kai alex lina noah", ":s 366 alex #irkki :end", ":s 332 alex #irkki :Irkki development · /help for commands"} {
		serverLine(t, v, line)
	}
	v.ensureBuffer("#golang", false)
	v.ensureBuffer("mira", false)
	for i, m := range []chatLine{{Author: "mira", Text: "The unified buffer list is looking good."}, {Author: "alex", Text: "Each server can fold independently."}, {Author: "emma", Text: "The nicklist now groups people by rank, too."}, {Author: "jonas", Text: "And Appearance includes a wallpaper-derived theme."}} {
		m.At = time.Date(2026, 11, 9, 17, 10+i, 0, 0, time.Local)
		v.addLine("#irkki", m, true)
	}
	two := makeView(a, s.w)
	two.profile = connectionProfile{ID: "oftc", Name: "OFTC"}
	two.ready = true
	two.nick = "alex"
	s.attach(two)
	two.ensureBuffer("#wayland", false)
	two.ensureBuffer("#debian", false)
	three := makeView(a, s.w)
	three.profile = connectionProfile{ID: "work", Name: "Work"}
	three.ready = true
	three.nick = "alex"
	s.attach(three)
	three.ensureBuffer("#team", false)
	three.ensureBuffer("#release", false)
	s.activate(v)
	v.jumpBuffer("#irkki")
	for i := 0; i < 5; i++ {
		two.addLine("#debian", chatLine{Author: "sam", Text: "Background network message"}, true)
	}
	s.toggleGroup(two)
	// Rendering catches negative sizes caused by a frame being owned by both
	// the hidden tab layout and the unified window.
	if image := s.w.Canvas().Capture(); image.Bounds().Dx() == 0 {
		t.Fatal("empty workspace capture")
	}
	s.setUnified(false)
	s.setUnified(true)
	if s.w.Content().Size().Width < 280 {
		t.Fatal("switching layouts lost the window dimensions")
	}
	s.w.Canvas().Capture()
}
