package relay

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ApplyNickEvent returns false when a fresh snapshot is needed.
func (g *Group) ApplyNickEvent(r Response) bool {
	var key struct {
		ID     *ID `json:"id"`
		Parent *ID `json:"parent_group_id"`
	}
	if json.Unmarshal(r.Body, &key) != nil || key.ID == nil || key.Parent == nil {
		return false
	}
	p := g.find(*key.Parent)
	if p == nil {
		return false
	}
	switch r.Event {
	case "nicklist_nick_added", "nicklist_nick_changed", "nicklist_nick_removing":
		var nick Nick
		if json.Unmarshal(r.Body, &nick) != nil {
			return false
		}
		i := slices.IndexFunc(p.Nicks, func(n Nick) bool { return n.ID == nick.ID })
		if r.Event == "nicklist_nick_removing" {
			if i < 0 {
				return false
			}
			p.Nicks = slices.Delete(p.Nicks, i, i+1)
		} else if nick.Name == "" {
			return false
		} else if i >= 0 {
			p.Nicks[i] = nick
		} else if r.Event == "nicklist_nick_added" {
			p.Nicks = append(p.Nicks, nick)
		} else {
			return false
		}
	case "nicklist_group_added", "nicklist_group_changed", "nicklist_group_removing":
		var child Group
		if json.Unmarshal(r.Body, &child) != nil {
			return false
		}
		i := slices.IndexFunc(p.Groups, func(n Group) bool { return n.ID == child.ID })
		if r.Event == "nicklist_group_removing" {
			if i < 0 {
				return false
			}
			p.Groups = slices.Delete(p.Groups, i, i+1)
		} else if i >= 0 {
			if child.Groups == nil {
				child.Groups = p.Groups[i].Groups
			}
			if child.Nicks == nil {
				child.Nicks = p.Groups[i].Nicks
			}
			p.Groups[i] = child
		} else if r.Event == "nicklist_group_added" {
			p.Groups = append(p.Groups, child)
		} else {
			return false
		}
	default:
		return false
	}
	return true
}
func (g *Group) find(id ID) *Group {
	if g.ID == id {
		return g
	}
	for i := range g.Groups {
		if p := g.Groups[i].find(id); p != nil {
			return p
		}
	}
	return nil
}

var serverName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

func ServerCommand(action, name string) (string, error) {
	if action == "list" && name == "" {
		return "/server list", nil
	}
	if !serverName.MatchString(name) || !slices.Contains([]string{"connect", "disconnect", "reconnect"}, action) {
		return "", errors.New("choose one WeeChat server name")
	}
	return "/" + action + " " + name, nil
}

// The grouped settings menu and background change notices use this limited set.
var OptionGroups = []struct {
	Title string
	Names []string
}{
	{"Hotlist and read markers", []string{"weechat.look.hotlist_names_merged_buffers", "weechat.look.hotlist_short_names", "weechat.look.hotlist_unique_numbers", "weechat.look.hotlist_update_on_buffer_switch", "weechat.look.read_marker_always_show", "weechat.look.read_marker_update_on_buffer_switch"}},
	{"Highlights", []string{"weechat.look.highlight", "weechat.look.highlight_tags", "weechat.look.highlight_regex", "weechat.look.highlight_prefix"}},
	{"Smart filters and ignores", []string{"irc.look.smart_filter", "irc.look.smart_filter_delay", "irc.look.smart_filter_join", "irc.look.smart_filter_nick", "irc.look.smart_filter_quit", "irc.look.smart_filter_account", "irc.look.smart_filter_chghost", "irc.look.smart_filter_setname", "irc.look.ignore_tag_messages"}},
	{"Buffers and timestamps", []string{"weechat.look.buffer_time_format", "weechat.look.day_change", "weechat.look.prefix_align_max", "weechat.look.buffer_auto_renumber", "irc.look.buffer_switch_autojoin", "irc.look.buffer_switch_join", "irc.look.part_closes_buffer"}},
	{"Channel and private messages", []string{"irc.look.display_extended_join", "irc.look.display_host_join", "irc.look.display_host_quit", "irc.look.display_old_topic", "irc.look.display_pv_away_once", "irc.look.display_pv_back", "irc.look.display_pv_nick_change", "irc.look.topic_strip_colors"}},
	{"Nicknames and completion", []string{"irc.look.color_nicks_in_names", "irc.look.color_nicks_in_nicklist", "irc.look.color_pv_nick_like_channel", "weechat.completion.nick_add_space", "weechat.completion.nick_case_sensitive", "weechat.completion.nick_first_only"}},
}

var ManagedOptions = func() []string {
	var names []string
	for _, group := range OptionGroups {
		names = append(names, group.Names...)
	}
	return names
}()

type Option struct {
	Name        string
	Type        string
	Default     any      `json:"default_value"`
	Nullable    bool     `json:"-"`
	Choices     []string `json:"string_values"`
	Value       any
	Description string
	Min, Max    *int
}

func (o Option) Text() string {
	if b, ok := o.Value.(bool); ok {
		if b {
			return "on"
		}
		return "off"
	}
	if o.Value == nil {
		if o.Nullable {
			return "null"
		}
		return ""
	}
	return fmt.Sprint(o.Value)
}
func (c *Client) OptionsAvailable() bool { return c.serverInfo().API >= 0x0700 }
func OptionsAvailable(s Session) bool {
	v, ok := s.(interface{ OptionsAvailable() bool })
	return ok && v.OptionsAvailable()
}
func FetchOption(s Session, name string) (Option, error) {
	var o Option
	if !slices.Contains(ManagedOptions, name) || !OptionsAvailable(s) {
		return o, errors.New("use /wc set on this WeeChat version")
	}
	r, err := s.Request("GET /api/options/"+name, nil)
	if err != nil {
		return o, err
	}
	if json.Unmarshal(r.Body, &o) != nil || o.Name != name || o.Value == nil {
		return Option{}, errors.New("option unavailable")
	}
	return o, nil
}
func SetOption(s Session, id ID, o Option, value string) error {
	if !OptionsAvailable(s) || !slices.Contains(ManagedOptions, o.Name) {
		return errors.New("unsupported WeeChat option")
	}
	_, err := writeOption(s, id, o, value)
	return err
}

func writeOption(s Session, id ID, o Option, value string) (Option, error) {
	arg := value
	_, boolean := o.Value.(bool)
	switch {
	case o.Nullable && value == "null":
	case boolean || o.Type == "boolean":
		if value != "on" && value != "off" {
			return Option{}, errors.New("enter on or off")
		}
	case o.Type == "integer" || o.Name == "irc.look.smart_filter_delay" || o.Name == "weechat.look.prefix_align_max":
		v, err := strconv.Atoi(value)
		negativeDelay := o.Min == nil && v < 0 && (o.Name == "irc.look.smart_filter_delay" || o.Name == "weechat.look.prefix_align_max")
		if err != nil || negativeDelay || o.Min != nil && v < *o.Min || o.Max != nil && v > *o.Max {
			return Option{}, errors.New("number outside WeeChat limits")
		}
		arg = strconv.Itoa(v)
		value = arg
	default:
		if len(o.Choices) > 0 && !slices.Contains(o.Choices, value) {
			return Option{}, errors.New("choose one of the listed values")
		}
		if strings.ContainsAny(value, "\r\n\x00\"\\$;") || strings.ContainsFunc(value, func(r rune) bool { return r < 32 }) {
			return Option{}, errors.New("enter literal text without commands, expressions or quotes")
		}
		arg = "\"" + value + "\""
	}
	current, err := readTableOption(s, id, o.Name)
	if err != nil {
		return Option{}, err
	}
	if current.Text() != o.Text() {
		return Option{}, errors.New("option changed in WeeChat, reopen it before saving")
	}
	if err = s.Input(id, "/set "+o.Name+" "+arg); err != nil {
		return Option{}, err
	}
	// API input is queued. Retry only the verification read, never the mutation.
	for _, delay := range []time.Duration{0, 15, 50, 150} {
		time.Sleep(delay * time.Millisecond)
		current, err = readTableOption(s, id, o.Name)
		if err != nil || current.Text() == value || current.Text() != o.Text() {
			break
		}
	}
	if err != nil {
		return Option{}, fmt.Errorf("sent but could not verify: %w", err)
	}
	if current.Text() != value {
		return Option{}, errors.New("WeeChat did not confirm the requested value")
	}
	return current, nil
}

// OptionNotice only exposes the same non-secret options as the editor.
func OptionNotice(r Response) string {
	var o Option
	if r.Type != "option" || json.Unmarshal(r.Body, &o) != nil || !slices.Contains(ManagedOptions, o.Name) {
		return ""
	}
	switch r.Event {
	case "option_changed":
		return "WeeChat updated " + o.Name
	case "option_removed":
		return "WeeChat removed " + o.Name
	}
	return ""
}

func ServerNames(buffers []Buffer) []string {
	var names []string
	for _, b := range buffers {
		if name := b.Local["server"]; name != "" && b.Local["type"] == "server" && serverName.MatchString(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func Capabilities(b Buffer, offered bool) string {
	if offered {
		return "WeeChat does not expose the advertised capability list."
	}
	if caps := b.Local["irc_caps"]; caps != "" {
		return "WeeChat IRCv3 capabilities: " + caps
	}
	return "No IRC capabilities reported for this WeeChat buffer."
}

const clockOption = "weechat.look.buffer_time_format"

// RequestClock feeds the initial value through the same stream as subsequent
// option changes. The UI never evaluates WeeChat expressions.
func RequestClock(s Session) {
	if c, ok := s.(*Client); ok && c.OptionsAvailable() {
		go func() { _ = c.send(request{Request: "GET /api/options/" + clockOption, ID: "clock"}) }()
	}
}
func ClockUpdate(r Response) (string, bool) {
	if r.Type != "option" || (r.RequestID != "clock" && r.Event != "option_changed" && r.Event != "option_removed") {
		return "", false
	}
	var o Option
	if json.Unmarshal(r.Body, &o) != nil || o.Name != clockOption {
		return "", false
	}
	switch o.Text() {
	case "%H:%M", "%R":
		return "15:04", true
	case "%H:%M:%S", "%T":
		return "15:04:05", true
	}
	return "", true
}
