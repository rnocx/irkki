// Package injected implements the experimental Injected cloud session protocol.
// Wire behavior follows WeeChatRS's native adapter; no browser runtime is used.
package injected

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type packet struct {
	kind, name, data string
	id               uint64
	value            json.RawMessage
	heartbeat        int64
}

func decode(text string) (packet, error) {
	p := packet{}
	switch {
	case strings.HasPrefix(text, "0"):
		var open struct {
			Interval int64 `json:"pingInterval"`
			Timeout  int64 `json:"pingTimeout"`
		}
		if json.Unmarshal([]byte(text[1:]), &open) != nil || open.Interval < 1 || open.Timeout < 1 {
			return p, fmt.Errorf("invalid Injected heartbeat handshake")
		}
		p.kind = "open"
		p.heartbeat = min(300000, max(1000, min(300000, open.Interval)+min(300000, open.Timeout)))
	case strings.HasPrefix(text, "2"):
		p.kind = "ping"
		p.data = text[1:]
	case text == "1" || strings.HasPrefix(text, "41"):
		p.kind = "closed"
	case strings.HasPrefix(text, "44"):
		p.kind = "rejected"
	case text == "40" || strings.HasPrefix(text, "40{"):
		p.kind = "connected"
	case strings.HasPrefix(text, "42") || strings.HasPrefix(text, "43"):
		body := text[2:]
		begin := strings.IndexByte(body, '[')
		if begin < 0 {
			return p, fmt.Errorf("invalid Injected event packet")
		}
		prefix := body[:begin]
		for _, r := range prefix {
			if r < '0' || r > '9' {
				if text[1] == '3' {
					return p, fmt.Errorf("invalid acknowledgement ID")
				}
				return p, nil
			}
		}
		if prefix != "" {
			var e error
			p.id, e = strconv.ParseUint(prefix, 10, 64)
			if e != nil {
				return p, fmt.Errorf("invalid acknowledgement")
			}
		}
		var values []json.RawMessage
		if json.Unmarshal([]byte(body[begin:]), &values) != nil || len(values) == 0 {
			return p, fmt.Errorf("invalid Injected JSON packet")
		}
		if text[1] == '3' {
			p.kind = "ack"
			p.value = values[0]
		} else {
			p.kind = "event"
			if json.Unmarshal(values[0], &p.name) != nil {
				return p, fmt.Errorf("invalid event name")
			}
			if len(values) > 1 {
				p.value = values[1]
			}
		}
	}
	return p, nil
}
func event(name string, value any, id uint64, noArg bool) string {
	values := []any{name}
	if !noArg {
		values = append(values, value)
	}
	body, _ := json.Marshal(values)
	ack := ""
	if id != 0 {
		ack = strconv.FormatUint(id, 10)
	}
	return "42" + ack + string(body)
}
