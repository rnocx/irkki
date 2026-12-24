// Package scripthost holds the parts of the scripting integration that do not
// depend on a frontend: turning chat lines into script events, applying a
// script's verdict, parsing /script, and the text of the approval prompt. The
// terminal and desktop frontends both use it, so a script behaves the same in
// either.
package scripthost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/script"
)

// ReplayWindow is how old a line may be and still count as live. Bouncers
// replay backlog as ordinary messages; scripts must not answer those.
const ReplayWindow = time.Minute

// Clean removes escape sequences and control characters from text a script or
// a script file supplied, so it can be shown safely.
func Clean(s string) string {
	var b strings.Builder
	escape := false
	for _, r := range s {
		if escape {
			if r >= '@' && r <= '~' && r != '[' {
				escape = false
			}
			continue
		}
		if r == 27 {
			escape = true
			continue
		}
		if r >= 32 && r != 127 {
			b.WriteRune(r)
		} else if r == '\t' {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// FilterIRC offers a live chat line to the message handlers and reports
// whether the line must be dropped. nc is the network the line arrived on; with
// no network or no handlers the line passes through untouched. It runs on the
// reader goroutine. Your own echoes are shown to scripts but can be neither
// hidden nor rewritten, because the pending-send bookkeeping matches them by
// text. The message passed in is never modified.
func FilterIRC(mgr *script.Manager, nc *script.NetContext, m irc.Message) (irc.Message, bool) {
	if mgr == nil || nc == nil || len(m.Params) < 2 || m.Params[0] == "" || !mgr.Wants("message") {
		return m, false
	}
	body := m.Params[1]
	action := strings.HasPrefix(body, "\x01ACTION ")
	if strings.HasPrefix(body, "\x01") && !action {
		return m, false
	}
	at := m.Time(time.Now())
	if time.Since(at) > ReplayWindow {
		return m, false
	}
	text := body
	if action {
		text = strings.TrimSuffix(strings.TrimPrefix(body, "\x01ACTION "), "\x01")
	}
	nick := m.Nick()
	self := strings.EqualFold(nick, nc.Nick)
	buffer := m.Params[0]
	if strings.EqualFold(buffer, nc.Nick) {
		buffer = nick
	}
	if m.Command == "NOTICE" && !strings.Contains(m.Prefix, "!") {
		buffer = "Server"
	}
	highlight := false
	if !self {
		highlight = buffer == nick || core.ContainsWord(text, nc.Nick)
		for _, w := range nc.Words {
			highlight = highlight || core.ContainsWord(text, strings.TrimSpace(w))
		}
	}
	v := mgr.Message(script.MessageEvent{Network: nc.Name, Buffer: buffer, Nick: nick,
		Text: text, Action: action, Self: self, Highlight: highlight, Time: at})
	if self {
		return m, false
	}
	if v.Hide || (v.Changed && v.Text == "") {
		return m, true
	}
	if v.Changed {
		m.Params = append([]string(nil), m.Params...)
		if action {
			m.Params[1] = "\x01ACTION " + v.Text + "\x01"
		} else {
			m.Params[1] = v.Text
		}
	}
	return m, false
}

// RelayResolver finds the network and buffer name for a relay buffer id. It
// must be safe to call from the reader goroutine.
type RelayResolver func(relay.ID) (nc *script.NetContext, buffer string, ok bool)

// FilterRelay offers a live chat line from a WeeChat relay or Injected session
// to the message handlers. Like FilterIRC it runs on the reader goroutine.
// Colours are dropped from what scripts see; a rewrite replaces the message
// with plain text. Your own lines (self_msg) are shown to scripts but can't be
// hidden or rewritten.
func FilterRelay(mgr *script.Manager, resolve RelayResolver, r relay.Response) (relay.Response, bool) {
	if mgr == nil || resolve == nil || r.Type != "line" || r.Event != "buffer_line_added" || !mgr.Wants("message") {
		return r, false
	}
	nc, name, ok := resolve(r.BufferID)
	if !ok || nc == nil {
		return r, false
	}
	var line relay.Line
	if json.Unmarshal(r.Body, &line) != nil || !line.Displayed {
		return r, false
	}
	at, err := time.Parse(time.RFC3339Nano, line.Date)
	if err != nil || time.Since(at) > ReplayWindow {
		return r, false
	}
	var nick string
	self, action, kind := false, false, false
	event := false
	for _, tag := range line.Tags {
		switch {
		case strings.HasPrefix(tag, "nick_"):
			nick = strings.TrimPrefix(tag, "nick_")
		case tag == "self_msg":
			self = true
		case tag == "irc_action":
			action, kind = true, true
		case tag == "irc_privmsg" || tag == "irc_notice":
			kind = true
		case strings.HasPrefix(tag, "irc_"):
			event = true
		}
	}
	prefix := strings.TrimSpace(appearance.Plain(line.Prefix))
	if prefix == "--" || prefix == "-->" || prefix == "<--" {
		return r, false
	}
	if prefix == "*" {
		action = true
	}
	if nick == "" || (event && !kind) {
		return r, false
	}
	text := appearance.Plain(line.Message)
	if action {
		text = strings.TrimPrefix(text, nick+" ")
	}
	self = self || strings.EqualFold(nick, nc.Nick)
	highlight := !self && (line.Highlight || core.ContainsWord(text, nc.Nick))
	v := mgr.Message(script.MessageEvent{Network: nc.Name, Buffer: name, Nick: nick,
		Text: text, Action: action, Self: self, Highlight: highlight, Time: at})
	if self {
		return r, false
	}
	if v.Hide || (v.Changed && v.Text == "") {
		return r, true
	}
	if v.Changed {
		if action {
			line.Message = nick + " " + v.Text
		} else {
			line.Message = v.Text
		}
		if body, err := json.Marshal(line); err == nil {
			r.Body = body
		}
	}
	return r, false
}

// WantsInput reports whether text is a plain chat line the input handlers
// should see. Slash commands (other than an escaped //text) and multi-line text
// are never offered.
func WantsInput(mgr *script.Manager, text string) bool {
	if mgr == nil || strings.TrimSpace(text) == "" || strings.ContainsAny(text, "\r\n") ||
		(strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "//")) {
		return false
	}
	return mgr.Wants("input")
}

// InputResult turns the handlers' verdict into the line to send. A rewrite must
// not turn chat into a command, so a result that starts with a single slash is
// sent as literal text.
func InputResult(v script.Verdict) (string, bool) {
	out := v.Text
	if v.Hide || strings.TrimSpace(out) == "" {
		return "", false
	}
	if strings.HasPrefix(out, "/") && !strings.HasPrefix(out, "//") {
		out = "/" + out
	}
	return out, true
}

// Row is what a frontend shows for one script.
type Row = struct {
	Name, Version, Description string
	Permissions                []string
	Loaded, Enabled, NeedsOK   bool
	Failed                     bool
	Err                        string
	Source                     string // "Local" or "Online"
	Latest                     string // a newer published version, if any
	Remote                     bool   // published, not installed
}

// Rows lists every script on disk.
func Rows(mgr *script.Manager) []Row {
	if mgr == nil {
		return nil
	}
	list := mgr.List()
	out := make([]Row, len(list))
	for i, s := range list {
		out[i] = Row{s.Name, s.Version, s.Description, s.Permissions, s.Loaded, s.Enabled, s.NeedsOK, s.Failed, s.Err, s.Source, s.Latest, s.Remote}
	}
	return out
}

// Flags is a WeeChat style status column: i installed, a autoloads, r running,
// N a newer version is published. Absent flags are blanks.
func Flags(r Row) string {
	f := []byte("    ")
	if !r.Remote {
		f[0] = 'i'
	}
	if r.Enabled {
		f[1] = 'a'
	}
	if r.Loaded {
		f[2] = 'r'
	}
	if r.Latest != "" {
		f[3] = 'N'
	}
	return string(f)
}

// State is the one-word state of a script.
func State(s Row) string {
	switch {
	case s.Remote:
		return "not installed"
	case s.Failed:
		return "stopped"
	case s.Err != "":
		return "error"
	case s.NeedsOK && !s.Loaded:
		return "needs ok"
	case s.Loaded:
		return "loaded"
	}
	return "off"
}

// Usage is shown for a malformed /script line.
const Usage = "Usage: /script [list] | load|unload|enable|disable|autoload|unautoload|revoke|view name | reload [name] | available | install|update name "

// Command is a parsed /script line.
type Command struct {
	Open       bool   // show the scripts list; Verb "available" also refreshes the online list
	Verb, Name string // an operation to run
	Bad        bool   // show Usage
}

// ParseCommand reads a /script line. ok is false when text is some other command.
func ParseCommand(text string) (c Command, ok bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "/script") {
		return c, false
	}
	if len(fields) == 1 {
		return Command{Open: true}, true
	}
	verb, name := strings.ToLower(fields[1]), ""
	if len(fields) > 2 {
		name = fields[2]
	}
	if len(fields) > 3 || (verb != "list" && verb != "reload" && verb != "available" && verb != "upgrade" && name == "") || ((verb == "list" || verb == "available" || verb == "upgrade") && name != "") {
		return Command{Bad: true}, true
	}
	if verb == "list" {
		return Command{Open: true}, true
	}
	if verb == "available" {
		return Command{Open: true, Verb: "available"}, true
	}
	switch verb {
	case "load", "unload", "enable", "disable", "autoload", "unautoload", "revoke", "reload", "available", "upgrade", "install", "update", "view":
		return Command{Verb: verb, Name: name}, true
	}
	return Command{Bad: true}, true
}

// Run performs one script operation. It can take up to a second while a
// script's top level runs, and install, update and available go to the
// network, so call it off the UI goroutine. The text, when not empty, is what
// to tell the user instead of a plain "done".
func Run(mgr *script.Manager, verb, name string) (string, error) {
	switch verb {
	case "load":
		return "", mgr.Load(name)
	case "unload":
		return "", mgr.Unload(name)
	case "enable":
		return "", mgr.Enable(name)
	case "disable":
		return "", mgr.Disable(name)
	case "autoload":
		return "", mgr.Autoload(name)
	case "unautoload":
		return "", mgr.Unautoload(name)
	case "revoke":
		return "", mgr.Revoke(name)
	case "reload":
		if name == "" {
			if errs := mgr.ReloadAll(); len(errs) > 0 {
				return "", errs[0]
			}
			return "", nil
		}
		return "", mgr.Reload(name)
	case "upgrade":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		return mgr.Upgrade(ctx)
	case "install", "update":
		return mgr.Install(context.Background(), name, verb == "update")
	case "available":
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		n, err := mgr.RefreshOnline(ctx)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d official scripts online", n), nil
	}
	return "", fmt.Errorf("unknown script operation %s", verb)
}

// Help is the "Scripts" section of /help. Script commands are listed apart
// from the static registry, which only describes built-in commands.
func Help(mgr *script.Manager) string {
	if mgr == nil {
		return ""
	}
	cmds := mgr.Commands()
	if len(cmds) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Scripts\n")
	for _, c := range cmds {
		b.WriteString("  " + c.Name)
		if c.Usage != "" {
			b.WriteString(" " + c.Usage)
		}
		if c.Summary != "" {
			b.WriteString(": " + c.Summary)
		}
		b.WriteString(" (" + c.Script + ")\n")
	}
	b.WriteString("\n")
	return b.String()
}

// CommandDetail answers /help /name for a script command.
func CommandDetail(mgr *script.Manager, name string) (string, bool) {
	if mgr == nil {
		return "", false
	}
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	c, ok := mgr.Command(strings.ToLower(name))
	if !ok {
		return "", false
	}
	text := c.Name
	if c.Usage != "" {
		text += " " + c.Usage
	}
	if c.Summary != "" {
		text += ": " + c.Summary
	}
	return text + " (script " + c.Script + ")", true
}

// CommandNames lists the commands loaded scripts registered.
func CommandNames(mgr *script.Manager) []string {
	if mgr == nil {
		return nil
	}
	var out []string
	for _, c := range mgr.Commands() {
		out = append(out, c.Name)
	}
	return out
}

// ApprovalText is what the approval prompt shows. It lists everything the
// header asks for, and flags hosts that name the user's own machine or network.
func ApprovalText(h script.Header) string {
	var b strings.Builder
	b.WriteString(Clean(h.Name))
	if h.Version != "" {
		b.WriteString(" " + Clean(h.Version))
	}
	if h.Author != "" {
		b.WriteString(" by " + Clean(h.Author))
	}
	b.WriteString("\n")
	if h.Description != "" {
		b.WriteString(Clean(h.Description) + "\n")
	}
	b.WriteString("\nThis script asks for:\n")
	for _, p := range h.Permissions {
		switch p {
		case script.PermMedia:
			b.WriteString("  media: read title, artist, album and playback state from local media sessions\n")
		case script.PermSysinfo:
			b.WriteString("  sysinfo: read OS, CPU, GPUs, total RAM and system uptime (no hostname, username or IP addresses)\n")
		case script.PermLog:
			b.WriteString("  log: write files under logs/" + h.Name + "/\n")
		case script.PermEncryption:
			b.WriteString("  encryption: start and stop OTR, trust fingerprints, and allow plaintext when OTR is turned off\n")
		case script.PermControl:
			b.WriteString("  control: switch the buffer you are looking at, change your ignore list, join and leave channels, open conversations and set your away message\n")
		case script.PermNet:
			b.WriteString("  net: send web requests to only these hosts:\n")
			for _, host := range h.Hosts {
				b.WriteString("    " + Clean(host))
				if script.IsLocalHost(host) {
					b.WriteString("   (your own machine or local network)")
				}
				b.WriteString("\n")
			}
		}
	}
	b.WriteString("\nScripts can always read your messages and send as you.")
	return b.String()
}

// MembershipFields builds the event fields for a JOIN, PART, QUIT, TOPIC, KICK
// or channel MODE line. ok is false for any other line, and for a user mode.
func MembershipFields(network string, m irc.Message) (event string, fields map[string]any, ok bool) {
	if len(m.Params) == 0 && m.Command != "QUIT" {
		return "", nil, false
	}
	f := map[string]any{"network": network, "nick": m.Nick(), "buffer": "", "reason": ""}
	switch m.Command {
	case "TOPIC":
		f["buffer"], f["text"] = m.Params[0], ""
		if len(m.Params) > 1 {
			f["text"] = m.Params[1]
		}
		delete(f, "reason")
		return "topic", f, true
	case "KICK":
		if len(m.Params) < 2 {
			return "", nil, false
		}
		f["buffer"], f["target"] = m.Params[0], m.Params[1]
		if len(m.Params) > 2 {
			f["reason"] = m.Params[2]
		}
		return "kick", f, true
	case "MODE":
		if len(m.Params) < 2 || m.Params[0] == "" || !strings.ContainsRune("#&+!", rune(m.Params[0][0])) {
			return "", nil, false
		}
		f["buffer"], f["modes"], f["args"] = m.Params[0], m.Params[1], strings.Join(m.Params[2:], " ")
		delete(f, "reason")
		return "mode", f, true
	case "JOIN":
		f["buffer"] = m.Params[0]
		return "join", f, true
	case "PART":
		f["buffer"] = m.Params[0]
		if len(m.Params) > 1 {
			f["reason"] = m.Params[1]
		}
		return "part", f, true
	case "QUIT":
		if len(m.Params) > 0 {
			f["reason"] = m.Params[0]
		}
		return "quit", f, true
	}
	return "", nil, false
}

// Code is a script's source ready to put on screen: split into lines, with tabs
// expanded and every control or escape sequence removed, so a script cannot
// draw on or reconfigure the terminal by being read.
type Code struct {
	Name, Version string
	Where         string // a file path, or a note for an online script
	Note          string // what is not shown, if anything
	Lines         []string
	Online        bool
	Raw           string // the text as it is, for copying
}

const (
	codeTab      = 4
	codeLineMax  = 2000
	codeLinesMax = 6000
)

// View reads the code of a script. It can go to the network for a script that
// is only published, so call it off the UI goroutine.
func View(mgr *script.Manager, name string) (Code, error) {
	if mgr == nil {
		return Code{}, errors.New("scripting is unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	src, err := mgr.Source(ctx, name)
	if err != nil {
		return Code{}, err
	}
	c := Code{Name: src.Name, Version: src.Version, Online: src.Online, Raw: src.Text}
	if src.Online {
		c.Where = "official list, not installed"
	} else {
		c.Where = src.Path
	}
	var notes []string
	if src.Folder {
		notes = append(notes, "a folder script: only init.lua is shown")
	}
	if src.Truncated {
		notes = append(notes, "cut at the size a script may have")
	}
	c.Lines = CodeLines(src.Text)
	if len(c.Lines) > codeLinesMax {
		c.Lines = c.Lines[:codeLinesMax]
		notes = append(notes, fmt.Sprintf("only the first %d lines are shown", codeLinesMax))
	}
	c.Note = strings.Join(notes, " · ")
	return c, nil
}

// CodeLines splits text into display lines. Tabs become spaces. Other control
// characters and escape sequences are dropped, and a very long line is cut.
func CodeLines(text string) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	text = strings.ReplaceAll(text, "\t", strings.Repeat(" ", codeTab))
	text = strings.TrimSuffix(text, "\n")
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = visible(Clean(l))
	}
	return lines
}

// visible makes characters that change how text reads, without showing
// anything, show up as <U+XXXX>: right-to-left overrides and zero-width
// characters can make code look like it does something else. C1 controls are
// dropped, and a very long line is cut.
func visible(l string) string {
	var b strings.Builder
	n := 0
	for _, r := range l {
		if n >= codeLineMax {
			b.WriteString("…")
			break
		}
		n++
		switch {
		case r >= 0x80 && r <= 0x9f:
			n--
		case r == 0x200b || r == 0x200c || r == 0x200d || r == 0x200e || r == 0x200f || r == 0x2028 || r == 0x2029 ||
			(r >= 0x202a && r <= 0x202e) || (r >= 0x2060 && r <= 0x2064) || (r >= 0x2066 && r <= 0x2069) || r == 0xfeff || r == 0x00ad:
			fmt.Fprintf(&b, "<U+%04X>", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
