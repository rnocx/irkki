package desktopnotify

import (
	"errors"
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestTerminalSequencePerTerminal(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, "\x1b]777;notify;Net, #go;hi\x07"},
		{"iterm", map[string]string{"TERM_PROGRAM": "iTerm.app"}, "\x1b]9;Net; #go: hi\x07"},
		{"kitty", map[string]string{"KITTY_WINDOW_ID": "3"}, "\x1b]99;i=1:d=0;Net; #go\x1b\\\x1b]99;i=1:d=1:p=body;hi\x1b\\"},
	}
	for _, c := range cases {
		if got := Terminal("Net; #go", "hi", envOf(c.env)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTerminalSequenceCannotBeEndedByChatText(t *testing.T) {
	got := Terminal("t", "evil\x07\x1b]0;owned\x07", envOf(nil))
	if strings.Count(got, "\x07") != 1 || strings.Count(got, "\x1b") != 1 {
		t.Fatalf("control bytes survived: %q", got)
	}
}

func TestTerminalSequenceInsideTmux(t *testing.T) {
	got := Terminal("t", "b", envOf(map[string]string{"TMUX": "/tmp/tmux-1/default,1,0"}))
	if !strings.HasPrefix(got, "\x1bPtmux;\x1b\x1b]777") || !strings.HasSuffix(got, "\x1b\\") {
		t.Fatalf("not wrapped for tmux: %q", got)
	}
}

func TestNativeUsesTheRightHelper(t *testing.T) {
	var name string
	var args []string
	oldRun, oldGoos, oldLook := run, goos, lookPath
	defer func() { run, goos, lookPath = oldRun, oldGoos, oldLook }()
	run = func(_ []string, n string, a ...string) error { name, args = n, a; return nil }
	lookPath = func(string) (string, error) { return "/usr/bin/notify-send", nil }

	goos = "darwin"
	if err := Native(`say "hi"`, "a\nb"); err != nil || name != "osascript" || args[len(args)-1] != "a b" || args[len(args)-2] != `say "hi"` {
		t.Fatalf("darwin: %v %s %q", err, name, args)
	}
	goos = "linux"
	if err := Native("t", "b"); err != nil || name != "/usr/bin/notify-send" || args[len(args)-1] != "b" {
		t.Fatalf("linux: %v %s %q", err, name, args)
	}
	lookPath = func(string) (string, error) { return "", errors.New("none") }
	if err := Native("t", "b"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing notify-send: %v", err)
	}
}
