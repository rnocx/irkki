package relay

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// OptionRow keeps the original value for conflict detection until Apply succeeds.
type OptionRow struct {
	Option
	Draft    string
	ReadOnly bool
}

func (r OptionRow) Pending() bool { return r.Draft != r.Text() }

func (r OptionRow) DefaultText() string {
	if r.Nullable && r.Default == nil {
		return "null"
	}
	if r.Default == nil {
		return "—"
	}
	return (Option{Value: r.Default}).Text()
}

func (r OptionRow) HasDefault() bool { return r.Nullable || r.Default != nil }

func (r OptionRow) Modified() bool {
	return r.HasDefault() && r.Text() != r.DefaultText()
}

func (r OptionRow) Matches(filter string, modified bool) bool {
	if modified && !r.Modified() && !r.Pending() {
		return false
	}
	if filter == "" {
		return true
	}
	name := strings.ToLower(r.Name)
	for part := range strings.SplitSeq(strings.ToLower(strings.TrimSpace(filter)), "*") {
		_, tail, ok := strings.Cut(name, part)
		if !ok {
			return false
		}
		name = tail
	}
	return true
}

func (r OptionRow) Detail() string {
	text := r.Description
	if text == "" {
		text = r.Name
	}
	if len(r.Choices) > 0 {
		text += " (" + strings.Join(r.Choices, ", ") + ")"
	}
	if r.Min != nil && r.Max != nil {
		text += fmt.Sprintf(" (%d–%d)", *r.Min, *r.Max)
	}
	return text
}

// The normal editor limits suggestions to 512. The /set completion contains
// every registered config option, including dynamically created script options.
func optionNames(s Session, id ID) ([]string, error) {
	req := optionCompletion(id, "/set ")
	r, err := s.Request(req.Request, req.Body)
	if err != nil {
		return nil, err
	}
	var data struct{ List []string }
	if err = json.Unmarshal(r.Body, &data); err != nil {
		return nil, err
	}
	names := slices.DeleteFunc(data.List, func(name string) bool {
		return strings.Count(name, ".") < 2 || strings.IndexFunc(name, unicode.IsControl) >= 0
	})
	slices.Sort(names)
	return slices.Compact(names), nil
}

func optionCompletion(id ID, line string) request {
	return request{Request: "POST /api/completion", Body: map[string]any{
		"buffer_id": id, "command": line, "position": utf8.RuneCountInString(line),
	}}
}

// Never request credential values just to display a list. Keep the names
// searchable, and keep the grouped editor and sync subscription independent.
func sensitiveOption(name string) bool {
	lower := strings.ToLower(name)
	if lower == "irc.look.nicks_hide_password" || lower == "relay.network.password_hash_algo" {
		return false
	}
	for _, key := range []string{
		"password", "passwd", "passphrase", "secret", "token", "api_key", "apikey",
		"private_key", "sasl_key", "sasl_response",
	} {
		if strings.Contains(lower, key) {
			return true
		}
	}
	return strings.HasPrefix(lower, "sec.") || strings.HasSuffix(lower, ".pass")
}

func optionRequest(s Session, id ID, name string) request {
	if OptionsAvailable(s) {
		return request{Request: "GET /api/options/" + url.PathEscape(name)}
	}
	return optionCompletion(id, "/set "+name+" ")
}

func decodeTableOption(name string, r Response, native bool) (Option, error) {
	var o Option
	if r.Code >= 400 {
		return Option{}, fmt.Errorf("option unavailable")
	}
	if native {
		if json.Unmarshal(r.Body, &o) != nil || o.Name != name {
			return Option{}, fmt.Errorf("option unavailable")
		}
		o.Nullable = o.Value == nil || o.Default == nil
		return o, nil
	}
	// Previous APIs put the current value first. Other choices are not defaults.
	var data struct{ List []string }
	if json.Unmarshal(r.Body, &data) != nil || len(data.List) == 0 {
		return Option{}, fmt.Errorf("option unavailable")
	}
	value := data.List[0]
	o = Option{Name: name, Value: value, Type: "string"}
	switch {
	case len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"':
		o.Value = value[1 : len(value)-1]
	case value == "on" || value == "off":
		o.Type = "boolean"
		o.Value = value == "on"
	case value == "null":
		o.Type = "inherited"
	default:
		if _, err := strconv.Atoi(value); err == nil {
			o.Type = "integer"
		}
	}
	return o, nil
}

func readTableOption(s Session, id ID, name string) (Option, error) {
	if !safeOptionName(name) || sensitiveOption(name) {
		return Option{}, fmt.Errorf("unsupported option")
	}
	req := optionRequest(s, id, name)
	r, err := s.Request(req.Request, req.Body)
	if err != nil {
		return Option{}, err
	}
	return decodeTableOption(name, r, OptionsAvailable(s))
}

func safeOptionName(name string) bool {
	return strings.Count(name, ".") >= 2 && !strings.HasPrefix(name, "-") &&
		!strings.ContainsAny(name, "*;$\\\"") &&
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) < 0
}

type OptionTable []OptionRow

func LoadOptionTable(s Session, id ID) (OptionTable, string) {
	names, err := optionNames(s, id)
	if err != nil || len(names) == 0 {
		return nil, "Cannot list WeeChat options. Try /wc fset."
	}
	rows := make(OptionTable, len(names))
	var offset, unavailable int
	// Leave half the client's request slots available for normal chat traffic.
	for batch := range slices.Chunk(names, 32) {
		requests := make([]request, 0, len(batch))
		indexes := make([]int, 0, len(batch))
		for _, name := range batch {
			if sensitiveOption(name) {
				o := Option{Name: name, Type: "private", Value: "••••", Description: "Credential value hidden."}
				rows[offset] = OptionRow{Option: o, Draft: o.Text(), ReadOnly: true}
			} else {
				requests = append(requests, optionRequest(s, id, name))
				indexes = append(indexes, offset)
				rows[offset].Name = name
			}
			offset++
		}
		if len(requests) == 0 {
			continue
		}
		replies := make([]Response, len(requests))
		if c, ok := s.(*Client); ok && c.serverInfo().API >= 0x0300 {
			if _, err := c.collectFrame(requests, replies); err != nil {
				return nil, "Unable to load WeeChat options: " + err.Error()
			}
		} else {
			for j, req := range requests {
				replies[j], _ = s.Request(req.Request, req.Body)
			}
		}
		for j, i := range indexes {
			name := rows[i].Name
			o, err := decodeTableOption(name, replies[j], OptionsAvailable(s))
			if err != nil {
				unavailable++
				o = Option{Name: name, Type: "unknown", Value: "—", Description: "Value unavailable."}
				rows[i] = OptionRow{Option: o, Draft: o.Text(), ReadOnly: true}
				continue
			}
			rows[i] = OptionRow{Option: o, Draft: o.Text(), ReadOnly: !safeOptionName(name)}
		}
	}
	if unavailable > 0 {
		return rows, fmt.Sprintf("%d options unavailable", unavailable)
	}
	return rows, ""
}

func (rows OptionTable) Pending() int {
	var n int
	for _, r := range rows {
		if r.Pending() {
			n++
		}
	}
	return n
}

// Apply works on a snapshot. Keep verified edits on partial failure so retrying
// cannot replay them. The caller owns the returned rows on the UI thread.
func (rows OptionTable) Apply(s Session, id ID) (OptionTable, error) {
	result := slices.Clone(rows)
	for i, r := range result {
		if !r.Pending() {
			continue
		}
		if r.ReadOnly || !safeOptionName(r.Name) || sensitiveOption(r.Name) {
			return result, fmt.Errorf("unsupported option")
		}
		current, err := writeOption(s, id, r.Option, r.Draft)
		if err != nil {
			return result, fmt.Errorf("%s: %w", r.Name, err)
		}
		result[i] = OptionRow{Option: current, Draft: current.Text()}
	}
	return result, nil
}
