package injected

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Keep presentation metadata separate from the topic used by /topic and scripts.
func (b *buffer) channelInfo(fields map[string]json.RawMessage) {
	local := b.wire.Local
	if topic, ok := topicText(fields["topic"]); ok || string(fields["topic"]) == "null" {
		if topic != b.wire.Title || topic == "" {
			delete(local, "topic_by")
			delete(local, "topic_at")
		}
		b.wire.Title = topic
	}
	if raw, ok := fields["topicSetBy"]; ok && b.wire.Title != "" {
		local["topic_by"] = scalar(raw)
	}
	if raw, ok := fields["topicSetAt"]; ok && b.wire.Title != "" {
		local["topic_at"] = strconv.FormatInt(millis(raw), 10)
	}
	if raw, ok := fields["modes"]; ok {
		// Modes can be followed by arguments, including a channel key.
		var flags string
		var list []string
		if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
			flags = list[0]
		} else {
			flags = scalar(raw)
		}
		flags, _, _ = strings.Cut(flags, " ")
		local["channel_modes"] = flags
	}
}

func ChannelDetails(local map[string]string) string {
	parts := []string{}
	if modes := local["channel_modes"]; modes != "" {
		parts = append(parts, modes)
	}
	if by := local["topic_by"]; by != "" {
		parts = append(parts, "Topic by "+by)
	}
	if ms, _ := strconv.ParseInt(local["topic_at"], 10, 64); ms > 0 {
		parts = append(parts, time.UnixMilli(ms).Format("2 Jan 15:04"))
	}
	return strings.Join(parts, " · ")
}

// Called while the buffer map is locked, after our own join, part or kick.
func (c *Client) reportChannelCount(server string) {
	count := 0
	for _, b := range c.buffers {
		if b.server == server && b.wire.Local["type"] == "channel" {
			count++
		}
	}
	c.queue(wireResponse("network-state", 0, NetworkUpdate{ID: server, ChannelCount: &count}, ""))
}

func (b *buffer) changeModes(delta string) {
	modes := strings.TrimPrefix(b.wire.Local["channel_modes"], "+")
	add := true
	delta, _, _ = strings.Cut(delta, " ")
	for _, m := range delta {
		switch m {
		case '+':
			add = true
		case '-':
			add = false
		default:
			if !strings.ContainsRune("imnpstklrcCTNRMSz", m) {
				continue
			}
			if !add {
				modes = strings.ReplaceAll(modes, string(m), "")
			} else if !strings.ContainsRune(modes, m) {
				modes += string(m)
			}
		}
	}
	if modes != "" {
		modes = "+" + modes
	}
	b.wire.Local["channel_modes"] = modes
}
