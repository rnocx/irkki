package relay

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// RemoteAction is shared by the desktop and terminal forms. Arguments are
// validated independently of either UI. No arguments enter composer history.
type RemoteAction struct {
	Group, Label string
	command      string
	Fields       []string
}

var endpoint = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*/[0-9]{1,5}$`)
var modeFlags = regexp.MustCompile(`^[+-][imnpst]+$`)

func RemoteActions(b Buffer) []RemoteAction {
	var actions []RemoteAction
	group := "Channel"
	add := func(label, cmd string, fields ...string) {
		actions = append(actions, RemoteAction{group, label, cmd, fields})
	}
	if ch := b.Local["channel"]; b.Local["type"] == "channel" && ch != "" && strings.ContainsRune("#&+!", rune(ch[0])) && !strings.ContainsAny(ch, " \r\n\x00;$%") {
		add("Show modes", "/mode")
		add("Change modes", "/mode %s", "Modes (+imnpst or -imnpst)")
		add("Set topic", "/topic "+ch+" %s", "Topic")
		add("Clear topic", "/topic "+ch+" -delete")
		add("Set channel key", "/mode +k %s", "Key")
		add("Remove channel key", "/mode -k %s", "Current key")
		add("Set user limit", "/mode +l %s", "Limit")
		add("Remove user limit", "/mode -l")
		if server := b.Local["server"]; serverName.MatchString(server) {
			add("Ignore in this channel", "/ignore add %s "+server+" "+ch, "Mask")
		}
	}
	group = "Buffer"
	add("Move", "/buffer move %s", "Number")
	add("Merge into another buffer", "/buffer merge %s", "Number")
	add("Unmerge", "/buffer unmerge")
	add("Hide", "/buffer hide")
	add("Unhide", "/buffer unhide")
	add("Change display name", "/buffer set short_name %s", "Display name")
	for _, level := range []string{"all", "message", "highlight", "none", "reset"} {
		add("Notify · "+level, "/buffer notify "+level)
	}
	group = "Networks"
	add("Add TLS server", "/server add %s %s -tls", "Server", "Host/port")
	add("Change server address", "/set irc.server.%s.addresses %s", "Server", "Host/port")
	add("Change nicknames", "/set irc.server.%s.nicks %s", "Server", "Nicknames")
	add("Enable autoconnect", "/set irc.server.%s.autoconnect on", "Server")
	add("Disable autoconnect", "/set irc.server.%s.autoconnect off", "Server")
	add("Remove server", "/server del %s", "Server")
	add("Set away on all servers", "/away -all %s", "Reason")
	add("Return on all servers", "/away -all")
	if b.Local["server"] != "" {
		add("Set away on this server", "/away %s", "Reason")
		add("Return on this server", "/away")
	}
	group = "Ignores and filters"
	add("List ignores", "/ignore list")
	add("Ignore on all servers", "/ignore add %s", "Mask")
	add("Ignore on one server", "/ignore add %s %s", "Mask", "Server")
	add("Remove ignore", "/ignore del %s", "Number")
	add("List filters", "/filter list")
	add("Add filter", "/filter add %s %s %s %s", "Name", "Buffers", "Tags", "Regex")
	add("Rename filter", "/filter rename %s %s", "Name", "New name")
	add("Enable filter", "/filter enable %s", "Name")
	add("Disable filter", "/filter disable %s", "Name")
	add("Remove filter", "/filter del %s", "Name")
	group = "Highlights and aliases"
	add("Replace highlight words", "/set weechat.look.highlight \"%s\"", "Comma-separated words")
	add("List aliases", "/alias list")
	add("Add alias", "/alias add %s %s", "Name", "Command")
	add("Remove alias", "/alias del %s", "Name")
	group = "Scripts"
	add("List loaded scripts", "/script list")
	add("Load installed script", "/script load %s", "Script")
	add("Unload script", "/script unload %s", "Script")
	add("Reload script", "/script reload %s", "Script")
	add("Browse script options in FSet", "/fset plugins.var.%s.%s.*", "Language", "Script")
	return actions
}

func (a RemoteAction) Command(values []string) (string, error) {
	if a.command == "" || len(values) != len(a.Fields) {
		return "", errors.New("invalid WeeChat action")
	}
	args := make([]any, len(values))
	for i, v := range values {
		key := a.Fields[i]
		if v == "" || len(v) > 1024 || strings.ContainsFunc(v, unicode.IsControl) || strings.ContainsAny(v, ";$") {
			return "", fmt.Errorf("invalid %s", key)
		}
		switch key {
		case "Name", "New name", "Script", "Language", "Server":
			if !serverName.MatchString(v) {
				return "", fmt.Errorf("invalid %s", key)
			}
		case "Nicknames":
			for _, nick := range strings.Split(v, ",") {
				if !serverName.MatchString(nick) {
					return "", errors.New("enter comma-separated nicknames")
				}
			}
		case "Host/port":
			_, port, _ := strings.Cut(v, "/")
			n, _ := strconv.Atoi(port)
			if !endpoint.MatchString(v) || n < 1 || n > 65535 {
				return "", errors.New("enter a hostname and port such as irc.example.org/6697")
			}
		case "Number", "Limit":
			n, err := strconv.ParseUint(v, 10, 31)
			if err != nil || n == 0 {
				return "", errors.New("enter a positive number")
			}
		case "Modes (+imnpst or -imnpst)":
			if !modeFlags.MatchString(v) {
				return "", errors.New("enter a sign and flags such as +it or -m")
			}
		case "Comma-separated words":
			if strings.ContainsAny(v, "\"\\") {
				return "", errors.New("enter literal highlight words")
			}
		case "Command":
			if !strings.HasPrefix(v, "/") {
				return "", errors.New("enter a slash command")
			}
		case "Topic", "Reason", "Display name":
			if strings.HasPrefix(strings.TrimSpace(v), "-") || strings.TrimSpace(v) == "" {
				return "", errors.New("enter text without a leading dash")
			}
		case "Regex":
		default:
			if strings.ContainsFunc(v, unicode.IsSpace) || strings.HasPrefix(v, "-") {
				return "", fmt.Errorf("invalid %s", key)
			}
		}
		args[i] = v
	}
	return fmt.Sprintf(a.command, args...), nil
}

func (a RemoteAction) Secret(i int) bool { return a.Fields[i] == "Key" || a.Fields[i] == "Current key" }

func ActionGroups(actions []RemoteAction) []string {
	var groups []string
	for _, action := range actions {
		if len(groups) == 0 || groups[len(groups)-1] != action.Group {
			groups = append(groups, action.Group)
		}
	}
	return groups
}

// BufferSummary omits mode parameters (which can include the channel key)
// and the away message. It is safe to use in compact menu headings.
func BufferSummary(b Buffer) string {
	var fields []string
	if b.Number > 0 {
		fields = append(fields, "#"+strconv.Itoa(b.Number))
	}
	if b.Hidden {
		fields = append(fields, "hidden")
	}
	if b.Local["away"] != "" {
		fields = append(fields, "away")
	}
	if b.Local["type"] == "channel" {
		flags, _, _ := strings.Cut(strings.TrimSpace(b.Modes), " ")
		if strings.HasPrefix(flags, "+") && strings.IndexFunc(flags[1:], func(r rune) bool { return !unicode.IsLetter(r) }) < 0 {
			fields = append(fields, flags)
		}
	}
	switch b.Notify {
	case "highlight", "message", "none", "all":
		fields = append(fields, "notify "+b.Notify)
	}
	if len(fields) == 0 {
		return ""
	}
	return " · " + strings.Join(fields, " · ")
}

// ExecuteAction checks observable buffer changes after WeeChat's delayed
// command dispatch. Each mutation is submitted exactly once.
func ExecuteAction(s Session, id ID, cmd string) (bool, error) {
	if err := s.Input(id, cmd); err != nil {
		return false, err
	}
	var matches func(Buffer) bool
	switch {
	case cmd == "/buffer hide":
		matches = func(b Buffer) bool { return b.Hidden }
	case cmd == "/buffer unhide":
		matches = func(b Buffer) bool { return !b.Hidden }
	case strings.HasPrefix(cmd, "/buffer set short_name "):
		matches = func(b Buffer) bool { return b.ShortName == strings.TrimPrefix(cmd, "/buffer set short_name ") }
	case strings.HasPrefix(cmd, "/buffer notify ") && cmd != "/buffer notify reset":
		matches = func(b Buffer) bool { return b.Notify == strings.TrimPrefix(cmd, "/buffer notify ") }
	case strings.HasPrefix(cmd, "/buffer move "), strings.HasPrefix(cmd, "/buffer merge "):
		parts := strings.Fields(cmd)
		matches = func(b Buffer) bool { return strconv.Itoa(b.Number) == parts[len(parts)-1] }
	default:
		return false, nil
	}
	for _, pause := range []time.Duration{20, 70, 200} {
		time.Sleep(pause * time.Millisecond)
		r, err := s.Request("GET /api/buffers/"+id.String()+"?lines=0&nicks=false", nil)
		if err != nil {
			return false, fmt.Errorf("sent but could not verify buffer change: %w", err)
		}
		var b Buffer
		if r.Type != "buffer" || json.Unmarshal(r.Body, &b) != nil || b.ID != id {
			return false, errors.New("buffer changed before verification")
		}
		// API 0.6 accepts /buffer notify but omits notify from buffer metadata.
		if strings.HasPrefix(cmd, "/buffer notify ") && b.Notify == "" {
			return false, nil
		}
		if matches(b) {
			return true, nil
		}
	}
	return false, errors.New("WeeChat did not confirm the requested buffer change")
}
