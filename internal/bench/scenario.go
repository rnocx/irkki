package bench

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

// The scenario. Scale (IRKKI_BENCH_SCALE) shrinks line counts and durations
// for smoke runs; 1 is the real thing.
const (
	Channels       = 20
	BacklogLines   = 10000 // per channel
	FloodRate      = 200   // lines per second, all channels together
	FloodSeconds   = 30
	IdleSeconds    = 20
	SwitchRounds   = 5
	ScrollStep     = 25 // lines per scroll step
	ScrollPasses   = 3  // bottom to top and back, this many times
	BusyShare      = 0.25
	Seed           = 20260101
	OwnNick        = "irkkibench"
	NetworkName    = "Bench"
	backlogStartAt = "2026-01-01T00:00:00Z"
)

// Line is one chat line of the scenario.
type Line struct {
	Channel string
	Nick    string
	Text    string
	// At is the server-time tag for backlog lines; zero for live lines, which
	// take the arrival time like real traffic.
	At time.Time
}

// ChannelNames returns the 20 channel names. The first is the busy one that
// the flood is viewed in.
func ChannelNames() []string {
	names := []string{"#irkki", "#general", "#linux", "#golang", "#music", "#games", "#dev", "#help", "#offtopic", "#news",
		"#security", "#sysadmin", "#python", "#rust", "#web", "#hardware", "#photo", "#books", "#cooking", "#random"}
	return names[:Channels]
}

var nicks = func() []string {
	base := []string{"alice", "bob", "carol", "dave", "erin", "frank", "grace", "heidi", "ivan", "judy", "mallory", "niaj",
		"olivia", "peggy", "rupert", "sybil", "trent", "victor", "walter", "xena", "yuri", "zed", "Kai", "Mira", "Jonas",
		"Emma", "Noah", "Lina", "Theo", "Robin", "Sam", "Ari", "Iris", "kernelpanic", "n0tbot", "the_wizard", "dbus|away",
		"[cat]", "ghost_", "`tick`", "lurker42", "pixel-pusher", "gopherette", "segfault", "nullptr", "bashful", "hexa",
		"quokka", "rivet", "sable", "tundra", "umbra", "vex", "wren", "xylo", "yarrow", "zinc", "ops-bot", "relay|bridge", "foo"}
	return base
}()

var words = strings.Fields(`the a to of and in is it that for on with as was are this be at have not or from but they you
we can will just like about what when there which if more some would so out up one all has had get new use time work
good make how see also then any only could now very think still way even back look want need try thing server client
channel build release patch commit branch merge test fails passes config kernel driver package version update install
compile binary linux window mouse keyboard network latency buffer memory cache thread socket handshake certificate
logs error crash restart deploy cluster database query index schema migration backup restore script editor terminal
theme font colour pixel render frame scroll switch connect reconnect timeout bouncer nick topic mode kick ban voice
music album song track playlist game level boss patch notes recipe coffee bread soup photo lens book chapter`)

var urls = []string{
	"https://github.com/rnocx/irkki/issues/142",
	"https://example.org/docs/desktop-client?section=scrollback#wrapping",
	"http://paste.example.net/p/8fK2xQ",
	"https://www.youtube.com/watch?v=dQw4w9WgXcQ",
	"https://en.wikipedia.org/wiki/Internet_Relay_Chat",
	"https://go.dev/doc/effective_go",
}

var colours = []string{"\x0304", "\x0307", "\x0309", "\x0311", "\x0312", "\x0313", "\x0302,08", "\x0301,00"}

func sentence(r *rand.Rand, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(words[r.Intn(len(words))])
	}
	return b.String()
}

func pickNick(r *rand.Rand) string {
	// A few people talk a lot: squaring the draw skews towards the front.
	f := r.Float64()
	return nicks[int(f*f*float64(len(nicks)))%len(nicks)]
}

// text makes one message body: mostly short, about 5% long enough to wrap
// several times, some URLs, mIRC colour codes and /me actions.
func text(r *rand.Rand) string {
	var s string
	switch p := r.Float64(); {
	case p < 0.05:
		s = sentence(r, 45+r.Intn(30)) // 280-500 characters
	case p < 0.30:
		s = sentence(r, 12+r.Intn(14))
	default:
		s = sentence(r, 2+r.Intn(10))
	}
	switch q := r.Float64(); {
	case q < 0.04:
		s += " " + urls[r.Intn(len(urls))]
	case q < 0.07:
		c := colours[r.Intn(len(colours))]
		s = c + sentence(r, 1+r.Intn(3)) + "\x03 " + s
	case q < 0.09:
		s = "\x02" + sentence(r, 1+r.Intn(2)) + "\x02: " + s
	case q < 0.11:
		s = "\x01ACTION " + s + "\x01"
	case q < 0.14:
		s += "?"
	}
	return s
}

// BacklogFor returns n lines for channel index ch, oldest first, with server-time
// stamps seven seconds apart on average. The same ch and n always give the
// same lines.
func BacklogFor(ch, n int) []Line {
	r := rand.New(rand.NewSource(Seed + int64(ch)*7919))
	name := ChannelNames()[ch]
	at, _ := time.Parse(time.RFC3339, backlogStartAt)
	at = at.Add(time.Duration(ch) * time.Minute)
	out := make([]Line, n)
	for i := range out {
		at = at.Add(time.Duration(1+r.Intn(13)) * time.Second)
		out[i] = Line{Channel: name, Nick: pickNick(r), Text: text(r), At: at}
	}
	return out
}

// FloodLines returns the first total lines of the live flood: channel 0 (the busy
// one) gets BusyShare of them, the rest are spread evenly. Live lines carry no
// time tag.
func FloodLines(total int) []Line {
	r := rand.New(rand.NewSource(Seed ^ 0x5eed))
	names := ChannelNames()
	out := make([]Line, total)
	for i := range out {
		ch := 0
		if r.Float64() >= BusyShare {
			ch = 1 + r.Intn(Channels-1)
		}
		out[i] = Line{Channel: names[ch], Nick: pickNick(r), Text: text(r)}
	}
	return out
}

// Message is the PRIVMSG a server would send for the line.
func (l Line) Message() irc.Message {
	m := irc.Message{
		Prefix:  fmt.Sprintf("%s!%s@host.example.net", l.Nick, strings.Trim(strings.ToLower(l.Nick), "[]`|_-")),
		Command: "PRIVMSG",
		Params:  []string{l.Channel, l.Text},
	}
	if !l.At.IsZero() {
		m.Tags = map[string]string{"time": l.At.UTC().Format("2006-01-02T15:04:05.000Z")}
	}
	return m
}

// Setup returns the server lines that open the session: the ISUPPORT PREFIX
// and, for each channel, a NAMES reply for the people who talk there.
func Setup() []irc.Message {
	out := []irc.Message{{Prefix: "irc.bench.example", Command: "005", Params: []string{OwnNick, "PREFIX=(ov)@+", "CHANTYPES=#", "are supported by this server"}}}
	for _, ch := range ChannelNames() {
		var names []string
		for i, n := range nicks {
			switch {
			case i%17 == 0:
				names = append(names, "@"+n)
			case i%5 == 0:
				names = append(names, "+"+n)
			default:
				names = append(names, n)
			}
		}
		names = append(names, OwnNick)
		out = append(out,
			irc.Message{Prefix: "irc.bench.example", Command: "353", Params: []string{OwnNick, "=", ch, strings.Join(names, " ")}},
			irc.Message{Prefix: "irc.bench.example", Command: "366", Params: []string{OwnNick, ch, "End of /NAMES list."}})
	}
	return out
}
