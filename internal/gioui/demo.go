//go:build cgo && !ci

package gioui

import (
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// loadDemo fills the window with two fake networks, for screenshots and for
// trying the interface without an IRC server. It never opens a connection.
func (a *App) loadDemo() {
	y, mo, day := time.Now().Date()
	now := time.Date(y, mo, day, 11, 0, 0, 0, time.Local)
	libera := a.netOf(a.mgr.Add(core.Profile{ID: "demo-libera", Name: "Libera", Address: "irc.libera.chat:6697", Nick: "alex", Reconnect: true}))
	oftc := a.netOf(a.mgr.Add(core.Profile{ID: "demo-oftc", Name: "OFTC", Address: "irc.oftc.net:6697", Nick: "alex", Reconnect: true}))
	for _, n := range []*network{libera, oftc} {
		n.Ready = true
		n.Status = "alex · connected"
		n.State.Nick = "alex"
		n.State.Roster.Apply(irc.Message{Command: "005", Params: []string{"alex", "PREFIX=(qaohv)~&@%+", "supported"}}, "alex")
	}
	at := func(min int, sec int) time.Time {
		return now.Add(-time.Hour).Add(time.Duration(min)*time.Minute + time.Duration(sec)*time.Second)
	}
	type msg struct {
		min, sec int
		nick     string
		text     string
		unread   bool
		hl       bool
	}
	irkki := []msg{
		{42, 0, "Mira", "The desktop app is starting to feel like its own thing.", false, false},
		{42, 13, "alex", "Keep the chat dense though. It's still IRC.", false, false},
		{42, 26, "Jonas", "Agreed. Small controls, more conversation.", false, false},
		{42, 39, "Emma", "The sidebar feels much quieter now.", false, false},
		{42, 52, "Kai", "Can I still collapse each network separately?", false, false},
		{43, 5, "alex", "Yes, and resize both side panels.", false, false},
		{43, 18, "Mira", "Nice. I switch between Libera and OFTC all day.", false, false},
		{43, 31, "Noah", "Private messages should use the whole chat width.", false, false},
		{43, 44, "alex", "The member list stays hidden in private messages.", false, false},
		{43, 57, "Lina", "Perfect.", false, false},
		{44, 10, "Jonas", "Tab completion cycles through the matching nicks now.", false, false},
		{44, 23, "Kai", "And Shift+Tab goes backwards?", false, false},
		{44, 36, "alex", "Yep. It works in the middle of a message too.", false, false},
		{44, 49, "Emma", "This is a good balance: modern frame, IRC transcript.", false, false},
		{45, 2, "Mira", "Exactly. No bubbles and no giant message blocks.", false, false},
		{45, 15, "Sam", "The timestamps make busy channels easier to follow.", false, false},
		{45, 28, "alex", "Fonts and themes are still customizable.", false, false},
		{45, 41, "Ari", "I like this mint accent.", false, false},
		{45, 54, "Jonas", "A longer line should wrap under the message body, keeping the timestamp and nickname columns aligned even when you resize the window or switch to another font.", false, false},
		{46, 7, "Kai", "Can we keep the rank headings tight as well?", false, false},
		{46, 20, "alex", "Small padding, one heading row, then the names.", false, false},
		{46, 33, "Iris", "Much better use of space.", false, false},
		{46, 46, "Mira", "I'll try it with my other theme next.", false, false},
		{46, 59, "Emma", "alex: This is the direction I was hoping for.", true, true},
		{47, 12, "alex", "Great. Let's keep polishing this version.", true, false},
		{47, 25, "Theo", "Compact where it matters.", true, false},
		{47, 38, "Robin", "And a proper desktop feel around it.", true, false},
	}
	feed := func(n *network, buffer string, lines []msg) {
		b := n.State.Buffer(buffer)
		for _, m := range lines {
			b.Add(core.Entry{Text: "<" + m.nick + "> " + m.text, At: at(m.min, m.sec), Unread: m.unread, Highlight: m.hl})
		}
	}
	feed(libera, "#irkki", irkki)
	b := libera.State.Buffer("#irkki")
	b.Topic = "A calmer place to build something good."
	b.Add(core.Entry{Text: "* Theo joined #irkki", At: at(41, 50), Kind: core.EventJoin})
	b.Add(core.Entry{Text: "* Sam sets mode +v Theo", At: at(41, 55), Kind: core.EventMode})
	b.Add(core.Entry{Text: "* Robin waves hello", At: at(47, 40), Unread: true})
	b.Entries[len(b.Entries)-1].Unread = true

	dev := libera.State.Buffer("#development")
	dev.Topic = "Build, review, ship"
	var devLines []msg
	for i := 0; i < 12; i++ {
		devLines = append(devLines, msg{50 + (i*10)/60, (i * 10) % 60, []string{"Kai", "Jonas", "Emma", "Sam"}[i%4], "CI is green on the gio-ui branch (run " + string(rune('A'+i)) + ").", true, i == 7})
	}
	feed(libera, "#development", devLines)
	libera.State.Buffer("#general")
	libera.State.Buffer("#off-topic")
	feed(libera, "Mira", []msg{{20, 0, "Mira", "Did you see the new layout?", false, false}, {20, 30, "alex", "Yes, it looks great.", false, false}})
	feed(libera, "Jonas", []msg{{30, 0, "Jonas", "ping", false, false}})
	libera.State.Buffer("Server").Add(core.Entry{Text: "*** Welcome to Libera.Chat", At: at(0, 0)})
	libera.State.Buffer("Server").Add(core.Entry{Text: "Connected to Libera", At: at(0, 1)})
	feed(oftc, "#debian", []msg{{10, 0, "dpkg", "Reminder: the freeze starts next week.", true, false}})
	oftc.State.Buffer("#debian").Topic = "Debian support"

	members := []irc.Member{
		{Nick: "Mira", Prefix: "~"}, {Nick: "Emma", Prefix: "@"}, {Nick: "Jonas", Prefix: "@"},
		{Nick: "Kai", Prefix: "+"}, {Nick: "alex"}, {Nick: "Ari"}, {Nick: "Iris"}, {Nick: "Lina"},
		{Nick: "Noah"}, {Nick: "Robin"}, {Nick: "Sam"}, {Nick: "Theo"},
	}
	libera.State.Roster.ReplaceMembers("#irkki", members)
	libera.State.Roster.ReplaceMembers("#development", members[:6])
	libera.LastSpoke["emma"] = now
	a.selectBuffer(libera, "#irkki")
}
