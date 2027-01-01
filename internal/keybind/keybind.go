// Package keybind validates application shortcuts independently of either UI.
package keybind

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type Stroke struct {
	Key                     string
	Ctrl, Alt, Shift, Super bool
}

func Parse(text string) (Stroke, error) {
	var s Stroke
	parts := strings.Split(strings.TrimSpace(text), "+")
	for _, part := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "ctrl", "control":
			s.Ctrl = true
		case "alt", "option", "opt":
			s.Alt = true
		case "shift":
			s.Shift = true
		case "super", "cmd", "command":
			s.Super = true
		default:
			return s, fmt.Errorf("unknown modifier %q", part)
		}
	}
	key := strings.ToUpper(strings.TrimSpace(parts[len(parts)-1]))
	switch key {
	case "RETURN":
		key = "ENTER"
	case "ESC":
		key = "ESCAPE"
	case "PGUP":
		key = "PAGEUP"
	case "PGDN":
		key = "PAGEDOWN"
	}
	valid := len(key) == 1 && ((key[0] >= 'A' && key[0] <= 'Z') || (key[0] >= '0' && key[0] <= '9') || key == "," || key == "/")
	switch key {
	case "UP", "DOWN", "LEFT", "RIGHT", "HOME", "END", "PAGEUP", "PAGEDOWN", "ENTER", "ESCAPE", "TAB", "SPACE":
		valid = true
	}
	if strings.HasPrefix(key, "F") {
		n, e := strconv.Atoi(key[1:])
		valid = valid || e == nil && n >= 1 && n <= 12
	}
	if !valid {
		return s, fmt.Errorf("unknown key %q", key)
	}
	s.Key = key
	return s, nil
}

// AltLabel returns the OS-appropriate name for the Alt/Option modifier.
func AltLabel(goos string) string {
	if goos == "darwin" {
		return "Option"
	}
	return "Alt"
}

// SuperLabel returns the OS-appropriate name for the Super/Command modifier.
func SuperLabel(goos string) string {
	if goos == "darwin" {
		return "Cmd"
	}
	return "Super"
}

// Format formats the stroke using OS-appropriate modifier names.
func (s Stroke) Format(goos string) string {
	p := []string{}
	if s.Ctrl {
		p = append(p, "Ctrl")
	}
	if s.Alt {
		p = append(p, AltLabel(goos))
	}
	if s.Shift {
		p = append(p, "Shift")
	}
	if s.Super {
		p = append(p, SuperLabel(goos))
	}
	return strings.Join(append(p, s.Key), "+")
}

func (s Stroke) String() string {
	return s.Format("linux")
}

type Bindings map[string][]string

func Defaults(terminal bool) Bindings {
	return DefaultsForOS(terminal, runtime.GOOS)
}

// DefaultsForOS returns the default key bindings adapted for the target OS.
func DefaultsForOS(terminal bool, goos string) Bindings {
	mac := goos == "darwin"
	alt := AltLabel(goos)
	if terminal {
		if mac {
			return Bindings{
				"quit":          {"Ctrl+Q"},
				"connections":   {"Ctrl+N"},
				"buffers":       {"Ctrl+B", "Cmd+B"},
				"nicks":         {"Ctrl+U", "Cmd+U"},
				"find":          {"Ctrl+F"},
				"focus_split":   {"F4"},
				"switch_target": {"Ctrl+T"},
				"switcher":      {"Ctrl+P", "Cmd+P"},
				"close":         {"Ctrl+W"},
				"unread":        {"Ctrl+G", "Option+A", "Cmd+G"},
				"mentions":      {"Ctrl+Y", "Cmd+Y"},
				"previous":      {"Option+Left", "Option+B", "F5"},
				"next":          {"Option+Right", "Option+F", "F6"},
				"last":          {"Option+/", "Option+L"},
				"nick_actions":  {"Option+N"},
				"settings":      {"F2"},
			}
		}
		return Bindings{
			"quit":          {"Ctrl+Q"},
			"connections":   {"Ctrl+N"},
			"buffers":       {"Ctrl+B", "Alt+B"},
			"nicks":         {"Ctrl+U"},
			"find":          {"Ctrl+F"},
			"focus_split":   {"F4"},
			"switch_target": {"Ctrl+T"},
			"switcher":      {"Ctrl+P"},
			"close":         {"Ctrl+W"},
			"unread":        {"Ctrl+G", "Alt+A"},
			"mentions":      {"Ctrl+Y"},
			"previous":      {"Alt+Left", "F5"},
			"next":          {"Alt+Right", "F6"},
			"last":          {"Alt+/", "Alt+L"},
			"nick_actions":  {"Alt+N"},
			"settings":      {"F2"},
		}
	}
	var b Bindings
	if mac {
		b = Bindings{
			"switcher":    {"Cmd+P", "Ctrl+P"},
			"search":      {"Cmd+F", "Ctrl+F"},
			"unread":      {"Cmd+K", "Ctrl+K"},
			"buffers":     {"Cmd+B", "Ctrl+B"},
			"nicks":       {"Cmd+U", "Ctrl+U"},
			"previous":    {"Cmd+Up", "Ctrl+Up"},
			"next":        {"Cmd+Down", "Ctrl+Down"},
			"mentions":    {"Cmd+Shift+M", "Ctrl+Shift+M"},
			"connections": {"Cmd+N", "Ctrl+N", "Cmd+Shift+C", "Ctrl+Shift+C"},
			"settings":    {"F2", "Cmd+,", "Ctrl+,"},
			"close":       {"Cmd+W", "Ctrl+W"},
			// Only acts in the merged Irkki window.
			"switch_target": {"Cmd+T", "Ctrl+T"},
			// Option types characters on a Mac keyboard.
			"last": {"Cmd+L", "Ctrl+L"},
		}
	} else {
		b = Bindings{
			"switcher":    {"Ctrl+P", "Super+P"},
			"search":      {"Ctrl+F", "Super+F"},
			"unread":      {"Ctrl+K", "Super+K"},
			"buffers":     {"Ctrl+B", "Super+B"},
			"nicks":       {"Ctrl+U", "Super+U"},
			"previous":    {"Ctrl+Up", "Super+Up"},
			"next":        {"Ctrl+Down", "Super+Down"},
			"mentions":    {"Ctrl+Shift+M", "Super+Shift+M"},
			"connections": {"Ctrl+N", "Super+N", "Ctrl+Shift+C", "Super+Shift+C"},
			"settings":    {"F2", "Ctrl+,"},
			"close":       {"Ctrl+W", "Super+W"},
			// Only acts in the merged Irkki window.
			"switch_target": {"Ctrl+T", "Super+T"},
			"last":          {"Alt+L", "Alt+/"},
		}
	}
	for i := 1; i <= 9; i++ {
		b[fmt.Sprintf("buffer_%d", i)] = []string{fmt.Sprintf("%s+%d", alt, i)}
	}
	return b
}
func (b Bindings) Names() []string {
	names := []string{}
	for name := range b {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
func (b Bindings) Validate(terminal bool) error {
	defaults := Defaults(terminal)
	seen := map[string]string{}
	for name, keys := range b {
		if _, ok := defaults[name]; !ok {
			return fmt.Errorf("unknown action %q", name)
		}
		for _, text := range keys {
			s, err := Parse(text)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if s.Key == "ENTER" || s.Key == "ESCAPE" || s.Key == "TAB" || s.Key == "PAGEUP" || s.Key == "PAGEDOWN" || (s.Key == "END" && s.Ctrl) {
				return fmt.Errorf("%s is reserved for editing/navigation", text)
			}
			if (s.Ctrl || s.Super) && !s.Alt && !s.Shift && strings.Contains("ACVXZ", s.Key) && len(s.Key) == 1 {
				return fmt.Errorf("%s is reserved for text editing/copying", text)
			}
			if !s.Ctrl && !s.Alt && !s.Super && !strings.HasPrefix(s.Key, "F") {
				return fmt.Errorf("%s would interfere with typing", text)
			}
			// Terminal control letters overlap Tab, Enter, Backspace and Escape.
			if terminal && s.Ctrl && !s.Alt && !s.Shift && strings.Contains("IHM", s.Key) && len(s.Key) == 1 {
				return fmt.Errorf("%s overlaps a terminal editing key", text)
			}
			normalized := s.String()
			if old, ok := seen[normalized]; ok {
				return fmt.Errorf("%s is assigned to both %s and %s", text, old, name)
			}
			seen[normalized] = name
		}
	}
	return nil
}
func Decode(data []byte, terminal bool) (Bindings, error) {
	b := Defaults(terminal)
	if len(data) > 0 {
		var overrides Bindings
		if err := json.Unmarshal(data, &overrides); err != nil {
			return nil, err
		}
		// Do not invalidate an older custom keymap that already used a key
		// which has since become a default.
		added := []string{"focus_split", "switch_target"}
		if !terminal {
			added = append(added, "last")
		}
		for _, action := range added {
			if _, ok := b[action]; !ok {
				continue // not an action of this client
			}
			if _, configured := overrides[action]; configured {
				continue
			}
			used := map[Stroke]bool{}
			for _, keys := range overrides {
				for _, key := range keys {
					if stroke, err := Parse(key); err == nil {
						used[stroke] = true
					}
				}
			}
			b[action] = slices.DeleteFunc(slices.Clone(b[action]), func(key string) bool {
				stroke, err := Parse(key)
				return err != nil || used[stroke]
			})
		}
		for k, v := range overrides {
			b[k] = v
		}
		if !terminal {
			b.migrateDesktopPanelDefaults()
			b.migrateDesktopSettingsDefault()
		}
	}
	if err := b.Validate(terminal); err != nil {
		return nil, err
	}
	return b, nil
}

// Saved settings can contain a full snapshot of the defaults. Update the old panel
// pair together, preserving custom bindings and any shortcuts that would clash.
func (b Bindings) migrateDesktopPanelDefaults() {
	nicks := []string{"Ctrl+N", "Super+N"}
	connections := []string{"Ctrl+Shift+C", "Super+Shift+C"}
	if runtime.GOOS == "darwin" {
		nicks = []string{"Cmd+N", "Ctrl+N"}
		connections = []string{"Cmd+Shift+C", "Ctrl+Shift+C"}
	}
	if !slices.Equal(b["nicks"], nicks) || !slices.Equal(b["connections"], connections) {
		return
	}
	defaults := Defaults(false)
	b["nicks"] = defaults["nicks"]
	b["connections"] = defaults["connections"]
	if b.Validate(false) != nil {
		b["nicks"] = nicks
		b["connections"] = connections
	}
}

// migrateDesktopSettingsDefault gives a saved snapshot of the old default, F2
// alone, the comma shortcut too, unless another action already uses it.
func (b Bindings) migrateDesktopSettingsDefault() {
	old := []string{"F2"}
	if !slices.Equal(b["settings"], old) {
		return
	}
	b["settings"] = Defaults(false)["settings"]
	if b.Validate(false) != nil {
		b["settings"] = old
	}
}

func (b Bindings) Match(s Stroke) string {
	for name, keys := range b {
		for _, text := range keys {
			parsed, e := Parse(text)
			if e == nil && parsed == s {
				return name
			}
		}
	}
	return ""
}

// Split reads a comma-separated list of shortcuts. A comma right after a "+"
// is the key itself, as in "Ctrl+,".
func Split(text string) []string {
	out := []string{}
	for _, key := range strings.Split(text, ",") {
		key = strings.TrimSpace(key)
		if strings.HasSuffix(key, "+") {
			key += ","
		}
		if key != "" {
			out = append(out, key)
		}
	}
	return out
}
