package injected

// Decoding for values whose JSON type the API documentation does not pin down.
// Unknown fields are ignored, and one field of an unexpected type must never
// cost the whole response.

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// scalar returns a JSON string or number as text.
func scalar(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		_ = json.Unmarshal(raw, &s)
		return s
	}
	if raw[0] == '-' || raw[0] >= '0' && raw[0] <= '9' {
		return string(raw)
	}
	return ""
}

// millis reads a timestamp: epoch milliseconds as a number or numeric string,
// or an ISO 8601 string. It returns 0 when there is none.
func millis(raw json.RawMessage) int64 {
	s := scalar(raw)
	if s == "" {
		return 0
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(n)
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UnixMilli()
	}
	return 0
}

// isTimeString reports whether a timestamp was sent as an ISO 8601 string.
func isTimeString(raw json.RawMessage) bool {
	_, err := time.Parse(time.RFC3339Nano, scalar(raw))
	return err == nil
}

func integer(raw json.RawMessage) int {
	n, _ := strconv.Atoi(scalar(raw))
	return n
}

// text returns a string, or a list of strings joined together.
func text(raw json.RawMessage) string {
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return strings.Join(list, "")
	}
	return scalar(raw)
}

type namedEntry struct {
	fields map[string]json.RawMessage
	name   string
}

// namedList reads a list of channels given as names, as objects carrying a
// name, or as an object keyed by name. ok is false when the value is missing or
// in a shape we don't know, so callers never mistake that for "no channels".
func namedList(raw json.RawMessage) (entries []namedEntry, ok bool) {
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err == nil {
		if list == nil {
			return nil, false
		}
		for _, item := range list {
			var entry namedEntry
			var object map[string]json.RawMessage
			if json.Unmarshal(item, &object) == nil && object != nil {
				entry.fields = object
				entry.name = scalar(object["name"])
				if entry.name == "" {
					entry.name = scalar(object["channel"])
				}
			} else {
				entry.name = scalar(item)
			}
			if entry.name == "" {
				return nil, false
			}
			entries = append(entries, entry)
		}
		return entries, true
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return nil, false
	}
	for name := range object {
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(object[name], &fields)
		entries = append(entries, namedEntry{name: name, fields: fields})
	}
	return entries, true
}

// topicText accepts a topic as a string or as an object holding one.
func topicText(raw json.RawMessage) (string, bool) {
	var s *string
	if json.Unmarshal(raw, &s) == nil && s != nil {
		return *s, true
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return "", false
	}
	return scalar(object["topic"]), true
}

// lookupName finds a key in a map keyed by channel name, whatever its casing.
func lookupName(m map[string]json.RawMessage, name string) json.RawMessage {
	if raw, ok := m[name]; ok {
		return raw
	}
	want := fold(name)
	for key, raw := range m {
		if fold(key) == want {
			return raw
		}
	}
	return nil
}

type member struct {
	nick, prefix string
	modes        *string // nil when the server sent none
}

// memberList reads users as objects or as bare nicks.
func memberList(raw json.RawMessage) ([]member, bool) {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil || list == nil {
		return nil, false
	}
	members := make([]member, 0, len(list))
	for _, item := range list {
		var object map[string]json.RawMessage
		var m member
		if json.Unmarshal(item, &object) == nil && object != nil {
			m.nick, m.prefix = scalar(object["nick"]), scalar(object["prefix"])
			if modes, ok := object["modes"]; ok && string(modes) != "null" {
				joined := text(modes)
				m.modes = &joined
			}
		} else {
			m.nick = scalar(item)
		}
		if m.nick != "" {
			members = append(members, m)
		}
	}
	return members, true
}

// stringList reads a list of names given as strings or as objects.
func stringList(raw json.RawMessage) []string {
	entries, ok := namedList(raw)
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	if !ok {
		return nil
	}
	list = make([]string, 0, len(entries))
	for _, entry := range entries {
		list = append(list, entry.name)
	}
	return list
}

// UnmarshalJSON decodes field by field, so an unexpected type in one of them
// cannot make the whole network list, and with it sign-in, fail.
func (n *Network) UnmarshalJSON(data []byte) error {
	var f map[string]json.RawMessage
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	*n = Network{}
	get := func(key string, into any) {
		if raw, ok := f[key]; ok {
			_ = json.Unmarshal(raw, into)
		}
	}
	n.ID = scalar(f["id"])
	n.Port = integer(f["port"])
	n.PerformCommandCount = integer(f["performCommandCount"])
	get("hasPassword", &n.HasPassword)
	get("hasSaslPassword", &n.HasSASLPassword)
	get("name", &n.Name)
	get("host", &n.Host)
	get("ssl", &n.SSL)
	get("acceptInvalidCert", &n.AcceptInvalidCert)
	get("nickname", &n.Nickname)
	get("username", &n.Username)
	get("realname", &n.Realname)
	get("password", &n.Password)
	get("saslUsername", &n.SASLUsername)
	get("saslPassword", &n.SASLPassword)
	get("bouncer", &n.Bouncer)
	get("keepNick", &n.KeepNick)
	get("autoConnect", &n.AutoConnect)
	get("performCommands", &n.PerformCommands)
	get("services", &n.Services)
	get("state", &n.State)
	n.AutoJoinChannels = stringList(f["autoJoinChannels"])
	var flood map[string]json.RawMessage
	get("floodProtection", &flood)
	_ = json.Unmarshal(flood["enabled"], &n.FloodProtection.Enabled)
	n.FloodProtection.BurstCount = integer(flood["burstCount"])
	n.FloodProtection.BurstInterval = integer(flood["burstInterval"])
	return nil
}

// UnmarshalJSON tolerates modes sent as a list and numbers sent as strings.
func (s *NetworkState) UnmarshalJSON(data []byte) error {
	var f map[string]json.RawMessage
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	*s = NetworkState{Status: scalar(f["status"]), Nickname: scalar(f["nickname"]), Modes: text(f["modes"]), ChannelCount: integer(f["channelCount"]), LastError: scalar(f["lastError"])}
	_ = json.Unmarshal(f["isOper"], &s.IsOper)
	return nil
}
