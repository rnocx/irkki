// Package termquery asks the terminal what colors it is using, with the
// standard OSC 10, 11 and 4 color queries. It has to run before the screen
// library takes over the terminal, because the replies arrive on stdin.
package termquery

import (
	"bytes"
	"image/color"
	"strconv"
	"strings"
	"time"
)

// Colors is what the terminal reported. A nil entry is a color it did not answer.
type Colors struct {
	Foreground, Background *color.NRGBA
	ANSI                   [16]*color.NRGBA
}

// Conn is the terminal as the query sees it. Read waits up to timeout and
// returns 0, nil when nothing arrived.
type Conn interface {
	Write(p []byte) (int, error)
	Read(p []byte, timeout time.Duration) (int, error)
}

const (
	bel = "\a"
	esc = "\x1b"
)

// queries asks for the background, the foreground and the 16 palette colors.
// The final primary device attributes request is answered by every terminal,
// including ones that ignore the color queries, so its reply marks the end.
func queries() []byte {
	var b bytes.Buffer
	b.WriteString(esc + "]11;?" + bel)
	b.WriteString(esc + "]10;?" + bel)
	for i := 0; i < 16; i++ {
		b.WriteString(esc + "]4;" + strconv.Itoa(i) + ";?" + bel)
	}
	b.WriteString(esc + "[c")
	return b.Bytes()
}

// Ask sends the queries and collects the replies until the terminal answers
// the device attributes request or timeout passes. ok is false when it said
// nothing about colors at all.
func Ask(c Conn, timeout time.Duration) (Colors, bool) {
	var got Colors
	if _, err := c.Write(queries()); err != nil {
		return got, false
	}
	var data []byte
	buf := make([]byte, 512)
	deadline := time.Now().Add(timeout)
	done := false
	for !done {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		n, err := c.Read(buf, left)
		if err != nil {
			break
		}
		data = append(data, buf[:n]...)
		done = hasDeviceAttributes(data)
	}
	// Whatever is still on its way would otherwise reach the screen library as
	// typed input.
	grace := 20 * time.Millisecond
	if !done {
		grace = 150 * time.Millisecond
	}
	for {
		n, err := c.Read(buf, grace)
		if err != nil || n == 0 {
			break
		}
		data = append(data, buf[:n]...)
	}
	got = Parse(data)
	return got, got.Foreground != nil || got.Background != nil || anyColor(got.ANSI)
}

func anyColor(list [16]*color.NRGBA) bool {
	for _, c := range list {
		if c != nil {
			return true
		}
	}
	return false
}

// hasDeviceAttributes reports whether the reply to ESC [ c (ESC [ ? ... c) is in data.
func hasDeviceAttributes(data []byte) bool {
	for i := 0; i+2 < len(data); i++ {
		if data[i] != 0x1b || data[i+1] != '[' || data[i+2] != '?' {
			continue
		}
		for _, b := range data[i+3:] {
			if b == 'c' {
				return true
			}
			if (b < '0' || b > '9') && b != ';' {
				break
			}
		}
	}
	return false
}

// Parse reads the color replies out of raw terminal output. Replies end with
// BEL or ESC \, and anything unrecognized is skipped.
func Parse(data []byte) Colors {
	var out Colors
	text := string(data)
	for {
		start := strings.Index(text, esc+"]")
		if start < 0 {
			return out
		}
		text = text[start+2:]
		end, width := -1, 0
		for i := 0; i < len(text); i++ {
			if text[i] == 0x07 {
				end, width = i, 1
				break
			}
			if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\' {
				end, width = i, 2
				break
			}
			if text[i] == 0x1b {
				break
			}
		}
		if end < 0 {
			continue
		}
		payload := text[:end]
		text = text[end+width:]
		fields := strings.Split(payload, ";")
		switch {
		case len(fields) == 2 && fields[0] == "10":
			out.Foreground = spec(fields[1])
		case len(fields) == 2 && fields[0] == "11":
			out.Background = spec(fields[1])
		case len(fields) == 3 && fields[0] == "4":
			if i, err := strconv.Atoi(fields[1]); err == nil && i >= 0 && i < 16 {
				out.ANSI[i] = spec(fields[2])
			}
		}
	}
}

// spec reads rgb:R/G/B, where each part is one to four hex digits, or #RRGGBB.
func spec(s string) *color.NRGBA {
	if hex, ok := strings.CutPrefix(s, "#"); ok && len(hex) == 6 {
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return nil
		}
		return &color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
	}
	rest, ok := strings.CutPrefix(s, "rgb:")
	if !ok {
		return nil
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 {
		return nil
	}
	var rgb [3]uint8
	for i, p := range parts {
		if len(p) < 1 || len(p) > 4 {
			return nil
		}
		v, err := strconv.ParseUint(p, 16, 16)
		if err != nil {
			return nil
		}
		max := uint64(1)<<(4*uint(len(p))) - 1
		rgb[i] = uint8((v*255 + max/2) / max)
	}
	return &color.NRGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}
}
