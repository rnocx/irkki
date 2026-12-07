package appearance

import (
	"strconv"
	"strings"
)

type Style struct {
	Bold, Italic, Underline, Strike, Reverse bool
	FG, BG                                   string
}
type Span struct {
	Text  string
	Style Style
}

func Parse(Text string) []Span {
	var spans []Span
	style := Style{}
	var out strings.Builder
	flush := func() {
		if out.Len() > 0 {
			spans = append(spans, Span{out.String(), style})
			out.Reset()
		}
	}
	for i := 0; i < len(Text); {
		c := Text[i]
		switch c {
		case 2, 3, 4, 15, 17, 22, 29, 30, 31, 27:
			flush()
			i++
			switch c {
			case 2:
				style.Bold = !style.Bold
			case 15:
				style = Style{}
			case 17: // The application is already monospace.
			case 22:
				style.Reverse = !style.Reverse
			case 29:
				style.Italic = !style.Italic
			case 30:
				style.Strike = !style.Strike
			case 31:
				style.Underline = !style.Underline
			case 3, 4:
				read := func(start int) (string, int) {
					if c == 4 {
						if start+6 <= len(Text) {
							if _, err := strconv.ParseUint(Text[start:start+6], 16, 24); err == nil {
								return "#" + Text[start:start+6], start + 6
							}
						}
						return "", start
					}
					end := start
					for end < len(Text) && end < start+2 && Text[end] >= '0' && Text[end] <= '9' {
						end++
					}
					if end == start {
						return "", start
					}
					return "i" + Text[start:end], end
				}
				FG, end := read(i)
				if end == i {
					style.FG = ""
					style.BG = ""
				} else {
					style.FG = FG
					i = end
					if i < len(Text) && Text[i] == ',' {
						if BG, end := read(i + 1); end > i+1 {
							style.BG = BG
							i = end
						}
					}
				}
			case 27:
				if i < len(Text) && Text[i] == ']' {
					i++
					for i < len(Text) {
						if Text[i] == 7 {
							i++
							break
						}
						if Text[i] == 27 && i+1 < len(Text) && Text[i+1] == '\\' {
							i += 2
							break
						}
						i++
					}
					continue
				}
				if i < len(Text) && Text[i] == '[' {
					end := i + 1
					for end < len(Text) && end-i < 128 && ((Text[end] >= '0' && Text[end] <= '9') || Text[end] == ';') {
						end++
					}
					if end < len(Text) && Text[end] == 'm' {
						ApplySGR(&style, Text[i+1:end])
						i = end + 1
					} else {
						for end < len(Text) && end-i < 128 && Text[end] >= 0x20 && Text[end] <= 0x3f {
							end++
						}
						if end < len(Text) && Text[end] >= 0x40 && Text[end] <= 0x7e {
							end++
						}
						i = end
					}
				}
			}
		default:
			if c < 32 && c != '\n' && c != '\t' {
				i++
				continue
			}
			out.WriteByte(c)
			i++
		}
	}
	flush()
	return spans
}
func ApplySGR(s *Style, raw string) {
	if raw == "" {
		raw = "0"
	}
	parts := strings.Split(raw, ";")
	nums := make([]int, len(parts))
	for i, p := range parts {
		nums[i], _ = strconv.Atoi(p)
	}
	for i := 0; i < len(nums); i++ {
		n := nums[i]
		switch {
		case n == 0:
			*s = Style{}
		case n == 1:
			s.Bold = true
		case n == 3:
			s.Italic = true
		case n == 4:
			s.Underline = true
		case n == 7:
			s.Reverse = true
		case n == 9:
			s.Strike = true
		case n == 22:
			s.Bold = false
		case n == 23:
			s.Italic = false
		case n == 24:
			s.Underline = false
		case n == 27:
			s.Reverse = false
		case n == 29:
			s.Strike = false
		case n == 39:
			s.FG = ""
		case n == 49:
			s.BG = ""
		case n >= 30 && n <= 37:
			s.FG = "a" + strconv.Itoa(n-30)
		case n >= 40 && n <= 47:
			s.BG = "a" + strconv.Itoa(n-40)
		case n >= 90 && n <= 97:
			s.FG = "a" + strconv.Itoa(n-90+8)
		case n >= 100 && n <= 107:
			s.BG = "a" + strconv.Itoa(n-100+8)
		case n == 38 || n == 48:
			value := ""
			if i+2 < len(nums) && nums[i+1] == 5 {
				value = "a" + strconv.Itoa(max(0, min(255, nums[i+2])))
				i += 2
			} else if i+4 < len(nums) && nums[i+1] == 2 {
				value = "#"
				for _, v := range nums[i+2 : i+5] {
					value += strconv.FormatInt(int64(256+max(0, min(255, v))), 16)[1:]
				}
				i += 4
			}
			if value != "" {
				if n == 38 {
					s.FG = value
				} else {
					s.BG = value
				}
			}
		}
	}
}
func Plain(Text string) string {
	if !strings.ContainsAny(Text, "\x02\x03\x04\x0f\x11\x16\x1b\x1d\x1e\x1f") {
		return Text
	}
	var b strings.Builder
	for _, span := range Parse(Text) {
		b.WriteString(span.Text)
	}
	return b.String()
}

var extendedIRC = strings.Fields("470000 472100 474700 324700 004700 00472c 004747 002747 000047 2e0047 470047 47002a 740000 743a00 747400 517400 007400 007449 007474 004074 000074 4b0074 740074 740045 b50000 b56300 b5b500 7db500 00b500 00b571 00b5b5 0063b5 0000b5 7500b5 b500b5 b5006b ff0000 ff8c00 ffff00 b2ff00 00ff00 00ffa0 00ffff 008cff 0000ff a500ff ff00ff ff0098 ff5959 ffb459 ffff71 cfff60 6fff6f 65ffc9 6dffff 59b4ff 5959ff c459ff ff66ff ff59bc ff9c9c ffd39c ffff9c e2ff9c 9cff9c 9cffdb 9cffff 9cd3ff 9c9cff dc9cff ff9cff ff94d3 000000 131313 282828 363636 4d4d4d 656565 818181 9f9f9f bcbcbc e2e2e2 ffffff")
