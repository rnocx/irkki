// Package help holds the command and shortcut list behind /help, and the
// filtering and selection both clients share.
package help

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/keybind"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
)

// Section names beyond the command groups.
const (
	All     = "All"
	Scripts = "Scripts"
	Keys    = "Keys"
)

// Item is one line of help: a command, or a shortcut in the Keys section.
type Item struct {
	Section string
	Name    string // the command with its slash, or the key to press
	Usage   string
	Summary string
	Script  string // the script that added the command
	Aliases []string
	Keys    []string // shortcuts that do the same
}

// commandKeys maps a command to the shortcut that does the same thing.
var commandKeys = map[string]string{
	"/connect": "connections", "/find": "find", "/next": "unread", "/close": "close",
	"/settings": "settings", "/nickmenu": "nick_actions", "/focus": "focus_split", "/quit": "quit",
}

type keyLabel struct{ action, label string }

var terminalKeys = []keyLabel{
	{"switcher", "Switch buffer"}, {"unread", "Next unread buffer"}, {"mentions", "Next unread mention"},
	{"previous", "Previous buffer"}, {"next", "Next buffer"}, {"last", "Back to the last buffer"},
	{"close", "Close buffer"}, {"find", "Find in buffer"}, {"focus_split", "Switch between split buffers"}, {"switch_target", "Type to the next host from a merged Irkki window"},
	{"nick_actions", "Nickname actions"}, {"buffers", "Show or hide the buffer list"},
	{"nicks", "Show or hide the nicklist"}, {"connections", "Connections"}, {"settings", "Settings"}, {"quit", "Quit Irkki"},
}

var desktopKeys = []keyLabel{
	{"switcher", "Switch buffer"}, {"unread", "Next unread buffer"}, {"mentions", "Mentions view"},
	{"previous", "Previous buffer"}, {"next", "Next buffer"}, {"last", "Back to the last buffer"}, {"close", "Close buffer"},
	{"search", "Find in buffer"}, {"buffers", "Show or hide the buffer list"},
	{"nicks", "Show or hide the nicklist"}, {"connections", "Connections"}, {"settings", "Settings"},
	{"switch_target", "In the merged Irkki window, type to the next host"},
}

// Items lists the help of one client in section order.
func Items(terminal bool, scripts []script.CommandInfo, keys keybind.Bindings) []Item {
	var items []Item
	for _, group := range append(slices.Clone(command.Groups), "Other") {
		for _, s := range command.For(terminal) {
			if s.Group() != group {
				continue
			}
			item := Item{Section: group, Name: s.Name, Usage: s.Usage, Summary: s.Summary, Aliases: s.Aliases}
			action := commandKeys[s.Name]
			if !terminal && s.Name == "/find" {
				action = "search"
			}
			if !terminal && s.Name == "/mentions" {
				action = "mentions" // the terminal's shortcut jumps between mentions instead
			}
			item.Keys = keys[action]
			items = append(items, item)
		}
		if group == "Chat" {
			items = append(items, Item{Section: group, Name: "//text", Summary: "send a message that starts with /"})
		}
	}
	for _, c := range scripts {
		items = append(items, Item{Section: Scripts, Name: c.Name, Usage: scripthost.Clean(c.Usage), Summary: scripthost.Clean(c.Summary), Script: scripthost.Clean(c.Script)})
	}
	return append(items, keyItems(terminal, keys)...)
}

func keyItems(terminal bool, keys keybind.Bindings) []Item {
	var items []Item
	add := func(label string, bound ...string) {
		if len(bound) > 0 {
			items = append(items, Item{Section: Keys, Name: bound[0], Summary: label, Keys: bound[1:]})
		}
	}
	labels := desktopKeys
	if terminal {
		labels = terminalKeys
	}
	for _, k := range labels {
		add(k.label, keys[k.action]...)
	}
	alt := keybind.AltLabel(runtime.GOOS)
	if terminal {
		add("Jump to buffer 1 to 10", alt+"+1-9, 0")
		return items
	}
	fixed := true
	for i := 1; i <= 9; i++ {
		fixed = fixed && slices.Equal(keys[fmt.Sprintf("buffer_%d", i)], []string{fmt.Sprintf("%s+%d", alt, i)})
	}
	if fixed {
		add("Go to buffer 1 to 9", alt+"+1-9")
		return items
	}
	for i := 1; i <= 9; i++ {
		add(fmt.Sprintf("Go to buffer %d", i), keys[fmt.Sprintf("buffer_%d", i)]...)
	}
	return items
}

// Syntax is the command with its arguments.
func (i Item) Syntax() string { return strings.TrimSpace(i.Name + " " + i.Usage) }

// Sentence is the summary as a sentence of its own.
func (i Item) Sentence() string {
	if i.Summary == "" {
		return ""
	}
	r := []rune(i.Summary)
	text := strings.ToUpper(string(r[0])) + string(r[1:])
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}

// Notes lists aliases, shortcuts and the script a command came from.
func (i Item) Notes() string {
	var parts []string
	if len(i.Aliases) > 0 {
		parts = append(parts, "Also "+strings.Join(i.Aliases, ", "))
	}
	if len(i.Keys) > 0 {
		label := "Shortcut "
		if i.Section == Keys {
			label = "Also "
		}
		parts = append(parts, label+strings.Join(i.Keys, ", "))
	}
	if i.Script != "" {
		parts = append(parts, "Added by the script "+i.Script)
	}
	return strings.Join(parts, " · ")
}

// named reports whether the command goes by name, which starts with a slash.
func (i Item) named(name string) bool {
	return i.Section != Keys && (strings.EqualFold(i.Name, name) || slices.ContainsFunc(i.Aliases, func(a string) bool { return strings.EqualFold(a, name) }))
}

func (i Item) prefixed(prefix string) bool {
	return i.Section != Keys && slices.ContainsFunc(append([]string{i.Name}, i.Aliases...), func(n string) bool {
		return strings.HasPrefix(strings.ToLower(n), prefix)
	})
}

// matches reports whether the item fits a lowercase query. One that starts
// with a slash is a command being typed, so its arguments are left out.
func (i Item) matches(query string) bool {
	words := strings.Fields(query)
	if len(words) == 0 {
		return true
	}
	if strings.HasPrefix(words[0], "/") {
		if len(words) > 1 || strings.HasSuffix(query, " ") {
			return i.named(words[0])
		}
		return i.prefixed(words[0])
	}
	text := strings.ToLower(strings.Join(append([]string{i.Name, i.Usage, i.Summary, i.Script}, append(slices.Clone(i.Aliases), i.Keys...)...), " "))
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// View is what a client shows of the list: a section, a filter and a selection.
type View struct {
	items   []Item
	section string // empty for all of them
	query   string
	cursor  int
}

// SetItems replaces the list and keeps the selected command if it is still there.
func (v *View) SetItems(items []Item) {
	old, ok := v.Selected()
	v.items = items
	if v.section != "" && !slices.Contains(v.Sections(), v.section) {
		v.section = ""
	}
	if ok {
		for i, item := range v.Matches() {
			if item.Section == old.Section && item.Name == old.Name {
				v.cursor = i
				return
			}
		}
	}
	v.Select(v.cursor)
}

// Sections lists All and then every section that has items.
func (v *View) Sections() []string {
	out := []string{All}
	for _, i := range v.items {
		if out[len(out)-1] != i.Section {
			out = append(out, i.Section)
		}
	}
	return out
}

// Section is the open section.
func (v *View) Section() string {
	if v.section == "" {
		return All
	}
	return v.section
}

// SetSection opens a section at its first match.
func (v *View) SetSection(name string) {
	if name == All {
		name = ""
	}
	v.section = name
	v.best()
}

// StepSection moves to the next or previous section, wrapping at the ends.
func (v *View) StepSection(delta int) {
	s := v.Sections()
	v.SetSection(s[((slices.Index(s, v.Section())+delta)%len(s)+len(s))%len(s)])
}

// Count is how many items of a section fit the filter.
func (v *View) Count(section string) int {
	n := 0
	q := strings.ToLower(v.query)
	for _, i := range v.items {
		if (section == All || i.Section == section) && i.matches(q) {
			n++
		}
	}
	return n
}

// Query is the filter text.
func (v *View) Query() string { return v.query }

// SetQuery filters the list and selects the closest match.
func (v *View) SetQuery(query string) {
	if query == v.query {
		return
	}
	v.query = query
	v.best()
}

// best selects the command the filter names, or one that starts with it, ahead
// of commands that only mention the words.
func (v *View) best() {
	v.cursor = 0
	words := strings.Fields(strings.ToLower(v.query))
	if len(words) == 0 {
		return
	}
	name := "/" + strings.TrimPrefix(words[0], "/")
	items := v.Matches()
	i := slices.IndexFunc(items, func(i Item) bool { return i.named(name) })
	if i < 0 {
		i = slices.IndexFunc(items, func(i Item) bool { return i.prefixed(name) })
	}
	v.cursor = max(0, i)
}

// Matches lists the items on show.
func (v *View) Matches() []Item {
	var out []Item
	q := strings.ToLower(v.query)
	for _, i := range v.items {
		if (v.section == "" || i.Section == v.section) && i.matches(q) {
			out = append(out, i)
		}
	}
	return out
}

// Cursor is the index of the selected item in Matches.
func (v *View) Cursor() int { return v.cursor }

// Select moves the selection to an index, stopping at the ends.
func (v *View) Select(i int) { v.cursor = max(0, min(i, len(v.Matches())-1)) }

// Move moves the selection by a number of items.
func (v *View) Move(delta int) { v.Select(v.cursor + delta) }

// Selected is the item under the selection.
func (v *View) Selected() (Item, bool) {
	items := v.Matches()
	if v.cursor >= len(items) {
		return Item{}, false
	}
	return items[v.cursor], true
}

// Open clears the section and filter. With a name it selects that command, and
// reports false without changing anything if there is none.
func (v *View) Open(name string) bool {
	at := 0
	if name != "" {
		name = "/" + strings.TrimPrefix(name, "/")
		at = slices.IndexFunc(v.items, func(i Item) bool { return i.named(name) })
		if at < 0 {
			return false
		}
	}
	v.section, v.query, v.cursor = "", "", at
	return true
}

// Input is what the message box should hold to use the selected command, with
// any arguments already typed in the filter. It is empty for a shortcut.
func (v *View) Input() string {
	item, ok := v.Selected()
	if !ok || item.Section == Keys {
		return ""
	}
	if item.Name == "//text" {
		return "//"
	}
	if first, rest, typed := strings.Cut(v.query, " "); typed && item.named(first) {
		return item.Name + " " + rest
	}
	if item.Usage == "" {
		return item.Name
	}
	return item.Name + " "
}
