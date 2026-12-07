// Package desktopnotify raises alerts outside the terminal: a native desktop
// notification, or a terminal escape sequence the terminal turns into one.
package desktopnotify

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ErrUnavailable means this machine has no way to show a native notification.
var ErrUnavailable = errors.New("no desktop notification tool found")

var (
	goos     = runtime.GOOS
	lookPath = exec.LookPath
	run      = func(env []string, name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), env...)
		return cmd.Run()
	}
)

// Native shows a notification through the operating system. It blocks until the
// helper exits, so call it from a goroutine.
func Native(title, body string) error {
	title, body = flat(title), flat(body)
	switch goos {
	case "darwin":
		// The text travels as arguments, never inside the script, so quotes
		// and backslashes in a chat line cannot break out of it.
		return run(nil, "osascript",
			"-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
			"-e", "end run",
			title, body)
	case "windows":
		const script = `[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null
$t = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent('ToastText02')
$n = $t.GetElementsByTagName('text')
$n.Item(0).AppendChild($t.CreateTextNode($env:IRKKI_NOTIFY_TITLE)) > $null
$n.Item(1).AppendChild($t.CreateTextNode($env:IRKKI_NOTIFY_BODY)) > $null
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('Irkki').Show([Windows.UI.Notifications.ToastNotification]::new($t))`
		return run([]string{"IRKKI_NOTIFY_TITLE=" + title, "IRKKI_NOTIFY_BODY=" + body},
			"powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	default:
		path, err := lookPath("notify-send")
		if err != nil {
			return ErrUnavailable
		}
		return run(nil, path, "--app-name=Irkki", "--", title, body)
	}
}

// Terminal returns the escape sequence that asks the terminal to raise a
// notification. This also works over SSH, where the terminal is on your desk
// and the program is not. env looks up an environment variable.
func Terminal(title, body string, env func(string) string) string {
	title, body = flat(title), flat(body)
	var seq string
	switch {
	case env("KITTY_WINDOW_ID") != "" || strings.Contains(env("TERM"), "kitty"):
		// kitty's protocol: a title chunk, then a body chunk that completes it.
		seq = "\x1b]99;i=1:d=0;" + title + "\x1b\\\x1b]99;i=1:d=1:p=body;" + body + "\x1b\\"
	case env("TERM_PROGRAM") == "iTerm.app" || env("TERM_PROGRAM") == "WezTerm":
		seq = "\x1b]9;" + title + ": " + body + "\x07"
	default:
		// Ghostty, foot and other VTE-style terminals take OSC 777.
		seq = "\x1b]777;notify;" + strings.ReplaceAll(title, ";", ",") + ";" + body + "\x07"
	}
	if env("TMUX") != "" {
		// tmux only forwards this when allow-passthrough is on.
		seq = "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	return seq
}

// Bell is the terminal bell.
const Bell = "\a"

// flat makes text safe to put in an escape sequence or command line: control
// characters, which could end the sequence early, become spaces.
func flat(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
