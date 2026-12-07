// Package completion handles frontend-independent, Unicode-aware word cycling.
package completion

import (
	"sort"
	"strings"
	"unicode"

	"github.com/rnocx/irkki/internal/command"
)

// Commands lists every registered command name, from internal/command.
var Commands = func() []string {
	out := []string{}
	for _, spec := range command.Registry {
		out = append(out, spec.Name)
	}
	return out
}()
var Emoji = map[string]string{
	":smile:": "😄", ":grin:": "😁", ":joy:": "😂", ":laughing:": "😆", ":wink:": "😉", ":blush:": "😊", ":sunglasses:": "😎", ":thinking:": "🤔", ":shrug:": "🤷", ":cry:": "😢", ":sob:": "😭", ":angry:": "😠", ":rage:": "😡", ":scream:": "😱", ":sleeping:": "😴", ":neutral_face:": "😐", ":upside_down_face:": "🙃", ":facepalm:": "🤦", ":heart_eyes:": "😍", ":heart:": "❤️", ":broken_heart:": "💔", ":blue_heart:": "💙", ":green_heart:": "💚", ":purple_heart:": "💜", ":fire:": "🔥", ":thumbsup:": "👍", ":thumbsdown:": "👎", ":wave:": "👋", ":clap:": "👏", ":pray:": "🙏", ":muscle:": "💪", ":ok_hand:": "👌", ":v:": "✌️", ":eyes:": "👀", ":rocket:": "🚀", ":tada:": "🎉", ":party_popper:": "🎉", ":confetti_ball:": "🎊", ":sparkles:": "✨", ":star:": "⭐", ":zap:": "⚡", ":boom:": "💥", ":100:": "💯", ":check:": "✅", ":white_check_mark:": "✅", ":x:": "❌", ":warning:": "⚠️", ":question:": "❓", ":exclamation:": "❗", ":bulb:": "💡", ":bug:": "🐛", ":computer:": "💻", ":keyboard:": "⌨️", ":gear:": "⚙️", ":wrench:": "🔧", ":hammer:": "🔨", ":lock:": "🔒", ":key:": "🔑", ":link:": "🔗", ":package:": "📦", ":memo:": "📝", ":book:": "📖", ":coffee:": "☕", ":tea:": "🍵", ":beer:": "🍺", ":pizza:": "🍕", ":cake:": "🎂", ":cookie:": "🍪", ":popcorn:": "🍿", ":sunny:": "☀️", ":moon:": "🌙", ":rainbow:": "🌈", ":snowflake:": "❄️", ":cat:": "🐱", ":dog:": "🐶", ":penguin:": "🐧", ":turtle:": "🐢", ":unicorn:": "🦄", ":octopus:": "🐙", ":robot:": "🤖", ":alien:": "👽", ":ghost:": "👻", ":skull:": "💀", ":poop:": "💩", ":trophy:": "🏆", ":medal:": "🏅", ":flag:": "🏳️", ":rainbow_flag:": "🏳️‍🌈", ":earth:": "🌍", ":globe:": "🌐", ":clock:": "🕒", ":hourglass:": "⌛", ":zzz:": "💤", ":handshake:": "🤝",
}

type State struct {
	Before, After string
	Matches       []string
	Index         int
	Last          string
	Cursor        int
	AddSpace      bool
}

func Candidates(prefix string, nicks, channels, commands []string) []string {
	list := nicks
	switch {
	case strings.HasPrefix(prefix, "/"):
		list = commands
	case strings.HasPrefix(prefix, ":"):
		list = nil
		for key := range Emoji {
			list = append(list, key)
		}
	case len(prefix) > 0 && strings.ContainsAny(prefix[:1], "#&!+"):
		list = channels
	}
	matches := []string{}
	seen := map[string]bool{}
	for _, word := range list {
		key := strings.ToLower(word)
		if !seen[key] && strings.HasPrefix(key, strings.ToLower(prefix)) {
			seen[key] = true
			matches = append(matches, word)
		}
	}
	sort.Slice(matches, func(i, j int) bool { return strings.ToLower(matches[i]) < strings.ToLower(matches[j]) })
	return matches
}
func Begin(text string, cursor int, nicks, channels, commands []string) *State {
	r := []rune(text)
	if cursor < 0 || cursor > len(r) {
		return nil
	}
	start, end := cursor, cursor
	for start > 0 && !unicode.IsSpace(r[start-1]) {
		start--
	}
	for end < len(r) && !unicode.IsSpace(r[end]) {
		end++
	}
	prefix := string(r[start:cursor])
	if prefix == "" {
		return nil
	}
	matches := Candidates(prefix, nicks, channels, commands)
	if len(matches) == 0 {
		return nil
	}
	for i, word := range matches {
		if emoji, ok := Emoji[word]; ok {
			matches[i] = emoji
		} else if start == 0 && !strings.HasPrefix(word, "/") && !strings.ContainsAny(word[:1], "#&!+") {
			matches[i] = word + ":"
		}
	}
	return &State{Before: string(r[:start]), After: string(r[end:]), Matches: matches, AddSpace: true}
}
func Remote(text string, cursor, start int, list []string, addSpace bool) *State {
	r := []rune(text)
	if start < 0 || start > cursor || cursor > len(r) || len(list) > 512 {
		return nil
	}
	matches := []string{}
	seen := map[string]bool{}
	for _, word := range list {
		if word == "" || len(word) > 4096 || strings.IndexFunc(word, unicode.IsControl) >= 0 || seen[word] {
			continue
		}
		seen[word] = true
		matches = append(matches, word)
	}
	if len(matches) == 0 {
		return nil
	}
	end := cursor
	for end < len(r) && !unicode.IsSpace(r[end]) {
		end++
	}
	return &State{Before: string(r[:start]), After: string(r[end:]), Matches: matches, AddSpace: addSpace}
}
func (s *State) Apply() (string, int) {
	text := s.Before + s.Matches[s.Index]
	if s.AddSpace && (s.After == "" || !unicode.IsSpace([]rune(s.After)[0])) {
		text += " "
	}
	s.Cursor = len([]rune(text))
	s.Last = text + s.After
	return s.Last, s.Cursor
}
func (s *State) Cycle(text string, cursor int, backwards bool) bool {
	if s == nil || text != s.Last || cursor != s.Cursor || len(s.Matches) == 0 {
		return false
	}
	delta := 1
	if backwards {
		delta = -1
	}
	s.Index = (s.Index + delta + len(s.Matches)) % len(s.Matches)
	return true
}

// Offer only commands handled locally by the chosen frontend. WeeChat can add
// its own command names and arguments through remote completion.
func CommandsFor(terminal bool) []string { return command.Names(terminal) }
