package keybind

import (
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestConnectionAndNicklistDefaultsMatchFrontends(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			for _, terminal := range []bool{true, false} {
				keys := DefaultsForOS(terminal, goos)
				for text, action := range map[string]string{"Ctrl+N": "connections", "Ctrl+U": "nicks"} {
					stroke, err := Parse(text)
					if err != nil || keys.Match(stroke) != action {
						t.Errorf("terminal=%v: %s should trigger %s", terminal, text, action)
					}
				}
			}
			keys := DefaultsForOS(false, goos)
			for key, action := range map[string]string{"N": "connections", "U": "nicks"} {
				stroke := Stroke{Key: key, Super: true}
				if got := keys.Match(stroke); got != action {
					t.Errorf("%s: got %s, want %s", stroke.Format(goos), got, action)
				}
			}
		})
	}
}

func TestSavedDesktopPanelDefaultsUpgradeWithoutChangingCustomBindings(t *testing.T) {
	for _, tc := range []struct {
		name   string
		custom Bindings
		wantN  string
		wantU  string
	}{
		{name: "saved defaults", wantN: "connections", wantU: "nicks"},
		{
			name:   "unrelated custom shortcut",
			custom: Bindings{"buffers": {"Alt+J"}},
			wantN:  "connections", wantU: "nicks",
		},
		{
			name:   "custom nicklist shortcut",
			custom: Bindings{"nicks": {"Alt+J"}},
			wantN:  "", wantU: "",
		},
		{
			name:   "custom connections shortcut",
			custom: Bindings{"connections": {"Alt+J"}},
			wantN:  "nicks", wantU: "",
		},
		{
			name:   "disabled nicklist shortcut",
			custom: Bindings{"nicks": {}},
			wantN:  "", wantU: "",
		},
		{
			name:   "new nicklist key already customized",
			custom: Bindings{"buffers": {"Ctrl+U"}},
			wantN:  "nicks", wantU: "buffers",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved := Defaults(false)
			saved["nicks"] = []string{"Ctrl+N", "Super+N"}
			saved["connections"] = []string{"Ctrl+Shift+C", "Super+Shift+C"}
			if runtime.GOOS == "darwin" {
				saved["nicks"] = []string{"Cmd+N", "Ctrl+N"}
				saved["connections"] = []string{"Cmd+Shift+C", "Ctrl+Shift+C"}
			}
			for action, shortcuts := range tc.custom {
				saved[action] = shortcuts
			}
			data, err := json.Marshal(saved)
			if err != nil {
				t.Fatal(err)
			}
			keys, err := Decode(data, false)
			if err != nil {
				t.Fatal(err)
			}
			for text, want := range map[string]string{"Ctrl+N": tc.wantN, "Ctrl+U": tc.wantU} {
				stroke, err := Parse(text)
				if err != nil {
					t.Fatal(err)
				}
				if got := keys.Match(stroke); got != want {
					t.Errorf("%s: got %q, want %q", text, got, want)
				}
			}
			for action, shortcuts := range tc.custom {
				if got, want := strings.Join(keys[action], ","), strings.Join(shortcuts, ","); got != want {
					t.Errorf("custom %s changed: got %q, want %q", action, got, want)
				}
			}
		})
	}
}

func TestBindingsPersistenceConflictsAndReservedKeys(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		defaults := Defaults(terminal)
		if err := defaults.Validate(terminal); err != nil {
			t.Fatal(err)
		}
		defaults["buffers"] = []string{"Alt+Z"}
		data, _ := json.Marshal(defaults)
		keys, err := Decode(data, terminal)
		if err != nil {
			t.Fatal(err)
		}
		stroke, _ := Parse("alt+z")
		if keys.Match(stroke) != "buffers" {
			t.Fatal("custom binding not restored")
		}
		keys["nicks"] = []string{"Alt+Z"}
		if keys.Validate(terminal) == nil {
			t.Fatal("duplicate accepted")
		}
		keys["nicks"] = []string{"Ctrl+C"}
		if keys.Validate(terminal) == nil {
			t.Fatal("copy key stolen")
		}
		keys["nicks"] = []string{"Enter"}
		if keys.Validate(terminal) == nil {
			t.Fatal("Enter stolen")
		}
		keys["nicks"] = nil
		if keys.Validate(terminal) != nil {
			t.Fatal("cannot disable action")
		}
	}
	if _, err := Decode([]byte(`{"unknown":["F3"]}`), true); err == nil {
		t.Fatal("unknown action accepted")
	}
}

func TestBufferSwitchingDefaultsAreValidAndDistinct(t *testing.T) {
	linuxKeys := DefaultsForOS(true, "linux")
	if err := linuxKeys.Validate(true); err != nil {
		t.Fatal(err)
	}
	for action, text := range map[string]string{"previous": "Alt+Left", "next": "F6", "last": "Alt+/", "unread": "Alt+A", "buffers": "Alt+B"} {
		stroke, err := Parse(text)
		if err != nil || linuxKeys.Match(stroke) != action {
			t.Fatalf("linux: %s is not bound to %s (%v)", text, action, err)
		}
	}
	macKeys := DefaultsForOS(true, "darwin")
	if err := macKeys.Validate(true); err != nil {
		t.Fatal(err)
	}
	for action, text := range map[string]string{"previous": "Option+Left", "next": "Option+Right", "last": "Option+/", "unread": "Option+A", "buffers": "Ctrl+B"} {
		stroke, err := Parse(text)
		if err != nil || macKeys.Match(stroke) != action {
			t.Fatalf("darwin: %s is not bound to %s (%v)", text, action, err)
		}
	}
	// macOS Terminal.app sends ESC b / ESC f for Option+Left / Option+Right.
	for action, text := range map[string]string{"previous": "Option+B", "next": "Option+F"} {
		stroke, err := Parse(text)
		if err != nil || macKeys.Match(stroke) != action {
			t.Fatalf("darwin word-escape fallback: %s is not bound to %s (%v)", text, action, err)
		}
	}
}

func TestDefaultsAdaptToOperatingSystem(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		for _, terminal := range []bool{true, false} {
			keys := DefaultsForOS(terminal, goos)
			if err := keys.Validate(terminal); err != nil {
				t.Fatalf("%s terminal=%v invalid: %v", goos, terminal, err)
			}
		}
	}
	macTUI := DefaultsForOS(true, "darwin")
	if macTUI["previous"][0] != "Option+Left" || macTUI["buffers"][0] != "Ctrl+B" {
		t.Fatalf("darwin TUI should use Option+Left and Ctrl+B: %+v", macTUI)
	}
	macGUI := DefaultsForOS(false, "darwin")
	if macGUI["switcher"][0] != "Cmd+P" || macGUI["buffer_1"][0] != "Option+1" {
		t.Fatalf("darwin GUI should use Cmd and Option: %+v", macGUI)
	}
	winGUI := DefaultsForOS(false, "windows")
	if winGUI["switcher"][0] != "Ctrl+P" || winGUI["buffer_1"][0] != "Alt+1" {
		t.Fatalf("windows GUI should use Ctrl and Alt: %+v", winGUI)
	}
	s, err := Parse("Option+Cmd+P")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Format("darwin"); got != "Option+Cmd+P" {
		t.Fatalf("darwin format = %q", got)
	}
	if got := s.Format("linux"); got != "Alt+Super+P" {
		t.Fatalf("linux format = %q", got)
	}
}

func TestDesktopSettingsComma(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		keys := DefaultsForOS(false, goos)["settings"]
		if !slices.Contains(keys, "F2") || !slices.Contains(keys, "Ctrl+,") || goos == "darwin" && !slices.Contains(keys, "Cmd+,") {
			t.Errorf("%s settings keys = %v", goos, keys)
		}
	}
	// A saved copy of the old default gains the comma; a clash keeps F2 only.
	old, err := Decode([]byte(`{"settings":["F2"]}`), false)
	if err != nil || !slices.Contains(old["settings"], "Ctrl+,") {
		t.Fatalf("migrated = %v, %v", old["settings"], err)
	}
	taken, err := Decode([]byte(`{"settings":["F2"],"search":["Ctrl+,"]}`), false)
	if err != nil || !slices.Equal(taken["settings"], []string{"F2"}) {
		t.Fatalf("clash = %v, %v", taken["settings"], err)
	}
}

func TestSplitCommaKey(t *testing.T) {
	for _, in := range [][]string{{"F2", "Cmd+,", "Ctrl+,"}, {"Ctrl+,"}, {"Ctrl+,", "F2"}} {
		if got := Split(strings.Join(in, ", ")); !slices.Equal(got, in) {
			t.Errorf("Split = %q, want %q", got, in)
		}
	}
}

// A desktop keymap that used a key before it became a default keeps working.
func TestDesktopKeymapUsingSwitchKey(t *testing.T) {
	keys, err := Decode([]byte(`{"search":["Ctrl+T"]}`), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys["switch_target"] {
		if key == "Ctrl+T" {
			t.Fatal("assigned twice", keys["switch_target"])
		}
	}
	if len(keys["switch_target"]) == 0 {
		t.Error("lost the other key too")
	}
}
