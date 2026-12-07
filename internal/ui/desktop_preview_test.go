package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Opt-in visual fixture. Generates deterministic screenshots using synthetic
// conversations only: no saved profiles, credentials or live network activity.
func TestDesktopPreview(t *testing.T) {
	dir := os.Getenv("IRKKI_PREVIEW_DIR")
	if dir == "" {
		t.Skip("set IRKKI_PREVIEW_DIR to render desktop previews")
	}
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	s.w.Show()
	defer s.w.Close()
	v := s.networks[0].view
	v.profile = connectionProfile{ID: "preview-libera", Name: "Libera"}
	v.nick = "alex"
	v.ready = true
	v.status.SetText("alex · connected")
	for _, line := range []string{":s 005 alex PREFIX=(qaohv)~&@%+ :supported", ":alex JOIN #irkki", ":s 353 alex = #irkki :~Mira @Jonas @Emma +Kai alex Lina Noah Sam Ari Theo Iris Robin", ":s 366 alex #irkki :end", ":s 332 alex #irkki :A calmer place to build something good."} {
		serverLine(t, v, line)
	}
	for _, name := range []string{"#development", "#general", "#off-topic", "Mira", "Jonas"} {
		v.ensureBuffer(name, false)
	}
	messages := []struct{ nick, text string }{
		{"Mira", "The desktop app is starting to feel like its own thing."},
		{"alex", "Keep the chat dense though. It's still IRC."},
		{"Jonas", "Agreed. Small controls, more conversation."},
		{"Emma", "The sidebar feels much quieter now."},
		{"Kai", "Can I still collapse each network separately?"},
		{"alex", "Yes, and resize both side panels."},
		{"Mira", "Nice. I switch between Libera and OFTC all day."},
		{"Noah", "Private messages should use the whole chat width."},
		{"alex", "The member list stays hidden in private messages."},
		{"Lina", "Perfect."},
		{"Jonas", "Tab completion cycles through the matching nicks now."},
		{"Kai", "And Shift+Tab goes backwards?"},
		{"alex", "Yep. It works in the middle of a message too."},
		{"Emma", "This is a good balance: modern frame, IRC transcript."},
		{"Mira", "Exactly. No bubbles and no giant message blocks."},
		{"Sam", "The timestamps make busy channels easier to follow."},
		{"alex", "Fonts and themes are still customizable."},
		{"Ari", "I like this mint accent."},
		{"Jonas", "A longer line should wrap under the message body, keeping the timestamp and nickname columns aligned even when you resize the window or switch to another font."},
		{"Kai", "Can we keep the rank headings tight as well?"},
		{"alex", "Small padding, one heading row, then the names."},
		{"Iris", "Much better use of space."},
		{"Mira", "I'll try it with my other theme next."},
		{"Emma", "alex: This is the direction I was hoping for."},
		{"alex", "Great. Let's keep polishing this version."},
		{"Theo", "Compact where it matters."},
		{"Robin", "And a proper desktop feel around it."},
	}
	v.history["#irkki"] = nil
	for i, message := range messages {
		v.history["#irkki"] = append(v.history["#irkki"], chatLine{ID: uint64(i + 1), Author: message.nick, Text: message.text, At: time.Date(2026, 11, 10, 10, 42+i/5, (i*13)%60, 0, time.Local), Highlight: i == 23})
	}
	v.divider = 24
	v.counts.Set("#development", 12, v.counts.Highlights("#development"))
	two := makeView(a, s.w)
	two.profile = connectionProfile{ID: "preview-oftc", Name: "OFTC"}
	two.ready = true
	two.nick = "alex"
	s.attach(two)
	two.ensureBuffer("#debian", false)
	two.counts.Set("#debian", 4, two.counts.Highlights("#debian"))
	s.toggleGroup(two)
	s.activate(v)
	v.selectBuffer("#irkki")
	v.divider = 24
	v.render()
	s.refreshTree()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	capture := func(name string, w, h float32) {
		s.w.Resize(fyne.NewSize(w, h))
		s.active.view.frame.Refresh()
		image := s.w.Canvas().Capture()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, image); err != nil {
			t.Fatal(err)
		}
	}
	capture("desktop-modern.png", 1280, 800)
	capture("desktop-narrow.png", 760, 620)
	v.history["Mira"] = []chatLine{{ID: 50, Author: "Mira", Text: "Private conversations get the whole chat area.", At: time.Date(2026, 11, 10, 10, 50, 0, 0, time.Local)}}
	v.selectBuffer("Mira")
	capture("desktop-private.png", 1000, 680)
	v.applyAppearance(themeCatalog(nil)["Catppuccin Latte"], nil, 13)
	v.selectBuffer("#irkki")
	capture("desktop-light.png", 1280, 800)
	v.showConnections(false)
	capture("desktop-connections.png", 1000, 740)
}
