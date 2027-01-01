// Package command is the single registry of Irkki's slash commands. Help text
// and completion lists are generated from it so the GUI and TUI cannot drift.
package command

import (
	"errors"
	"strings"
)

// Frontend availability flags.
const (
	GUI uint8 = 1 << iota
	TUI
	Both = GUI | TUI
)

// Spec describes one slash command.
type Spec struct {
	Name    string // including the leading slash
	Aliases []string
	Usage   string // arguments only, e.g. "[#channel] [reason]"
	Summary string
	Where   uint8  // GUI, TUI or Both: where Irkki handles it locally
	Args    *Arity // nil: the handler validates its own arguments
}

// Arity bounds the number of whitespace-separated arguments. Max < 0 means
// unlimited (the last argument may carry free text).
type Arity struct{ Min, Max int }

func args(min, max int) *Arity { return &Arity{min, max} }

// Registry lists the commands available in this build in /help order.
var Registry = allCommands

// Keep the generated command reference independent of local build tags.
var allCommands = []Spec{
	{Name: "/join", Usage: "#channel [key]", Summary: "join a channel, with its key if it has one", Where: Both, Args: args(1, 2)},
	{Name: "/part", Usage: "[#channel] [reason]", Summary: "leave a channel", Where: Both, Args: args(0, -1)},
	{Name: "/query", Usage: "nick", Summary: "open a private conversation", Where: Both, Args: args(1, 1)},
	{Name: "/msg", Usage: "nick message", Summary: "send a private message", Where: Both, Args: args(2, -1)},
	{Name: "/me", Usage: "action", Summary: "send an action to this conversation", Where: Both, Args: args(1, -1)},
	{Name: "/relay", Usage: "[add api|tls.api … [-network=ID] [-server=NAME] [-channel=#NAME] [-read-only] [-chat-only] [-no-status] [-commands] [-moderate] [-queries] [-sync-reads] [-otr] [-trust-proxy]|networks|password|start|stop|restart|status|list|clients|logins|autostart on|off|disconnect <id>|remove]", Summary: "host an Irkki relay", Where: TUI},
	{Name: "/remote", Usage: "add <name> <url> [-allow-plain] | list | status [name] | connect|reconnect|disconnect|remove <name> | autoconnect <name> on|off | run <name> status|clients|logins|list|networks|connect|disconnect|reconnect|join", Summary: "manage an Irkki relay connection", Where: Both},
	{Name: "/web", Usage: "[start|stop|restart|status|password|sessions|logins|revoke <id|all>|help]", Summary: "manage local browser access", Where: TUI},
	{Name: "/upgrade", Usage: "[check|-force]", Summary: "restart into the installed Irkki if it changed", Where: TUI, Args: args(0, 1)},
	{Name: "/vault", Usage: "[lock|unlock|passwd]", Summary: "lock or unlock the encrypted password file, or change its master password", Where: Both, Args: args(0, 1)},
	{Name: "/version", Usage: "[-o]", Summary: "show the Irkki release, commit and build time (-o: send it to this conversation)", Where: Both, Args: args(0, 1)},
	{Name: "/nick", Usage: "nickname", Summary: "change your nickname", Where: Both, Args: args(1, 1)},
	{Name: "/whois", Usage: "nickname", Summary: "look up a nickname (results in Server)", Where: Both, Args: args(1, 1)},
	{Name: "/userinfo", Usage: "nickname", Summary: "show learned account/presence details", Where: Both},
	{Name: "/nickmenu", Summary: "open nickname actions", Where: TUI, Args: args(0, 0)},
	{Name: "/topic", Usage: "[text]", Summary: "view or set the channel topic (/topic - clears it)", Where: Both, Args: args(0, -1)},
	{Name: "/clear", Summary: "clear this buffer's local transcript", Where: GUI, Args: args(0, 0)},
	{Name: "/help", Usage: "[command]", Summary: "list commands, or describe one", Where: Both, Args: args(0, 1)},
	{Name: "/mentions", Summary: "open your mentions", Where: Both, Args: args(0, 0)},
	{Name: "/next", Summary: "jump to the next unread buffer", Where: TUI, Args: args(0, 0)},
	{Name: "/share", Usage: "[path]", Summary: "review a file upload", Where: GUI, Args: args(0, -1)},
	{Name: "/paste", Usage: "[text or file path]", Summary: "review text before sending it: as lines, one draft line, an upload or an encrypted PrivateBin paste", Where: Both, Args: args(0, -1)},
	{Name: "/upload", Usage: "[path]", Summary: "upload a file after review (default files.nixsec.se)", Where: TUI, Args: args(0, -1)},
	{Name: "/cancel", Summary: "stop pending sends and uploads", Where: TUI, Args: args(0, 0)},
	{Name: "/list", Usage: "[search]", Summary: "browse channels", Where: GUI, Args: args(0, -1)},
	{Name: "/buffer", Summary: "manage visible, hidden and ordered buffers", Where: GUI, Args: args(0, 0)},
	{Name: "/hide", Summary: "hide this buffer", Where: GUI, Args: args(0, 0)},
	{Name: "/close", Summary: "close this buffer (on Server, the network; on an Injected network in the desktop client, only its sidebar entry)", Where: Both, Args: args(0, 0)},
	{Name: "/go", Usage: "[number|name]", Summary: "jump to a buffer by number or name, or back to the last one", Where: Both, Args: args(0, -1)},
	{Name: "/numbers", Usage: "[on|off]", Summary: "show or hide buffer numbers in the buffer list", Where: Both, Args: args(0, 1)},
	{Name: "/move", Usage: "N", Summary: "move this buffer to position N", Where: Both, Args: args(1, 1)},
	{Name: "/ignore", Usage: "[nick or mask]", Summary: "ignore a nickname or mask", Where: Both, Args: args(0, -1)},
	{Name: "/unignore", Usage: "[nick or mask]", Summary: "stop ignoring a nickname or mask", Where: Both, Args: args(0, -1)},
	{Name: "/events", Usage: "[on|off]", Summary: "show or hide join/part/quit lines, or toggle with no argument", Where: Both, Args: args(0, 1)},
	{Name: "/mentionwin", Usage: "[on|off]", Summary: "show or hide the Mentions window (not shown when a highmon buffer exists)", Where: TUI, Args: args(0, 1)},
	{Name: "/script", Usage: "[list|available|upgrade|install|update|load|unload|reload|enable|disable|autoload|unautoload|revoke|view|edit|events|settings] [name]", Summary: "manage Lua scripts, edit source and inspect events in Classic and desktop", Where: Both, Args: args(0, 2)},
	{Name: "/debug", Usage: "[on|off|state]", Summary: "trace unread/mention handling to a local file for troubleshooting", Where: Both, Args: args(0, 1)},
	{Name: "/catchup", Usage: "[filter]", Summary: "browse unread buffers and mentions or choose channels", Where: Both, Args: args(0, 1)},
	{Name: "/saved", Summary: "open saved lines", Where: Both, Args: args(0, 0)},
	{Name: "/find", Usage: "[words]", Summary: "find text in the current buffer", Where: Both, Args: args(0, -1)},
	{Name: "/status", Summary: "customize the Classic status bar", Where: TUI, Args: args(0, 0)},
	{Name: "/search", Usage: "[from:nick] [in:#channel] [net:network] words", Summary: "search the saved chat history across your networks", Where: Both, Args: args(1, -1)},
	{Name: "/typing", Usage: "[show|send] [on|off]", Summary: "show who is typing, and choose whether others see when you are (sending is off by default)", Where: Both, Args: args(0, 2)},
	{Name: "/notify", Usage: "[off|desktop|terminal|bell|test]", Summary: "alert on mentions and private messages: a desktop notification, a terminal notification (works over SSH) or the bell", Where: Both, Args: args(0, 1)},
	{Name: "/mute", Usage: "[on|off]", Summary: "keep this buffer quiet: no alerts or unread count, mentions still show", Where: Both, Args: args(0, 1)},
	{Name: "/hideevents", Usage: "[on|off]", Summary: "hide join/part/quit lines in this buffer only", Where: Both, Args: args(0, 1)},
	{Name: "/quiet", Summary: "limit membership events to recent speakers or turn the filter off", Where: GUI, Args: args(0, 0)},
	{Name: "/cap", Usage: "[offered]", Summary: "list negotiated IRCv3 capabilities (offered: what the server advertised)", Where: Both, Args: args(0, 1)},
	{Name: "/history", Summary: "load older messages", Where: Both, Args: args(0, 0)},
	{Name: "/networks", Summary: "manage WeeChat, Injected or soju networks or refresh bouncer networks", Where: Both, Args: args(0, 0)},
	{Name: "/layout", Summary: "open the Classic buffer layout manager", Where: TUI, Args: args(0, 0)},
	{Name: "/split", Usage: "[horizontal|vertical] [buffer]", Summary: "show another buffer in a resizable split", Where: TUI, Args: args(0, 2)},
	{Name: "/focus", Usage: "[mentions]", Summary: "focus the other split buffer or global Mentions", Where: TUI, Args: args(0, 1)},
	{Name: "/unsplit", Summary: "close the secondary buffer pane", Where: TUI, Args: args(0, 0)},
	{Name: "/connect", Usage: "[profile name]", Summary: "connect to a saved profile, or open Connections (Ctrl+N) without a name", Where: Both, Args: args(0, -1)},
	{Name: "/disconnect", Usage: "[server name]", Summary: "disconnect this network, or a saved server by name", Where: Both, Args: args(0, -1)},
	{Name: "/server", Usage: "[list|add NAME ADDRESS|edit NAME|remove NAME|cert NAME|unpin NAME] [-type=soju|znc|weechat|injected] [-nick=NICK] [-join=#a,#b] [-account=NAME] [-password]", Summary: "add, edit or remove saved servers, and pin a certificate", Where: Both},
	{Name: "/netstatus", Summary: "inspect latency, IRCv3 capabilities, connection events, reports and recovery controls", Where: Both, Args: args(0, 0)},
	{Name: "/reconnect", Summary: "reconnect this network", Where: Both, Args: args(0, 0)},
	{Name: "/settings", Usage: "[appearance|chat|layout|notifications|keys|connections|sharing|history|relay|access|web|weechat|classic]", Summary: "open settings, or jump straight to a section", Where: Both, Args: args(0, 1)},
	{Name: "/save", Summary: "save profiles, layout, theme, and other configuration", Where: Both, Args: args(0, 0)},
	{Name: "/theme", Summary: "shortcut for /settings appearance", Where: Both, Args: args(0, 0)},
	{Name: "/config", Usage: "[path]", Summary: "open config.toml in your editor, or print its path", Where: GUI, Args: args(0, 1)},
	{Name: "/keybinds", Summary: "shortcut for /settings keys", Where: Both, Args: args(0, 0)},
	{Name: "/width", Usage: "[buffers|nicks N]", Summary: "resize a sidebar (10-60 columns), or open layout settings with no arguments", Where: TUI, Args: args(0, 2)},
	{Name: "/op", Usage: "nickname", Summary: "give channel operator status", Where: Both},
	{Name: "/deop", Usage: "nickname", Summary: "remove channel operator status", Where: Both},
	{Name: "/voice", Usage: "nickname", Summary: "give voice", Where: Both},
	{Name: "/devoice", Usage: "nickname", Summary: "remove voice", Where: Both},
	{Name: "/kick", Usage: "nickname [reason]", Summary: "remove a channel member", Where: Both},
	{Name: "/masks", Usage: "", Summary: "manage channel bans and exceptions", Where: Both, Args: args(0, 0)},
	{Name: "/ban", Usage: "mask", Summary: "add a channel ban", Where: Both},
	{Name: "/unban", Usage: "mask", Summary: "remove a channel ban", Where: Both},
	{Name: "/ctcp", Usage: "nickname VERSION|PING|TIME", Summary: "query a client", Where: Both},
	{Name: "/quit", Summary: "quit Irkki", Where: TUI, Args: args(0, 0)},
}

func flag(terminal bool) uint8 {
	if terminal {
		return TUI
	}
	return GUI
}

// For returns the specs a frontend handles locally.
func For(terminal bool) []Spec {
	want := flag(terminal)
	out := []Spec{}
	for _, s := range Registry {
		if s.Where&want != 0 {
			out = append(out, s)
		}
	}
	return out
}

// Names returns primary names and aliases for a frontend, for completion.
func Names(terminal bool) []string {
	out := []string{}
	for _, s := range For(terminal) {
		out = append(out, s.Name)
		out = append(out, s.Aliases...)
	}
	return out
}

// Lookup finds a spec by name or alias (case-insensitive), in either frontend.
func Lookup(name string) (Spec, bool) {
	name = strings.ToLower(name)
	for _, s := range Registry {
		if s.Name == name {
			return s, true
		}
		for _, a := range s.Aliases {
			if a == name {
				return s, true
			}
		}
	}
	return Spec{}, false
}

// Help renders the command list for a frontend, one command per line.
func Help(terminal bool) string {
	var b strings.Builder
	for _, s := range For(terminal) {
		b.WriteString(s.Name)
		if s.Usage != "" {
			b.WriteString(" " + s.Usage)
		}
		b.WriteString(": " + s.Summary + "\n")
	}
	b.WriteString("//text: send a message beginning with /\n")
	return b.String()
}

// Line renders the command list on one line, for status bars.
func Line(terminal bool) string {
	parts := []string{}
	for _, s := range For(terminal) {
		part := s.Name
		if s.Usage != "" {
			part += " " + s.Usage
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " · ")
}

// Invocation is a parsed input line.
type Invocation struct {
	Raw     string
	Name    string   // lowercase with leading slash; empty for chat text
	Rest    string   // text after the name, trimmed
	Fields  []string // Rest split on whitespace
	Literal bool     // "//text": chat beginning with a slash
}

// Parse splits an input line. Chat text and "//text" have an empty Name.
func Parse(text string) Invocation {
	inv := Invocation{Raw: text}
	if strings.HasPrefix(text, "//") {
		inv.Literal = true
		return inv
	}
	if !strings.HasPrefix(text, "/") {
		return inv
	}
	name, rest, _ := strings.Cut(text, " ")
	inv.Name = strings.ToLower(name)
	inv.Rest = strings.TrimSpace(rest)
	inv.Fields = strings.Fields(inv.Rest)
	return inv
}

// Normalized rewrites the command name to lowercase, preserving arguments.
func (i Invocation) Normalized() string {
	if i.Name == "" {
		return i.Raw
	}
	if i.Rest == "" {
		return i.Name
	}
	return i.Name + " " + i.Rest
}

// Check validates argument count against the registry.
func (s Spec) Check(inv Invocation) error {
	if s.Args == nil {
		return nil
	}
	n := len(inv.Fields)
	if n < s.Args.Min || (s.Args.Max >= 0 && n > s.Args.Max) {
		return errors.New(strings.TrimSpace("Usage: " + s.Name + " " + s.Usage))
	}
	return nil
}

func where(w uint8) string {
	switch w {
	case GUI:
		return "Desktop"
	case TUI:
		return "Terminal"
	}
	return "Both"
}

// Markdown renders the README command table, from the table header through
// the final row.
func Markdown() string {
	var b strings.Builder
	b.WriteString("| Command | Action | Available in |\n| --- | --- | --- |\n")
	for _, s := range allCommands {
		cmd := s.Name
		if s.Usage != "" {
			cmd += " " + s.Usage
		}
		b.WriteString("| `" + strings.ReplaceAll(cmd, "|", "\\|") + "` | " + s.Summary + " | " + where(s.Where) + " |\n")
	}
	b.WriteString("| `//text` | Send text beginning with `/` | Both |\n")
	return b.String()
}

// Groups orders the help sections; Group assigns every command to one.
var Groups = []string{"Chat", "Channels", "Buffers", "Network", "Sharing", "Settings", "Moderation"}

var groupOf = map[string]string{
	"/msg": "Chat", "/me": "Chat", "/version": "Chat", "/query": "Chat", "/nick": "Chat", "/whois": "Chat", "/userinfo": "Chat", "/nickmenu": "Chat", "/ctcp": "Chat", "/ignore": "Chat", "/unignore": "Chat", "/mentions": "Chat", "/help": "Chat",
	"/join": "Channels", "/part": "Channels", "/topic": "Channels", "/list": "Channels", "/history": "Channels", "/quiet": "Channels", "/events": "Channels", "/typing": "Channels", "/catchup": "Channels", "/saved": "Channels", "/find": "Channels", "/status": "Settings", "/search": "Channels", "/notify": "Settings", "/mute": "Channels", "/hideevents": "Channels", "/mentionwin": "Channels", "/debug": "Settings", "/script": "Settings", "/clear": "Channels",
	"/next": "Buffers", "/go": "Buffers", "/numbers": "Buffers", "/buffer": "Buffers", "/hide": "Buffers", "/close": "Buffers", "/move": "Buffers", "/layout": "Buffers", "/split": "Buffers", "/focus": "Buffers", "/unsplit": "Buffers",
	"/connect": "Network", "/server": "Network", "/web": "Network", "/relay": "Network", "/remote": "Network", "/vault": "Network", "/upgrade": "Network", "/disconnect": "Network", "/netstatus": "Network", "/reconnect": "Network", "/networks": "Network", "/cap": "Network", "/quit": "Network",
	"/share": "Sharing", "/paste": "Sharing", "/upload": "Sharing", "/cancel": "Sharing",
	"/settings": "Settings", "/save": "Settings", "/theme": "Settings", "/keybinds": "Settings", "/config": "Settings", "/width": "Settings",
	"/masks": "Moderation", "/op": "Moderation", "/deop": "Moderation", "/voice": "Moderation", "/devoice": "Moderation", "/kick": "Moderation", "/ban": "Moderation", "/unban": "Moderation",
}

// Group returns the help section of a command.
func (s Spec) Group() string {
	if g, ok := groupOf[s.Name]; ok {
		return g
	}
	return "Other"
}
