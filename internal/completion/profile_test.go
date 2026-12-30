package completion

import "testing"

func TestProfiles(t *testing.T) {
	names := []string{"Libera", "Home relay", "Home IRC", "#odd"}
	for text, want := range map[string]string{
		"/connect lib":    "/connect Libera",
		"/connect home r": "/connect Home relay",
		"/connect #":      "/connect #odd",
	} {
		s := Profiles(text, len(text), names)
		if s == nil {
			t.Errorf("%q: no match", text)
		} else if got, _ := s.Apply(); got != want {
			t.Errorf("%q -> %q, want %q", text, got, want)
		}
	}
	for _, text := range []string{"/connect", "/connect zz", "/join lib", "lib"} {
		if Profiles(text, len(text), names) != nil {
			t.Errorf("%q should not complete a profile", text)
		}
	}
}
