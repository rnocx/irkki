// Package showcase is the made-up conversation behind the documentation
// screenshots. The desktop demo and the terminal screenshot test both read it,
// so the two sets of pictures show the same people saying the same things.
// The network names and addresses are those of public networks and are sample
// data only: neither the demo nor the screenshot tests connect to them.
package showcase

import "time"

// Nick is the user's own nickname on every network.
const Nick = "rnocx"

// The two networks that appear in most pictures.
const (
	Libera     = "Libera"
	LiberaAddr = "irc.libera.chat:6697"
	OFTC       = "OFTC"
	OFTCAddr   = "irc.oftc.net:6697"
)

// Topics of the channels both clients show.
const (
	IrkkiTopic       = "Thursday meetup, upstairs 18:30"
	DevelopmentTopic = "Build, review, ship"
	PackagingTopic   = "Packaging help"
)

// At turns a position in the sample morning into a time on a fixed date.
func At(min, sec int) time.Time {
	return time.Date(2026, 11, 15, 10, min, sec, 0, time.Local)
}

// Line is one chat message.
type Line struct {
	Min, Sec          int
	Nick, Text        string
	Unread, Highlight bool
}

// Member is one person in a channel, with the status prefix if any.
type Member struct{ Nick, Prefix string }

// Irkki is the backlog of #irkki on Libera.
var Irkki = []Line{
	{Min: 42, Nick: "Mira", Text: "morning. did anyone else get soaked on the way in?"},
	{Min: 42, Sec: 13, Nick: Nick, Text: "all the way from the station"},
	{Min: 42, Sec: 26, Nick: "Jonas", Text: "still dry here, for about another hour"},
	{Min: 42, Sec: 39, Nick: "Emma", Text: "the forecast says it clears up after lunch"},
	{Min: 42, Sec: 52, Nick: "Kai", Text: "good, I wanted to walk over to the market"},
	{Min: 43, Sec: 5, Nick: Nick, Text: "if you go at lunch, can you pick up coffee from the roastery?"},
	{Min: 43, Sec: 18, Nick: "Mira", Text: "+1, we are down to the emergency decaf"},
	{Min: 43, Sec: 31, Nick: "Noah", Text: "I finally fixed my router, for the record"},
	{Min: 43, Sec: 44, Nick: Nick, Text: "what was it in the end?"},
	{Min: 43, Sec: 57, Nick: "Noah", Text: "a dying power brick. two weekends of reading logs"},
	{Min: 44, Sec: 10, Nick: "Lina", Text: "Huomenta kaikille! Kahvi on jo valmista."},
	{Min: 44, Sec: 23, Nick: "Kai", Text: "did you just say there is coffee?"},
	{Min: 44, Sec: 36, Nick: "Lina", Text: "at my place, yes"},
	{Min: 44, Sec: 49, Nick: "Emma", Text: "who is coming to the meetup on Thursday?"},
	{Min: 45, Sec: 2, Nick: "Jonas", Text: "I am, if the trains behave"},
	{Min: 45, Sec: 15, Nick: "Sam", Text: "I can make it after seven"},
	{Min: 45, Sec: 28, Nick: Nick, Text: "same, save me a chair"},
	{Min: 45, Sec: 41, Nick: "Ari", Text: "the venue moved, by the way. it is the room upstairs now"},
	{Min: 45, Sec: 54, Nick: "Jonas", Text: "last time my train sat outside the bridge for half an hour and I walked in as the final talk was ending, so this time I am leaving work early and bringing a book just in case"},
	{Min: 46, Sec: 7, Nick: "Kai", Text: "bring two books"},
	{Min: 46, Sec: 20, Nick: "Yuki", Text: "I will bring an HDMI adapter, the old one never works"},
	{Min: 46, Sec: 33, Nick: "Theo", Text: "good call, that projector hates my laptop"},
	{Min: 46, Sec: 46, Nick: "Mira", Text: "anyone want to split a pizza order afterwards?"},
	{Min: 46, Sec: 52, Nick: "Kai", Text: "photos from last month are at https://example.org/meetup/photos if anyone wants them"},
	{Min: 46, Sec: 59, Nick: "Emma", Text: Nick + ": are you still bringing the sign-up sheet?", Unread: true, Highlight: true},
	{Min: 47, Sec: 12, Nick: Nick, Text: "yes, it is already in my bag", Unread: true},
	{Min: 47, Sec: 25, Nick: "Theo", Text: "put me down on it too", Unread: true},
	{Min: 47, Sec: 38, Nick: "Robin", Text: "and me, I might be a bit late", Unread: true},
}

// Development is the unread run in #development on Libera. One line is
// addressed to the user, which gives the channel its mention.
var Development = []Line{
	{Min: 50, Nick: "Kai", Text: "has anyone looked at last night's failed build?", Unread: true},
	{Min: 50, Sec: 20, Nick: "Emma", Text: "the runner ran out of disk. it passed on retry", Unread: true},
	{Min: 50, Sec: 35, Nick: "Jonas", Text: "I cleared the old caches on it just now", Unread: true},
	{Min: 50, Sec: 55, Nick: "Kai", Text: "thanks, I will restart the others", Unread: true},
	{Min: 51, Sec: 10, Nick: "Ari", Text: "can I squeeze a docs fix in before we tag?", Unread: true},
	{Min: 51, Sec: 25, Nick: "Mira", Text: "if it is in before noon, yes", Unread: true},
	{Min: 51, Sec: 35, Nick: "Ari", Text: "pushed. just a typo in the install steps", Unread: true},
	{Min: 52, Nick: "Emma", Text: Nick + ": could you review the parser patch today?", Unread: true, Highlight: true},
	{Min: 52, Sec: 20, Nick: "Jonas", Text: "I can do the second pass after that", Unread: true},
	{Min: 52, Sec: 30, Nick: "Mira", Text: "release notes are drafted, shout if I missed something", Unread: true},
	{Min: 52, Sec: 40, Nick: "Kai", Text: "the new config example is not mentioned", Unread: true},
	{Min: 52, Sec: 50, Nick: "Mira", Text: "good catch, adding it now", Unread: true},
}

// Packaging is #packaging on OFTC.
var Packaging = []Line{
	{Min: 10, Nick: "buildbot", Text: "Reminder: the freeze starts next week.", Unread: true},
}

// Private is the private conversation with Mira on Libera.
var Private = []Line{
	{Min: 20, Nick: "Mira", Text: "are you coming on Thursday, or is it still a maybe?"},
	{Min: 20, Sec: 30, Nick: Nick, Text: "definitely. I should be there by seven"},
	{Min: 21, Nick: "Mira", Text: "good. I turned on OTR, so I can send you the door code"},
	{Min: 21, Sec: 20, Nick: Nick, Text: "checked your fingerprint over the phone, go ahead"},
}

// Members is the nicklist of #irkki.
var Members = []Member{
	{"Mira", "~"}, {"Emma", "@"}, {"Jonas", "@"}, {"Kai", "+"}, {Nick, ""},
	{"Ari", ""}, {"Iris", ""}, {"Lina", ""}, {"Noah", ""}, {"Robin", ""},
	{"Sam", ""}, {"Theo", ""}, {"Yuki", ""},
}
