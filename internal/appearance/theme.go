package appearance

import (
	"bufio"
	"embed"
	"fmt"
	"image/color"
	"sort"
	"strconv"
	"strings"
)

//go:embed themes/*
var themeFiles embed.FS

type Palette struct {
	Name                                      string
	Background, Foreground, Accent, Selection color.NRGBA
	ANSI                                      [16]color.NRGBA
}
type CustomTheme struct{ Name, Text string }

// DefaultPalette is the Irkki look: deep ink background, mint accent, and the
// same pink, green, amber, blue and violet used on the project website.
var DefaultPalette = Palette{
	Name:       "Irkki",
	Background: color.NRGBA{8, 13, 16, 255},
	Foreground: color.NRGBA{230, 240, 237, 255},
	Accent:     color.NRGBA{110, 231, 192, 255},
	Selection:  color.NRGBA{28, 64, 57, 255},
	ANSI: [16]color.NRGBA{
		{8, 13, 16, 255}, {255, 143, 177, 255}, {181, 228, 140, 255}, {255, 199, 122, 255},
		{138, 180, 255, 255}, {214, 164, 255, 255}, {125, 227, 224, 255}, {230, 240, 237, 255},
		{134, 160, 155, 255}, {255, 143, 177, 255}, {181, 228, 140, 255}, {255, 199, 122, 255},
		{138, 180, 255, 255}, {214, 164, 255, 255}, {110, 231, 192, 255}, {255, 255, 255, 255},
	},
}

func ParseHex(text string) (color.NRGBA, error) {
	s := strings.TrimPrefix(strings.TrimSpace(text), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.NRGBA{}, fmt.Errorf("invalid color %q", text)
	}
	n, err := strconv.ParseUint(s, 16, 24)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid color %q", text)
	}
	return color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, nil
}
func ParseTheme(name, text string) (Palette, error) {
	p := DefaultPalette
	p.Name = name
	found := false
	hasAccent, hasSelection := false, false
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "background", "foreground", "cursor-color", "selection-background":
			c, err := ParseHex(value)
			if err != nil {
				return p, err
			}
			found = true
			switch key {
			case "background":
				p.Background = c
			case "foreground":
				p.Foreground = c
			case "cursor-color":
				p.Accent = c
				hasAccent = true
			case "selection-background":
				p.Selection = c
				hasSelection = true
			}
		case "palette":
			index, hex, ok := strings.Cut(value, "=")
			if !ok {
				return p, fmt.Errorf("invalid Palette entry")
			}
			i, err := strconv.Atoi(strings.TrimSpace(index))
			if err != nil || i < 0 || i > 15 {
				return p, fmt.Errorf("Palette index must be 0–15")
			}
			c, err := ParseHex(hex)
			if err != nil {
				return p, err
			}
			p.ANSI[i] = c
			found = true
		}
	}
	if err := scanner.Err(); err != nil {
		return p, err
	}
	if !found {
		return p, fmt.Errorf("no Ghostty theme colors found")
	}
	if !hasAccent {
		p.Accent = p.ANSI[6]
	}
	if !hasSelection {
		p.Selection = mix(p.Background, p.Foreground, .18)
	}
	return p, nil
}
func mix(a, b color.NRGBA, amount float64) color.NRGBA {
	blend := func(x, y uint8) uint8 { return uint8(float64(x)*(1-amount) + float64(y)*amount) }
	return color.NRGBA{blend(a.R, b.R), blend(a.G, b.G), blend(a.B, b.B), 255}
}
func Catalog(custom []CustomTheme) map[string]Palette {
	out := map[string]Palette{"Irkki": DefaultPalette}
	entries, _ := themeFiles.ReadDir("themes")
	for _, entry := range entries {
		if entry.IsDir() || strings.Contains(entry.Name(), "LICENSE") || entry.Name() == "NOTICE.md" {
			continue
		}
		data, _ := themeFiles.ReadFile("themes/" + entry.Name())
		if p, err := ParseTheme(entry.Name(), string(data)); err == nil {
			out[p.Name] = p
		}
	}
	for _, c := range custom {
		if p, err := ParseTheme(c.Name, c.Text); err == nil {
			out[c.Name] = p
		}
	}
	return out
}

// TerminalCatalog is Catalog plus the Terminal theme, which only makes sense
// where the colors can be read from a terminal. It goes in last so a custom
// theme can't take the name over.
func TerminalCatalog(custom []CustomTheme) map[string]Palette {
	out := Catalog(custom)
	out[TerminalTheme] = currentTerminal()
	return out
}
func Names(catalog map[string]Palette) []string {
	names := make([]string, 0, len(catalog))
	for name := range catalog {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
