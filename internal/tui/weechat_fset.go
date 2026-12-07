package tui

import (
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rivo/tview"
	"strings"
)

const (
	weeChatFSetBuffer = "fset.fset"
	fsetMarker        = "\u241ewrs\u241e"
	fsetSeparator     = "\u241e"
)

var fsetFields = []string{"__name", "__type_en", "__value", "__default_value", "__parent_value", "value_changed", "value_undef", "__min", "__max", "__string_values", "__description"}

type fsetOption struct {
	Name, Type, Value, Default, Parent, Min, Max, Description string
	EnumValues                                                []string
	Changed, Undefined                                        bool
}

type fsetSession struct {
	name, format, number string
	id                   relay.ID
	generation           int
	ready, leaving       bool
}

func fsetMachineFormat() string {
	values := make([]string, len(fsetFields))
	for i, field := range fsetFields {
		values[i] = "${" + field + "}"
	}
	return fsetMarker + strings.Join(values, fsetSeparator)
}

func isFSetBuffer(name string) bool {
	return strings.EqualFold(name, weeChatFSetBuffer) || strings.HasSuffix(strings.ToLower(name), "/"+weeChatFSetBuffer)
}

func parseFSetLine(text string) (fsetOption, bool) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "-- ") {
		text = strings.TrimSpace(strings.TrimPrefix(text, "-- "))
	}
	if strings.HasPrefix(text, "*") {
		text = strings.TrimSpace(strings.TrimPrefix(text, "*"))
	}
	if at := strings.Index(text, fsetMarker); at >= 0 {
		parts := strings.SplitN(text[at+len(fsetMarker):], fsetSeparator, len(fsetFields))
		if len(parts) == len(fsetFields) && parts[0] != "" {
			return fsetOption{
				Name: parts[0], Type: parts[1], Value: parts[2], Default: parts[3], Parent: parts[4],
				Changed: parts[5] == "1", Undefined: parts[6] == "1", Min: parts[7], Max: parts[8],
				EnumValues: splitFSetValues(parts[9]), Description: strings.TrimSpace(parts[10]),
			}, true
		}
	}
	// Fallback for WeeChat versions that do not accept the machine-readable
	// fset format: name, type, and the remaining text value.
	fields := strings.Fields(text)
	if len(fields) < 3 || !strings.Contains(fields[0], ".") {
		return fsetOption{}, false
	}
	switch fields[1] {
	case "boolean", "color", "enum", "integer", "string":
	default:
		return fsetOption{}, false
	}
	value := strings.TrimSpace(strings.TrimPrefix(text, fields[0]))
	value = strings.TrimSpace(strings.TrimPrefix(value, fields[1]))
	if strings.HasPrefix(value, "null -> ") {
		return fsetOption{Name: fields[0], Type: fields[1], Value: "null", Parent: strings.TrimSpace(strings.TrimPrefix(value, "null -> ")), Undefined: true}, true
	}
	return fsetOption{Name: fields[0], Type: fields[1], Value: strings.Trim(value, "\"")}, true
}

func splitFSetValues(raw string) []string {
	if raw == "" {
		return nil
	}
	return strings.Split(raw, ",")
}

func (o fsetOption) effectiveValue() string {
	if o.Undefined && o.Parent != "" {
		return o.Parent
	}
	return o.Value
}

func (o fsetOption) argument() string {
	value := o.effectiveValue()
	if o.Type == "string" {
		return fmt.Sprintf("%q", value)
	}
	return value
}

func fsetSettingCommand(o fsetOption, value string) string {
	if o.Type == "string" {
		value = fmt.Sprintf("%q", value)
	}
	return "/set " + o.Name + " " + value
}

func truncateFSet(text string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}

func (a *app) ensureFSet(n *network, name string) {
	if n.fset != nil || n.relay == nil {
		return
	}
	id, ok := n.remote[name]
	if !ok {
		return
	}
	n.fset = &fsetSession{name: name, id: id, generation: n.generation}
	client, generation := n.relay, n.generation
	go func() {
		format, _ := relay.Complete(client, id, "/set fset.format.option2 ", len("/set fset.format.option2 "))
		number, _ := relay.Complete(client, id, "/set fset.look.format_number ", len("/set fset.look.format_number "))
		savedFormat, savedNumber := "", ""
		if format != nil && len(format.Matches) > 0 {
			savedFormat = format.Matches[0]
		}
		if number != nil && len(number.Matches) > 0 {
			savedNumber = number.Matches[0]
		}
		if savedFormat == "" {
			savedFormat = ""
		}
		if err := client.Input(id, "/mute /set fset.format.option2 "+fmt.Sprintf("%q", fsetMachineFormat())); err != nil {
			a.post(func() {
				if n.generation == generation {
					a.message(err.Error())
				}
			})
			return
		}
		if err := client.Input(id, "/mute /set fset.look.format_number 2"); err != nil {
			a.post(func() {
				if n.generation == generation {
					a.message(err.Error())
				}
			})
			return
		}
		response, err := client.Fetch(id, 1000)
		a.post(func() {
			if n.generation != generation || n.fset == nil {
				return
			}
			n.fset.format, n.fset.number, n.fset.ready = savedFormat, savedNumber, true
			if n.fset.leaving {
				a.restoreFSet(n)
				return
			}
			if err == nil {
				b := n.state.Buffer(name)
				b.Entries, b.Lines = nil, nil
				a.relayEvent(n, response)
			}
			a.render()
		})
	}()
}

func (a *app) restoreFSet(n *network) {
	if n == nil || n.fset == nil || n.relay == nil {
		return
	}
	s := n.fset
	n.fset = nil
	if !s.ready {
		s.leaving = true
		n.fset = s
		return
	}
	format := "/mute /unset fset.format.option2"
	if s.format != "" {
		format = "/mute /set fset.format.option2 " + s.format
	}
	number := "/mute /set fset.look.format_number 1"
	if s.number != "" {
		number = "/mute /set fset.look.format_number " + s.number
	}
	_ = n.relay.Input(s.id, number)
	_ = n.relay.Input(s.id, format)
}

func (a *app) renderFSet(n *network, b *core.Buffer) {
	options := make([]fsetOption, 0, len(b.Entries))
	for _, entry := range b.Entries {
		if option, ok := parseFSetLine(entry.Text); ok {
			options = append(options, option)
		}
	}
	a.fsetRows = options
	header := "  option                               type     value                         default"
	if width := a.chatFrame.w - 2; width > 0 {
		header = truncateFSet(header, width)
	}
	lines := []string{header}
	if len(options) == 0 {
		lines = append(lines, "  Loading structured fset settings…")
	}
	for _, option := range options {
		value := option.effectiveValue()
		if option.Undefined && option.Parent != "" {
			value += " (inherits " + option.Parent + ")"
		}
		mark := " "
		if option.Changed {
			mark = "*"
		}
		line := fmt.Sprintf("%s %-36s %-8s %-28s %s", mark, truncateFSet(option.Name, 36), truncateFSet(option.Type, 8), truncateFSet(value, 28), option.Default)
		if width := a.chatFrame.w - 2; width > 0 {
			line = truncateFSet(line, width)
		}
		lines = append(lines, tview.Escape(line))
	}
	a.chat.SetTitle(" " + tview.Escape(clean(n.displayName()+" / "+b.Name+" · fset")) + " ")
	if a.chatSelection == nil {
		a.chat.SetText(strings.Join(lines, "\n"))
		a.chat.ScrollToEnd()
	}
	a.nicks.SetText("")
	a.rendered = a.selected
}
