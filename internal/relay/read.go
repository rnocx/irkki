package relay

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// ReadThrough checks the last line the UI actually displayed. A 204 response
// to /api/input only indicates that WeeChat queued the command. Do not retry
// the command here, since it could clear newer messages.
func ReadThrough(s Session, id ID, at time.Time, entry string) error {
	if err := ReadAt(s, id, at); err != nil {
		return err
	}
	c, ok := s.(*Client)
	if !ok || c.serverInfo().API < 0x0600 || !strings.HasPrefix(entry, "relay:") {
		return nil
	}
	line, err := strconv.ParseInt(entry[strings.LastIndexByte(entry, ':')+1:], 10, 64)
	if err != nil || line < 0 {
		return nil
	}
	for _, delay := range []time.Duration{20, 60, 180} {
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()
		case <-time.After(delay * time.Millisecond):
		}
		r, err := c.Request("GET /api/buffers/"+id.String()+"?lines=0&nicks=false", nil)
		if err != nil {
			return err
		}
		if confirmedRead(r, id, ID(line)) {
			c.verified.Store(time.Now().Unix())
			return nil
		}
	}
	c.failed.Add(1)
	return errors.New("WeeChat did not confirm the read marker")
}

func confirmedRead(r Response, id, line ID) bool {
	var b Buffer
	if r.Type != "buffer" || json.Unmarshal(r.Body, &b) != nil || b.ID != id {
		return false
	}
	return b.Type == "free" || b.LastRead >= line || b.LastRead < 0 && b.FirstUnread != nil && !*b.FirstUnread
}
